"""Integrate the App rollout and issuer against durable-record and node fixtures."""

import copy
from datetime import datetime, timedelta, timezone
import hashlib
import json
from pathlib import Path
from types import SimpleNamespace
import tempfile
import unittest
from unittest.mock import Mock, patch
import uuid

from activation_record import transition
from app_rollout import Rollout
from authority import Authority
from activation_client import ActivationClient
from kube_rollout import APP, EXECUTION
from node_state import RecoveryRequired
import bootstrap_fixture as fixture_bootstrap


class Node:
    def __init__(self, role, events):
        self.role, self.events = role, events
        self.view = dict(epoch=role, boot_id="boot-" + role, containers=[], exited=[])
        self.generation = 0

    def observation(self):
        return copy.deepcopy(self.view)

    def scale(self, name, replicas):
        self.events.append(("scale", name, replicas))
        self.view["containers"] = [
            r for r in self.view["containers"] if r["workload"] != name
        ]

    def close_monitoring_templates(self):
        self.events.append(("monitoring-templates-closed",))

    def revoke_monitoring(self):
        self.events.append(("monitoring-permits-withdrawn",))

    def install_config(self, name, environment):
        self.events.append(("config", name))

    def prepare_template(self, name, images, authorized, configs=None):
        self.events.append(("template", name))

    def replace_images(self, name, images, configs):
        self.generation += 1
        for workload in EXECUTION if name == "judge-worker" else (name,):
            self.view["containers"].append(
                dict(
                    workload=workload,
                    uid=str(uuid.uuid4()),
                    container=workload,
                    image=images[workload],
                    config="config",
                    pid_namespace="pid:[123]",
                )
            )
        self.events.append(("start", name))

    def call(self, *args):
        return dict(
            metadata={"generation": self.generation},
            spec={"replicas": 1},
            status=dict(
                observedGeneration=self.generation,
                updatedReplicas=1,
                readyReplicas=1,
                availableReplicas=1,
            ),
        )


class Records(ActivationClient):
    def __init__(self, state, events):
        self.state, self.events = state, events
        self.operation = None

    def call(self, action, **data):
        current = copy.deepcopy(self.state)
        result = transition(
            current, action, data, datetime.now(timezone.utc), lambda *a: {}
        )
        self.state = current
        self.events.append(("activation", action))
        return copy.deepcopy(result)


class Issuer:
    def __init__(self, events):
        self.events = events

    def refresh(self, grant):
        self.events.append(("grants", set(grant["workloads"])))

    def revoke(self):
        self.events.append(("revoked",))


class RolloutIntegration(unittest.TestCase):
    def test_worker_exit_waits_for_kafka_membership_to_expire(self):
        rollout = self.fixture_rollout()
        rollout.settings["kafka_ip"] = "10.1.0.5"
        rollout.authority.running_digests.return_value = {}
        active = SimpleNamespace(returncode=1, stderr=b"Worker group status ambiguous\n")
        empty = SimpleNamespace(returncode=0, stderr=b"")
        with patch("app_rollout.subprocess.run", side_effect=[active, empty]) as probe, \
             patch("app_rollout.time.sleep"):
            self.assertTrue(rollout.group_empty())
        self.assertEqual(probe.call_count, 2)

    def test_worker_group_wait_stops_on_epoch_loss_or_unrelated_error(self):
        for failure in ("epoch", "broker"):
            with self.subTest(failure=failure):
                rollout = self.fixture_rollout()
                rollout.settings["kafka_ip"] = "10.1.0.5"
                rollout.authority.running_digests.return_value = {}
                if failure == "epoch":
                    rollout.epochs_match.side_effect = [True, False]
                message = b"Worker group status ambiguous\n" if failure == "epoch" else b"could not connect to Kafka\n"
                with patch("app_rollout.subprocess.run", return_value=SimpleNamespace(returncode=1, stderr=message)) as probe, \
                     patch("app_rollout.time.sleep"):
                    self.assertFalse(rollout.group_empty())
                self.assertEqual(probe.call_count, 1)

    def test_worker_group_wait_retains_existing_deadline(self):
        rollout = self.fixture_rollout()
        rollout.settings["kafka_ip"] = "10.1.0.5"
        rollout.authority.running_digests.return_value = {}
        clock = [0.0]
        def advance(seconds):
            clock[0] += seconds
        with patch("app_rollout.time.monotonic", side_effect=lambda: clock[0]), \
             patch("app_rollout.time.sleep", side_effect=advance), \
             patch("app_rollout.subprocess.run", return_value=SimpleNamespace(returncode=1, stderr=b"Worker group is not empty\n")):
            self.assertFalse(rollout.group_empty())
        self.assertLessEqual(clock[0], 45.25)

    def fixture_rollout(self):
        fixture = dict(tester={"identifier":"synthetic-user","password":"fixture-only"},
                       moderator={"identifier":"synthetic-moderator","password":"fixture-only"},
                       slug="synthetic-problem", submission={"problem_id":None,"language":"GO","source_code":"fixture"},
                       custom_case={"stdin":"2 3","expected":"5"},expected_stdout="5")
        control = Mock()
        control.lease.return_value = datetime.now(timezone.utc) + timedelta(minutes=5)
        control.contest_frozen.return_value = False
        authority = Mock()
        rollout = Rollout(control,authority,dict(bootstrap_fixture=True,smoke_fixture=fixture,
                          problem_probe=dict(id=None,time_ms=1000,memory_kib=65536),problem_ip="10.1.0.5"))
        rollout.request = dict(environment="s3", deadline=datetime.now(timezone.utc)+timedelta(minutes=5))
        rollout.epochs_match = Mock(return_value=True)
        return rollout

    def test_s2_operator_binding_precedes_probe(self):
        self.binding_slot("s2")

    def test_operator_binding_precedes_probe_and_preserves_exact_fixture(self):
        self.binding_slot("s3")

    def binding_slot(self, slot):
        rollout = self.fixture_rollout()
        rollout.request["environment"] = slot
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp)/"fixture.json"
            fixture = copy.deepcopy(rollout.settings["smoke_fixture"])
            fixture["submission"]["problem_id"] = 7
            path.write_text(json.dumps(fixture))
            with patch("app_rollout.BOOTSTRAP_FIXTURE",path), \
                 patch("app_rollout.os.fstat",return_value=SimpleNamespace(st_uid=0,st_mode=0o100640)), \
                 patch("app_rollout.subprocess.run") as probe:
                rollout.problem_contract({})
                self.assertEqual(rollout.settings["problem_probe"]["id"],7)
                self.assertEqual(rollout.settings["smoke_fixture"],fixture)
                self.assertIn("7",probe.call_args.args[0])
                fixture["submission"]["problem_id"] = 8
                path.write_text(json.dumps(fixture))
                with self.assertRaises(RecoveryRequired):
                    rollout.bind_bootstrap_fixture()

    def test_operator_binding_rejects_unsafe_or_mismatched_inputs(self):
        for changed in ("owner","writable","public","credential","id","boolean-id"):
            with self.subTest(changed=changed),tempfile.TemporaryDirectory() as tmp:
                rollout = self.fixture_rollout()
                path = Path(tmp)/"fixture.json"
                fixture = copy.deepcopy(rollout.settings["smoke_fixture"])
                fixture["submission"]["problem_id"] = 7
                info = SimpleNamespace(st_uid=0,st_mode=0o100640)
                if changed=="owner":info.st_uid=1000
                if changed=="writable":info.st_mode=0o100660
                if changed=="public":info.st_mode=0o100644
                if changed=="credential":fixture["moderator"]["password"]="unapproved"
                if changed=="id":fixture["submission"]["problem_id"]=0
                if changed=="boolean-id":fixture["submission"]["problem_id"]=True
                path.write_text(json.dumps(fixture))
                with patch("app_rollout.BOOTSTRAP_FIXTURE",path),patch("app_rollout.os.fstat",return_value=info), \
                     patch("app_rollout.subprocess.run") as probe:
                    with self.assertRaises(RecoveryRequired):rollout.problem_contract({})
                    probe.assert_not_called()
                    self.assertIsNone(rollout.settings["problem_probe"]["id"])

    def test_operator_binding_wait_is_bounded_and_authority_bound(self):
        rollout = self.fixture_rollout()
        with tempfile.TemporaryDirectory() as tmp,patch("app_rollout.BOOTSTRAP_FIXTURE",Path(tmp)/"absent"), \
             patch("app_rollout.time.monotonic",side_effect=[0,121]):
            with self.assertRaisesRegex(RecoveryRequired,"timed out"):rollout.bind_bootstrap_fixture()
        for lost in ("lease","epoch","contest","deadline","s1"):
            with self.subTest(lost=lost):
                rollout = self.fixture_rollout()
                if lost=="lease":rollout.activation.lease.return_value=datetime.now(timezone.utc)-timedelta(seconds=1)
                if lost=="epoch":rollout.epochs_match.return_value=False
                if lost=="contest":rollout.activation.contest_frozen.return_value=True
                if lost=="deadline":rollout.request["deadline"]=datetime.now(timezone.utc)-timedelta(seconds=1)
                if lost=="s1":rollout.request["environment"]="s1"
                with patch("app_rollout.os.open") as open_file:
                    with self.assertRaises(RecoveryRequired):rollout.bind_bootstrap_fixture()
                    open_file.assert_not_called()

    def execute(self, failure=None, rollback=False):
        events = []
        now = datetime.now(timezone.utc)
        ident = str(uuid.uuid4())
        request = dict(
            id=ident,
            release="release",
            action="rollback" if rollback else "deploy",
            environment="s3",
            session="session",
            app_epoch="app",
            judge_epoch="judge",
            deadline=(now + timedelta(minutes=3)).isoformat(),
        )
        names = (*APP, *EXECUTION)
        images = {
            n: "fixture.invalid/" + n + "@sha256:" + "a" * 64
            for n in (*names, "postgres", "redis", "kafka", "minio")
        }
        versions = dict(auth=1, problem=1, submission=1)
        release = dict(
            digest="release",
            images=images,
            versions=versions,
            config_digest="digest",
            environments={
                "s3": dict(workloads=dict.fromkeys(names, "config"), configmaps={})
            },
        )
        before = dict(
            in_flight=None, last_verified=None, submission_uid=None, clean_drain=rollback
        )
        state = dict(
            phase="starting",
            generation="session",
            epochs=dict(app="app", judge="judge"),
            expires=request["deadline"],
            heartbeat=now.isoformat(),
            app_seen=now.isoformat(),
            contest=False,
            verified_releases={"release":dict(versions=versions)} if rollback else {},
            operator={"fixture":"old v2 operator session"},
            operation=dict(
                request=request,
                phase="approved",
                before=before,
                termination=dict(
                    epoch="app", session="session", fresh=True, clean=False
                ),
                expected=dict(
                    versions=versions,
                    images=images,
                    workloads=dict.fromkeys(names, "config"),
                    config="digest",
                ),
            ),
        )
        control = Records(state, events)

        class Catalog:
            def verified_bundle(self, *args):
                return release

        def migration(req, candidate):
            events.append(("schema",))
            if failure == "schema":
                raise RecoveryRequired("database unknown")
            return versions

        authority = Authority(control, Catalog(), migration, "s3", Path("/unused"))
        nodes = {r: Node(r, events) for r in ("app", "judge")}
        nodes["app"].view["backing"] = {
            name: images[name] for name in ("postgres", "redis", "kafka", "minio")
        }
        authority.clients = nodes
        authority.issuer = Issuer(events)
        rollout = Rollout(
            control,
            authority,
            dict(
                kafka_ip="10.1.0.4",
                problem_ip="10.1.0.5",
                problem_probe=dict(id=1, time_ms=1000, memory_kib=1024),
                origin="https://fixture.invalid",
                smoke_tls={},
                smoke_fixture={},
            ),
        )
        rollout.sides = nodes

        def smoke(*args):
            events.append(("smoke",))
            if failure == "smoke":
                raise RecoveryRequired("smoke failed")

        with (
            patch("app_rollout.subprocess.run") as probe,
            patch("app_rollout.smoke", side_effect=smoke),
        ):
            probe.return_value.returncode = 0
            if failure:
                with self.assertRaises(RecoveryRequired):
                    rollout.run(ident)
            else:
                rollout.run(ident)
        return control.state, events

    def test_first_deploy(self):
        state, events = self.execute()
        self.assertTrue(state["tester_open"])
        self.assertIsNone(state["in_flight"])
        self.assertEqual(state["operation"]["phase"], "verified")
        self.assertLess(
            events.index(("schema",)), events.index(("start", "auth-service"))
        )
        self.assertLess(
            events.index(("start", "envoy")), events.index(("start", "judge-worker"))
        )
        self.assertLess(
            events.index(("smoke",)), events.index(("activation", "complete"))
        )

    def test_compatible_v1_rollback_uses_core_activation_and_retires_monitoring(self):
        state,events=self.execute(rollback=True)
        self.assertEqual(state['operation']['request']['action'],'rollback')
        self.assertEqual(state['operation']['phase'],'verified')
        self.assertTrue(state['tester_open'])
        self.assertIsNone(state['in_flight'])
        self.assertNotIn('operator',state)
        self.assertIn(('monitoring-templates-closed',),events)
        self.assertIn(('monitoring-permits-withdrawn',),events)
        for name in ['alloy','victorialogs','prometheus','grafana']:
            self.assertIn(('scale',name,0),events)
        self.assertLess(events.index(('activation','complete')),events.index(('monitoring-templates-closed',)))

    def test_failed_schema_or_smoke_keeps_recovery_record(self):
        for failure in ("schema", "smoke"):
            with self.subTest(failure=failure):
                state, events = self.execute(failure)
                self.assertFalse(state["tester_open"])
                self.assertEqual(state["operation"]["phase"], "recovery-required")
                self.assertTrue(state["in_flight"])
                self.assertNotIn(("activation", "complete"), events)
                self.assertIn(("revoked",), events)
                if failure == "schema":
                    self.assertFalse(any(e[0] == "start" for e in events))


class OperatorFixture(unittest.TestCase):
    def test_rejected_fixture_http_response_reports_status_without_secrets(self):
        import contextlib
        import io
        response = Mock(status=401)
        response.read.return_value = b'{"msg":"invalid username or password","private":"private-response-body"}'
        output = io.StringIO()
        with patch("bootstrap_fixture.ssl.create_default_context"), \
             patch("bootstrap_fixture.http.client.HTTPSConnection") as connection, \
             contextlib.redirect_stdout(output):
            connection.return_value.getresponse.return_value = response
            client = fixture_bootstrap.Client("https://smoke.staging.invalid",
                dict(ca="ca", cert="cert", key="key"), lambda: None, "s2")
            with self.assertRaises(fixture_bootstrap.APIStatus) as failure:
                client.request("POST", "/api/v1/auth/login?private-query",
                    {"password": "private-password"}, token="private-token")
        self.assertEqual(failure.exception.code, 401)
        self.assertTrue(output.getvalue().startswith("Protected fixture API POST /api/v1/auth/login: HTTP 401\n"))
        self.assertIn('"json_response": true', output.getvalue())
        self.assertIn('"invalid_credentials": true', output.getvalue())
        for private in ("private-response-body", "private-query", "private-password", "private-token"):
            self.assertNotIn(private, output.getvalue())
        connection.return_value.close.assert_called_once()

    def test_launcher_waits_read_only_for_recovery_run_before_authorization(self):
        config, state = self.state()
        old = copy.deepcopy(state)
        old["operation"]["run"] = "41"
        old["operation"]["phase"] = "recovery-required"
        approved = copy.deepcopy(state)
        approved["operation"]["phase"] = "approved"
        approved["in_flight"] = "previous-interrupted-operation"
        transitions = iter([approved, state])
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "journal.json"
            path.write_text(json.dumps(old))
            with patch("bootstrap_fixture.JOURNAL", path), \
                 patch("bootstrap_fixture.time.sleep", side_effect=lambda _: path.write_text(json.dumps(next(transitions)))) as sleep, \
                 patch("bootstrap_fixture.subprocess.run") as sql, patch("bootstrap_fixture.Client") as api:
                # The captured failure: strict authorization rejects the retained
                # previous run. Waiting must not change that authorization rule.
                with self.assertRaises(RecoveryRequired):
                    fixture_bootstrap.current(config, "42")
                fixture_bootstrap.wait_for_operation("42")
                self.assertEqual(sleep.call_args_list, [unittest.mock.call(1), unittest.mock.call(1)])
                sql.assert_not_called()
                api.assert_not_called()
                self.assertTrue(fixture_bootstrap.current(config, "42"))

    def test_matching_approved_recovery_is_not_yet_the_running_owner(self):
        config, state = self.state()
        state["operation"]["phase"] = "approved"
        state["in_flight"] = "previous-interrupted-operation"
        with patch("bootstrap_fixture.JOURNAL", Mock(read_text=Mock(return_value=json.dumps(state)))), \
             patch("bootstrap_fixture.time.monotonic", side_effect=[0, 0, 91]), \
             patch("bootstrap_fixture.time.sleep"):
            with self.assertRaises(RecoveryRequired):
                fixture_bootstrap.current(config, "42")
            with self.assertRaisesRegex(RecoveryRequired, "requested delivery run"):
                fixture_bootstrap.wait_for_operation("42")

    def test_launcher_wait_is_bounded_and_never_authorizes_wrong_run(self):
        _, state = self.state()
        with patch("bootstrap_fixture.JOURNAL", Mock(read_text=Mock(return_value=json.dumps(state)))), \
             patch("bootstrap_fixture.time.monotonic", side_effect=[0, 0, 91]), \
             patch("bootstrap_fixture.time.sleep"), patch("bootstrap_fixture.subprocess.run") as sql:
            with self.assertRaisesRegex(RecoveryRequired, "requested delivery run"):
                fixture_bootstrap.wait_for_operation("43")
            sql.assert_not_called()

    def test_launcher_run_arrival_does_not_replace_authorization(self):
        config, state = self.state()
        state["operation"]["sources"][config["release"]] = "c" * 40
        with patch("bootstrap_fixture.JOURNAL", Mock(read_text=Mock(return_value=json.dumps(state)))):
            fixture_bootstrap.wait_for_operation("42")
            with self.assertRaises(RecoveryRequired):
                fixture_bootstrap.current(config, "42")

    def state(self):
        config = dict(release="sha256:"+"a"*64,source="b"*40)
        future = (datetime.now(timezone.utc)+timedelta(minutes=5)).isoformat()
        state = dict(phase="starting",expires=future,tester_open=False,in_flight="ticket",operation=dict(
            run="42",phase="running",sources={config["release"]:config["source"]},
            request=dict(id="ticket",environment="s3",release=config["release"],deadline=future)))
        return config,state

    def test_privileged_provisioning_is_bound_to_the_live_operation(self):
        config,state = self.state()
        with tempfile.TemporaryDirectory() as tmp:
            path=Path(tmp)/"journal.json"
            def check(value):
                path.write_text(json.dumps(value))
                return fixture_bootstrap.current(config,"42")
            with patch("bootstrap_fixture.JOURNAL",path):
                self.assertTrue(check(state))
                pending=copy.deepcopy(state);pending["operation"]=None;pending["in_flight"]=None
                self.assertFalse(check(pending))
                pending=copy.deepcopy(state);pending["operation"]["phase"]="approved";pending["in_flight"]=None
                self.assertFalse(check(pending))
                for changed in ("source","run","environment","deadline","closed","tester-open"):
                    bad=copy.deepcopy(state)
                    if changed=="source":bad["operation"]["sources"][config["release"]]="c"*40
                    if changed=="run":bad["operation"]["run"]="43"
                    if changed=="environment":bad["operation"]["request"]["environment"]="s2"
                    if changed=="deadline":bad["operation"]["request"]["deadline"]="2000-01-01T00:00:00+00:00"
                    if changed=="closed":bad["phase"]="closed"
                    if changed=="tester-open":bad["tester_open"]=True
                    with self.subTest(changed=changed),self.assertRaises(RecoveryRequired):check(bad)

    def inputs(self):
        fixture=dict(tester={"identifier":"synthetic-user","password":"fixture-only"},
                     moderator={"identifier":"synthetic-moderator","password":"fixture-only"},
                     slug="synthetic-problem",submission={"problem_id":None},custom_case={},expected_stdout="5")
        config=dict(system_id="123",auth_version=1,moderator_id="synthetic-owner",origin="https://smoke.testing.invalid",
                    tls={},problem=dict(title="Synthetic problem",time_limit=1,memory_limit=64))
        admin=dict(id=7,slug=fixture["slug"],author_id=config["moderator_id"],title=config["problem"]["title"],
                   time_limit=1,memory_limit=64,is_hidden=False,
                   testcase=dict(has_testcase=True,problem_id=7,test_count=4,version=1))
        return config,fixture,admin

    def test_real_api_binding_rejects_unexpected_owner_limits_and_metadata(self):
        config,fixture,admin=self.inputs()
        public=dict(id=7,slug=fixture["slug"])
        self.assertEqual(fixture_bootstrap.bind_fixture(config,fixture,admin,public)["submission"]["problem_id"],7)
        for key,value in (("id",True),("author_id","another-user"),("is_hidden",True),("time_limit",2)):
            with self.subTest(key=key),self.assertRaises(RecoveryRequired):
                fixture_bootstrap.bind_fixture(config,fixture,dict(admin,**{key:value}),public)
        for key,value in (("has_testcase",False),("problem_id",8),("test_count",3),("version",True)):
            bad=dict(admin,testcase=dict(admin["testcase"],**{key:value}))
            with self.subTest(key=key),self.assertRaises(RecoveryRequired):
                fixture_bootstrap.bind_fixture(config,fixture,bad,public)

    def test_s2_operator_provisions_before_binding_and_refuses_wrong_provenance(self):
        self.provision_slot("s2")

    def test_operator_provisions_before_binding_and_refuses_wrong_provenance(self):
        self.provision_slot("s3")

    def provision_slot(self, slot):
        config,fixture,admin=self.inputs()
        with tempfile.TemporaryDirectory() as tmp:
            root=Path(tmp);data=root/(slot+"-fixture");data.mkdir()
            (root/"slot").write_text(slot);(root/"node-role").write_text("app")
            (data/"auth-fixtures.sql").write_bytes(b"fixture approved SQL")
            (data/"testcases.zip").write_bytes(b"fixture approved ZIP")
            (data/"smoke-fixture.pending-binding.json").write_text(json.dumps(fixture))
            config.update(auth_sql_sha256=hashlib.sha256(b"fixture approved SQL").hexdigest(),
                          testcases_sha256=hashlib.sha256(b"fixture approved ZIP").hexdigest())
            client=Mock()
            client.request.side_effect=[{"access_token":"fixture-only"},{}, {"id":7,"slug":fixture["slug"]},
                dict(admin,is_hidden=True,testcase={"has_testcase":False}),{}, {},admin,{"id":7,"slug":fixture["slug"]}]
            with patch("bootstrap_fixture.CONFIG",root),patch("bootstrap_fixture.os.geteuid",return_value=0), \
                 patch("bootstrap_fixture.protected",side_effect=lambda p:Path(p).read_bytes()), \
                 patch("bootstrap_fixture.wait_for_operation") as wait, \
                 patch("bootstrap_fixture.current",return_value=True),patch("bootstrap_fixture.Client",return_value=client), \
                 patch("bootstrap_fixture.subprocess.run",return_value=SimpleNamespace(returncode=0,stdout="1\n")) as sql, \
                 patch("bootstrap_fixture.os.fchown"),patch("bootstrap_fixture.pwd.getpwnam",return_value=SimpleNamespace(pw_gid=1000)):
                fixture_bootstrap.provision(config,"42",wait_for_run=True)
                wait.assert_called_once_with("42")
                self.assertEqual(sql.call_count,2)
                self.assertIn("expected_system_id=123",sql.call_args.args[0])
                self.assertEqual(json.loads((root/"smoke-fixture.json").read_text())["submission"]["problem_id"],7)
                self.assertEqual((root/"smoke-fixture.json").stat().st_mode & 0o777,0o640)
                sql.reset_mock()
                with self.assertRaises(RecoveryRequired):
                    fixture_bootstrap.provision(dict(config,auth_sql_sha256="0"*64),"42")
                sql.assert_not_called()
                wait.side_effect = RecoveryRequired("requested delivery run did not arrive")
                client.reset_mock()
                with self.assertRaises(RecoveryRequired):
                    fixture_bootstrap.provision(config,"42",wait_for_run=True)
                sql.assert_not_called()
                client.request.assert_not_called()

    def test_s2_exact_operation_binding_rejects_cross_slot_or_expired_authority(self):
        config, state = self.state()
        state["operation"]["request"]["environment"] = "s2"
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "journal.json"
            path.write_text(json.dumps(state))
            with patch("bootstrap_fixture.JOURNAL", path):
                self.assertTrue(fixture_bootstrap.current(config, "42", "s2"))
                with self.assertRaises(RecoveryRequired):
                    fixture_bootstrap.current(config, "42", "s3")
                with self.assertRaises(RecoveryRequired):
                    fixture_bootstrap.current(config, "43", "s2")
                state["operation"]["request"]["deadline"] = "2000-01-01T00:00:00+00:00"
                path.write_text(json.dumps(state))
                with self.assertRaises(RecoveryRequired):
                    fixture_bootstrap.current(config, "42", "s2")

    def test_slot_specific_private_tls_origin(self):
        for slot, host in (("s2", "smoke.staging.invalid"), ("s3", "smoke.testing.invalid")):
            with patch("bootstrap_fixture.ssl.create_default_context") as tls:
                fixture_bootstrap.Client("https://" + host, dict(ca="ca", cert="cert", key="key"), lambda: None, slot)
                tls.assert_called_once_with(cafile="ca")
                tls.return_value.load_cert_chain.assert_called_once_with("cert", "key")
            wrong = "smoke.testing.invalid" if slot == "s2" else "smoke.staging.invalid"
            with self.assertRaises(RecoveryRequired):
                fixture_bootstrap.Client("https://" + wrong, {}, lambda: None, slot)

    def test_fixture_transport_accepts_only_existing_private_https_origin(self):
        for origin in ("http://smoke.testing.invalid","https://other.invalid","https://smoke.staging.invalid",
                       "https://smoke.testing.invalid:444","https://user@smoke.testing.invalid"):
            with self.subTest(origin=origin),self.assertRaises(RecoveryRequired):
                fixture_bootstrap.Client(origin,{},lambda:None)

    def test_protected_inputs_reject_symlinks(self):
        with tempfile.TemporaryDirectory() as tmp:
            source=Path(tmp)/"source";source.write_text("fixture-only")
            link=Path(tmp)/"link";link.symlink_to(source)
            with self.assertRaises(OSError):fixture_bootstrap.protected(link)


class CleanDrain(unittest.TestCase):
    """Reproduce the retained drain failure without Azure or a guest runtime."""

    def setUp(self):
        self.status = dict(phase="draining", generation="window", submission_uid="prior",
                           in_flight=None, epochs={"app": "app", "judge": "judge"},
                           window_boots={"app": "boot-app", "judge": "boot-judge"})
        self.nodes = {r: Mock() for r in ("app", "judge")}
        self.views = {r: dict(epoch=r, boot_id="boot-" + r, reported_at=100,
                             containers=[], exited=[]) for r in self.nodes}
        self.views["app"]["exited"] = [dict(workload="submission-service", uid="prior", finished_at=99)]
        for role, node in self.nodes.items():
            node.observation.side_effect = lambda role=role: copy.deepcopy(self.views[role])
        self.activation = Mock()
        self.cluster = patch("drain_work.Cluster", side_effect=lambda role, _: self.nodes[role]).start()
        self.clock = patch("drain_work.time.time", return_value=100).start()
        self.probe = patch("drain_work.subprocess.check_output", side_effect=[b'{"kafka":0}', b'{"outbox":0}']).start()
        self.addCleanup(patch.stopall)

    def finish(self):
        import drain_work
        drain_work.finish(self.activation, {"kafka_ip": "192.0.2.1"}, "/protected/rollout.kubeconfig", self.status)

    def test_valid_observations_attest_only_after_positive_exit_and_retained_queries(self):
        self.finish()
        self.cluster.assert_any_call("app", "/protected/rollout.kubeconfig")
        self.cluster.assert_any_call("judge", "/protected/rollout.kubeconfig")
        self.nodes["app"].scale.assert_called_once_with("submission-service", 0)
        self.nodes["judge"].scale.assert_called_once_with("judge-worker", 0)
        self.assertEqual(self.probe.call_count, 2)
        self.activation.call.assert_called_once_with("drained", generation="window", epoch="app",
                                                   uid="prior", ceased=True, retained={"kafka": 0, "outbox": 0})

    def test_missing_and_http_403_observations_do_not_attest(self):
        import subprocess
        for error in (KeyError("observation"), subprocess.CalledProcessError(1, "kubectl", stderr="Forbidden (403): astra-poller cannot get configmaps/node-observation")):
            with self.subTest(error=type(error).__name__):
                self.nodes["app"].observation.side_effect = error
                with self.assertRaises((KeyError, subprocess.CalledProcessError)):
                    self.finish()
                self.activation.call.assert_not_called()
                self.probe.assert_not_called()

    def test_stale_malformed_or_inconsistent_observations_fail_closed(self):
        changes = [{"reported_at": 89}, {"reported_at": 101}, {"containers": {}},
                   {"exited": {}}, {"epoch": "other"}, {"boot_id": "reboot"},
                   {"exited": [{"workload": "submission-service", "uid": "prior"}]},
                   {"containers": [{}]}]
        for role in self.nodes:
            original = copy.deepcopy(self.views[role])
            for change in changes:
                with self.subTest(role=role, change=change):
                    self.views[role] = dict(original, **change)
                    with self.assertRaises(RecoveryRequired):
                        self.finish()
                    self.activation.call.assert_not_called()
                    self.probe.assert_not_called()
            self.views[role] = original

    def test_running_submission_or_judge_never_attests(self):
        for role, workload in (("app", "submission-service"), ("judge", "go-judge")):
            with self.subTest(role=role):
                self.views[role]["containers"] = [dict(workload=workload, uid="live")]
                with patch("drain_work.time.monotonic", side_effect=[0, 21]):
                    with self.assertRaisesRegex(RecoveryRequired, "termination"):
                        self.finish()
                self.views[role]["containers"] = []
                self.activation.call.assert_not_called()

    def test_missing_positive_prior_submission_exit_never_attests(self):
        self.views["app"]["exited"] = []
        with self.assertRaisesRegex(RecoveryRequired, "Submission UID exit"):
            self.finish()
        self.activation.call.assert_not_called()

    def test_running_migration_with_no_in_flight_operation_never_attests(self):
        self.assertIsNone(self.status["in_flight"])
        self.views["app"]["containers"] = [dict(workload="migrate", uid="live-migration")]
        with self.assertRaisesRegex(RecoveryRequired, "active migration"):
            self.finish()
        self.activation.call.assert_not_called()
        self.probe.assert_not_called()

    def test_migration_and_deployment_fences_block_drain_before_scaling(self):
        for change in ({"in_flight": {"workload": "migrate"}}, {"in_flight": {"workload": "submission-service"}},
                       {"phase": "ready"}, {"generation": None}, {"epochs": {}}, {"window_boots": {}}):
            with self.subTest(change=change):
                self.status.update(change)
                with self.assertRaises(RecoveryRequired):
                    self.finish()
                self.activation.call.assert_not_called()
                self.nodes["app"].scale.assert_not_called()
                self.nodes["judge"].scale.assert_not_called()
                self.status = dict(phase="draining", generation="window", submission_uid="prior", in_flight=None,
                                   epochs={"app": "app", "judge": "judge"},
                                   window_boots={"app": "boot-app", "judge": "boot-judge"})

    def test_actual_kubernetes_read_uses_fixed_namespace_and_config(self):
        from kube_rollout import Cluster
        import time
        for role in ("app", "judge"):
            with self.subTest(role=role), patch("kube_rollout.subprocess.run", return_value=SimpleNamespace(stdout=json.dumps({"data": {"observation": json.dumps(dict(self.views[role], reported_at=time.time()))}}))) as command:
                Cluster(role, "/protected/rollout.kubeconfig").observation()
                args = command.call_args.args[0]
                self.assertIn("astracode-" + role, args)
                self.assertIn("/protected/rollout.kubeconfig", args)
                self.assertEqual(args[-4:-2], ["get", "configmap/node-observation"])

    def test_independent_emergency_path_still_operates_after_drain_403(self):
        import subprocess
        from emergency import run, vm_pair
        subscription = "11111111-1111-1111-1111-111111111111"
        self.nodes["app"].observation.side_effect = subprocess.CalledProcessError(1, "kubectl")
        with self.assertRaises(subprocess.CalledProcessError):
            self.finish()
        self.activation.call.assert_not_called()
        states = iter(["PowerState/running"] * 2 + ["PowerState/deallocated"] * 2)
        with patch("emergency.cli", return_value={"id": subscription, "state": "Enabled"}), \
                patch("emergency.observed", side_effect=lambda _: next(states)), \
                patch("emergency.subprocess.run") as deallocate:
            result = run("s2", subscription, False, wait=lambda _: None)
        self.assertEqual(set(result.values()), {"PowerState/deallocated"})
        self.assertEqual(deallocate.call_count, 2)
        self.assertEqual({call.args[0][4] for call in deallocate.call_args_list},
                         set(vm_pair("s2", subscription).values()))


if __name__ == "__main__":
    unittest.main()
