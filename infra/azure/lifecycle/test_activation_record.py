from datetime import datetime, timedelta, timezone
import unittest
import uuid

from activation_record import APP, JUDGE, transition
from node_state import RecoveryRequired


class Records(unittest.TestCase):
    def setUp(self):
        self.t = datetime.now(timezone.utc)
        self.uid = str(uuid.uuid4())
        self.req = dict(
            id=self.uid,
            release="release",
            environment="s3",
            session="session",
            app_epoch="app",
            judge_epoch="judge",
            deadline=(self.t + timedelta(minutes=4)).isoformat(),
            action="deploy",
        )
        images = {n: "repo/" + n for n in APP | JUDGE}
        configs = {n: "config/" + n for n in images}
        self.versions = dict(auth=1, problem=1, submission=1)
        self.op = dict(
            phase="approved",
            request=self.req,
            before={"clean_drain": True},
            termination={},
            expected=dict(
                versions=self.versions,
                images=images,
                workloads=configs,
                config="aggregate",
            ),
            migration={"release": "release"},
        )
        self.state = dict(
            operation=self.op,
            phase="starting",
            generation="session",
            epochs={"app": "app", "judge": "judge"},
            expires=self.req["deadline"],
            heartbeat=self.t.isoformat(),
            contest=False,
            verified_releases={},
        )
        self.obs = {
            r: dict(
                boot="boot-" + r,
                epoch=r,
                containers={
                    n: dict(
                        uid=n,
                        container="c-" + n,
                        workload=n,
                        image=images[n],
                        config=configs[n],
                    )
                    for n in names
                },
            )
            for r, names in (("app", APP), ("judge", JUDGE))
        }
        self.run_action("poll")

    def run_action(self, action, **args):
        return transition(
            self.state, action, dict(operation=self.uid, **args), self.t, lambda *a: {}
        )

    def test_restart_needs_new_operation(self):
        self.run_action("begin", release="release")
        self.run_action("close")
        pod = str(uuid.uuid4())
        self.run_action("bind-migration", uid=pod)
        with self.assertRaises(RecoveryRequired):
            self.run_action("bind-migration", uid=str(uuid.uuid4()))
        self.assertEqual(self.run_action("authorization")["migration_uid"], pod)
        with self.assertRaises(RecoveryRequired):
            self.run_action("open")
        self.t += timedelta(seconds=16)
        with self.assertRaises(RecoveryRequired):
            self.run_action("authorization")
        self.run_action("recovery-required")
        self.assertEqual(self.state["in_flight"], self.uid)
        self.run_action("poll")
        with self.assertRaises(RecoveryRequired):
            self.run_action("authorization")
        self.assertFalse(self.state["tester_open"])

    def test_verified_activation(self):
        self.assertEqual(self.run_action("authorization")["allowed_workloads"], [])
        self.run_action("begin", release="release")
        with self.assertRaises(RecoveryRequired):
            self.run_action("complete", versions={}, observed=self.obs)
        self.run_action("complete", versions=self.versions, observed=self.obs)
        self.assertFalse(self.state["tester_open"])
        self.run_action("open")
        self.assertTrue(self.state["tester_open"])
        self.assertTrue(
            self.run_action("verified", digest="release", versions=self.versions)[
                "verified"
            ]
        )
        self.assertNotIn(
            "migrate", self.run_action("authorization")["allowed_workloads"]
        )
        self.assertIsNone(self.state["in_flight"])
        self.assertEqual(self.state["submission_uid"], "submission-service")

    def test_stale_controller_and_epoch(self):
        self.run_action("begin", release="release")
        self.t += timedelta(minutes=3)
        self.run_action("app-heartbeat")
        with self.assertRaises(RecoveryRequired):
            self.run_action("authorization")
        self.state["heartbeat"] = self.t.isoformat()
        self.state["epochs"]["judge"] = "reboot"
        with self.assertRaises(RecoveryRequired):
            self.run_action("authorization")


class LocalJournal(unittest.TestCase):
    def setUp(self):
        from pathlib import Path
        from tempfile import TemporaryDirectory
        from activation_record import APP, JUDGE, Journal

        self.scratch = TemporaryDirectory()
        self.addCleanup(self.scratch.cleanup)
        self.directory = Path(self.scratch.name)
        self.now = datetime(2026, 11, 28, 12, tzinfo=timezone.utc)
        self.views = {
            role: dict(boot=role + "-boot", epoch=role + "-epoch", retired_jobs=[])
            for role in ("app", "judge")
        }
        self.digest = "sha256:" + "d" * 64
        self.source = "a" * 40
        workloads = {name: "sha256:" + "1" * 64 for name in APP | JUDGE | {"migrate"}}
        self.release = dict(
            digest=self.digest,
            versions=dict(auth=1, problem=1, submission=1),
            images={},
            migration_package={},
            environments={"s3": {"workloads": workloads, "digest": "expected"}},
        )
        self.settings = dict(
            daily_window=dict(earliest_start="0700", shutdown="1800"),
            contest_windows=[],
            migration={"system_id": "10", "recovery_point": "test"},
        )
        self.catalog = type("FixtureCatalog", (), {"load": lambda *_: self.release})()
        self.observed = lambda: self.views
        self.journal = Journal(
            self.directory,
            "s3",
            self.settings,
            self.catalog,
            self.observed,
            clock=lambda: self.now,
            mount=lambda _: True,
        )

    def open(self):
        self.journal.open(approval="owner/window", date="2026-11-28")

    def submit(self, action="deploy", run="123", recovery=None):
        return self.journal.submit(
            action,
            self.source,
            self.digest,
            self.source,
            self.digest,
            run,
            "1",
            recovery,
        )["ticket"]

    def test_no_admission_from_missing_mount_or_unapproved_time(self):
        with self.assertRaises(RecoveryRequired):
            self.open()
        self.journal.initialize()
        self.now = self.now.replace(hour=19)
        with self.assertRaises(RecoveryRequired):
            self.open()
        self.journal.mount = lambda _: False
        with self.assertRaisesRegex(RecoveryRequired, "data mount"):
            self.journal.act("tester")

    def test_reviewed_schema_two_bridge_requires_real_verification_before_rollback(self):
        """A reviewed forward release is not fabricated verified history."""
        import copy
        self.journal.initialize()
        self.open()
        old = copy.deepcopy(self.release)
        bridge = copy.deepcopy(old)
        bridge.update(digest="sha256:" + "b" * 64,
                      versions=dict(auth=1, problem=2, submission=1))
        backing = {"postgres", "redis", "kafka", "minio"}
        bridge["images"] = {name: "repo/" + name for name in APP | JUDGE | backing}
        releases = {old["digest"]: old, bridge["digest"]: bridge}
        self.catalog.load = lambda digest, source: releases[digest]
        state = self.journal.read()
        state["last_verified"] = old["digest"]
        state["verified_releases"][old["digest"]] = {"versions": old["versions"]}
        self.journal.save(state)

        def submit(fallback):
            return self.journal.submit("deploy", "b" * 40, bridge["digest"],
                                       "b" * 40 if fallback == bridge["digest"] else self.source,
                                       fallback, "125", "1", None)["ticket"]

        with self.assertRaisesRegex(RecoveryRequired, "target schema"):
            submit(old["digest"])
        with self.assertRaisesRegex(RecoveryRequired, "reviewed history"):
            submit(bridge["digest"])
        self.settings["reviewed_forward_rollback"] = [bridge["digest"]]
        operation = submit(bridge["digest"])
        self.assertNotIn(bridge["digest"], self.journal.read()["verified_releases"])
        self.assertFalse(self.journal.act("verified", operation=operation,
                                         digest=bridge["digest"], versions=bridge["versions"])["verified"])
        self.journal.act("begin", operation=operation, release=bridge["digest"])
        self.assertNotIn(bridge["digest"], self.journal.read()["verified_releases"])
        observed = {
            role: dict(self.views[role], containers={
                name: dict(uid=name, container="c-" + name, workload=name,
                           image=bridge["images"][name],
                           config=bridge["environments"]["s3"]["workloads"][name])
                for name in names})
            for role, names in (("app", APP), ("judge", JUDGE))}
        observed["app"]["backing"] = {name: bridge["images"][name] for name in backing}
        # The production complete transition alone records verified history.
        self.journal.act("complete", operation=operation,
                         versions=bridge["versions"], observed=observed)
        self.assertTrue(self.journal.act("verified", operation=operation,
                                        digest=bridge["digest"], versions=bridge["versions"])["verified"])

    def test_single_run_and_changed_epoch_close_rolling_authorization(self):
        self.journal.initialize()
        self.open()
        operation = self.submit()
        with self.assertRaises(RecoveryRequired):
            self.submit(run="124")
        self.journal.act("begin", operation=operation, release=self.digest)
        self.assertTrue(self.journal.act("tester")["smoke"])
        self.assertFalse(self.journal.act("tester")["tester"])
        self.views["judge"]["epoch"] = "different"
        self.journal.observe_current(**self.views)
        self.assertFalse(self.journal.act("tester")["smoke"])
        with self.assertRaises(RecoveryRequired):
            self.journal.act("authorization", operation=operation)

    def test_submit_with_advancing_clock_uses_the_refreshed_observation_time(self):
        def advancing():
            self.now += timedelta(microseconds=1)
            return self.now
        self.journal.clock = advancing
        self.journal.initialize()
        self.open()
        ticket = self.submit()
        self.assertEqual(self.journal.read()["operation"]["request"]["id"], ticket)
        self.assertLessEqual(self.journal.observed_at, self.now)

    def test_refresh_during_submit_still_rejects_changed_epoch(self):
        self.journal.initialize()
        self.open()
        self.journal.observe = lambda: dict(self.views, judge=dict(self.views["judge"], epoch="changed"))
        with self.assertRaisesRegex(RecoveryRequired, "window changed"):
            self.submit()
        self.assertIsNone(self.journal.read()["operation"])
        self.assertEqual(self.journal.read()["phase"], "draining")

    def test_reboot_preserves_retained_migration_and_requires_exact_recovery(self):
        self.journal.initialize()
        self.open()
        operation = self.submit()
        self.journal.act("begin", operation=operation, release=self.digest)
        self.journal.generation = None
        self.assertFalse(self.journal.act("tester")["tester"])
        self.open()
        with self.assertRaisesRegex(RecoveryRequired, "new App boot"):
            self.submit(
                "recover",
                "124",
                {"operation": operation, "versions": self.release["versions"]},
            )
        self.views["app"] = dict(self.views["app"], epoch="fresh", boot="fresh")
        self.journal.generation = None
        self.open()
        with self.assertRaisesRegex(RecoveryRequired, "explicit recovery"):
            self.submit(run="124")
        with self.assertRaisesRegex(RecoveryRequired, "interrupted operation"):
            self.submit(
                "recover",
                "124",
                {"operation": "wrong", "versions": self.release["versions"]},
            )
        ticket = self.submit(
            "recover",
            "124",
            {"operation": operation, "versions": self.release["versions"]},
        )
        self.assertNotEqual(ticket, operation)
        self.journal.act("begin", operation=ticket, release=self.digest)
        self.assertNotIn(
            "migrate",
            self.journal.act("authorization", operation=ticket)["allowed_workloads"],
        )

    def sealed_recovery(self):
        self.journal.initialize()
        self.open()
        failed = self.submit()
        self.journal.act("begin", operation=failed, release=self.digest)
        self.views["app"] = dict(self.views["app"], epoch="fresh", boot="fresh")
        self.journal.generation = None
        self.open()
        versions = dict(auth=0, problem=0, submission=0)
        recovered = self.submit("recover", "124", dict(operation=failed, versions=versions))
        self.journal.act("begin", operation=recovered, release=self.digest)
        self.journal.act("sealed-recovery", operation=recovered, versions=versions)
        self.journal.close()
        self.journal.generation = None
        return recovered

    def test_reopened_window_preserves_sealed_recovery_for_separate_forward(self):
        recovered = self.sealed_recovery()
        self.open()
        self.assertIsNone(self.journal.read()["in_flight"])
        forward = self.submit(run="125")
        state = self.journal.read()
        self.assertNotEqual(forward, recovered)
        self.assertEqual(state["operation"]["termination"]["sealed_recovery"], recovered)
        self.assertIsNone(state.get("forward_required"))
        self.assertFalse(state["tester_open"])

    def test_reopen_requires_recovery_when_sealed_epochs_or_binding_change(self):
        import copy
        recovered = self.sealed_recovery()
        original = self.journal.read()
        for changed in ("epoch", "operation", "release", "versions", "action", "phase"):
            with self.subTest(changed=changed):
                state = copy.deepcopy(original)
                self.views["app"]["epoch"] = "fresh"
                if changed == "epoch":
                    self.views["app"]["epoch"] = "another-boot"
                elif changed in {"operation", "release", "versions"}:
                    key = "recovery" if changed == "operation" else changed
                    state["forward_required"][key] = "changed"
                elif changed == "action":
                    state["operation"]["request"]["action"] = "deploy"
                else:
                    state["operation"]["phase"] = "recovery-required"
                self.journal.save(state)
                self.journal.generation = None
                self.open()
                self.assertEqual(self.journal.read()["in_flight"], recovered)
                with self.assertRaisesRegex(RecoveryRequired, "explicit recovery"):
                    self.submit(run="125")

    def test_new_boot_reconciles_the_sealed_recovery_before_a_new_forward(self):
        recovered = self.sealed_recovery()
        self.views["app"] = dict(self.views["app"], epoch="next", boot="next")
        self.open()
        self.assertEqual(self.journal.read()["in_flight"], recovered)
        versions = dict(auth=0, problem=0, submission=0)
        renewed = self.submit("recover", "125", dict(operation=recovered, versions=versions))
        self.assertIsNone(self.journal.read().get("forward_required"))
        self.journal.act("begin", operation=renewed, release=self.digest)
        self.journal.act("sealed-recovery", operation=renewed, versions=versions)
        self.journal.close()
        self.journal.generation = None
        self.open()
        self.assertIsNone(self.journal.read()["in_flight"])
        self.submit(run="126")
        self.assertEqual(self.journal.read()["operation"]["termination"]["sealed_recovery"], renewed)

    def test_new_boot_does_not_discard_a_mismatched_sealed_recovery(self):
        import copy
        recovered = self.sealed_recovery()
        original = self.journal.read()
        for field in ("recovery", "release", "versions", "epochs"):
            with self.subTest(field=field):
                state = copy.deepcopy(original)
                state["forward_required"][field] = "changed"
                self.journal.save(state)
                self.views["app"] = dict(self.views["app"], epoch="next", boot="next")
                self.journal.generation = None
                self.open()
                before = self.journal.read()
                with self.assertRaises(RecoveryRequired):
                    self.submit("recover", "125", dict(operation=recovered, versions=dict(auth=0, problem=0, submission=0)))
                self.assertEqual(self.journal.read(), before)

    def failed_forward(self, legacy=False):
        self.sealed_recovery()
        self.open()
        proof = self.journal.read()["forward_required"]
        forward = self.submit(run="125")
        self.journal.act("begin", operation=forward, release=self.digest)
        self.journal.act("recovery-required", operation=forward)
        self.journal.close()
        if legacy:
            state = self.journal.read()
            state["forward_required"] = proof
            self.journal.save(state)
        self.journal.generation = None
        self.views["app"] = dict(self.views["app"], epoch="next", boot="next")
        self.open()
        return forward

    def test_failed_forward_can_be_recovered_after_a_new_boot(self):
        forward = self.failed_forward()
        self.assertIsNone(self.journal.read().get("forward_required"))
        recovered = self.submit("recover", "126", dict(operation=forward, versions=dict(auth=0, problem=0, submission=0)))
        self.assertEqual(self.journal.read()["operation"]["migration"]["reconcile_attempt"], forward)
        self.assertNotEqual(recovered, forward)

    def test_legacy_consumed_proof_requires_its_exact_forward_binding(self):
        import copy
        forward = self.failed_forward(legacy=True)
        original = self.journal.read()
        for field in ("recovery", "release", "epochs"):
            with self.subTest(field=field):
                state = copy.deepcopy(original)
                state["forward_required"][field] = "changed"
                self.journal.save(state)
                with self.assertRaises(RecoveryRequired):
                    self.submit("recover", "126", dict(operation=forward, versions=dict(auth=0, problem=0, submission=0)))
                self.assertEqual(self.journal.read(), state)
        self.journal.save(original)
        self.submit("recover", "126", dict(operation=forward, versions=dict(auth=0, problem=0, submission=0)))
        self.assertIsNone(self.journal.read().get("forward_required"))

    def test_verified_run_does_not_open_access_without_exact_handoff(self):
        from activation_record import APP, JUDGE

        backing = ("postgres", "redis", "kafka", "minio")
        self.release["images"] = {
            name: f"approved/{name}" for name in (*APP, *JUDGE, *backing)
        }
        self.journal.initialize()
        self.open()
        ticket = self.submit()
        self.journal.act("begin", operation=ticket, release=self.digest)
        config = self.release["environments"]["s3"]["workloads"]
        observed = {
            role: dict(
                boot=self.views[role]["boot"],
                epoch=self.views[role]["epoch"],
                containers={
                    name: dict(
                        uid=name,
                        container=name,
                        workload=name,
                        image=self.release["images"][name],
                        config=config[name],
                    )
                    for name in workloads
                },
            )
            for role, workloads in (("app", APP), ("judge", JUDGE))
        }
        observed["app"]["backing"] = {
            name: self.release["images"][name] for name in backing
        }
        self.journal.act(
            "complete",
            operation=ticket,
            versions=self.release["versions"],
            observed=observed,
        )
        self.journal.act("open", operation=ticket)
        self.assertEqual(self.journal.status(ticket)["smoke"], "passed")
        self.assertFalse(self.journal.act("tester")["tester"])
        with self.assertRaises(RecoveryRequired):
            self.journal.admit_testers("124", ticket, self.digest)
        self.journal.admit_testers("123", ticket, self.digest)
        self.assertTrue(self.journal.act("tester")["tester"])
        with self.assertRaises(RecoveryRequired):
            self.journal.admit_testers("123", ticket, self.digest)

    def test_observation_and_daily_cutoff_close_without_workflow(self):
        self.journal.initialize()
        self.open()
        operation = self.submit()
        self.journal.act("begin", operation=operation, release=self.digest)
        self.now += timedelta(seconds=16)
        self.assertFalse(self.journal.act("tester")["smoke"])
        self.journal.observe_current(**self.views)
        self.assertTrue(self.journal.act("tester")["smoke"])
        self.now = self.now.replace(hour=17, minute=58)
        self.assertEqual(
            self.journal.observe_current(**self.views)["phase"], "draining"
        )
        self.assertFalse(self.journal.act("tester")["tester"])

    def test_drain_status_binds_both_boots_and_retains_incomplete_recovery(self):
        self.journal.initialize()
        self.open()
        operation = self.submit()
        self.journal.act("begin", operation=operation, release=self.digest)
        self.journal.close()
        status = self.journal.observe_current(**self.views)
        self.assertEqual(status["epochs"], {r: self.views[r]["epoch"] for r in self.views})
        self.assertEqual(status["window_boots"], {r: self.views[r]["boot"] for r in self.views})
        self.assertEqual(status["in_flight"], operation)
        with self.assertRaisesRegex(RecoveryRequired, "safe termination"):
            self.journal.act("drained", generation=status["generation"],
                             epoch=status["epochs"]["app"], uid=status["submission_uid"],
                             ceased=True, retained={})
        self.journal.act("recovery-required", operation=operation)
        retained = self.journal.read()
        self.assertFalse(retained["clean_drain"])
        self.assertFalse(retained["tester_open"])
        self.assertEqual(retained["operation"]["phase"], "recovery-required")


if __name__ == "__main__":
    unittest.main()
