"""Offline S1 projection tests using the repository's real accepted selection."""
from copy import deepcopy
from datetime import datetime, timedelta, timezone
import json
from pathlib import Path
import subprocess
import unittest
import runpy
from unittest.mock import patch
import s1_preflight

import yaml

from policy import Refused, digest
from cluster_check import destination, runtime
from production import ACCEPTANCE, FILES, SNAPSHOT, render, validate_evidence, verify_grafana, verify_workloads

ROOT = Path(__file__).resolve().parents[2]


class Production(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.input = {n: (ROOT/SNAPSHOT/'staging'/n).read_bytes() for n in (*FILES, 'release.json')}
        cls.release = json.loads(cls.input['release.json'])
        cls.output = render(cls.input, cls.release)
        cls.docs = [o for raw in cls.output.values() for o in yaml.safe_load_all(raw)]

    def test_evidence_cli_forwards_pinned_client(self):
        script = runpy.run_path(str(ROOT / 'scripts/release/staging-evidence.py'))
        main = script['main']
        marker = object()
        path = ROOT / SNAPSHOT / 'staging/release.json'
        with patch.dict(main.__globals__, client=lambda context, uid: marker), \
                patch.dict(main.__globals__, collect=lambda rev, obs, kube: self.assertIs(kube, marker)), \
                patch('sys.argv', ['evidence', 'a'*40, str(path), '--context', 's2', '--cluster-uid', 'uid']), \
                patch('builtins.print'):
            main()

    def test_catalog_scope_cannot_be_transferred_to_another_release(self):
        with self.assertRaisesRegex(ValueError, "wrong scoped release"):
            s1_preflight.build("a"*40, {}, {"scope": s1_preflight.DSA_SCOPE}, "v1.0.2")

    def test_pair_requires_matching_review_and_acceptance(self):
        plan = dict(acceptance=None, release=self.release, content=dict(
            application='0'*40, release='held', review='pending'))
        self.assertEqual(len(s1_preflight.blockers(plan)), 3)
        plan['acceptance'] = 'sha256:' + '1'*64
        plan['content'].update(application=self.release['source'], release='approved')
        self.assertEqual(len(s1_preflight.blockers(plan)), 1)
        plan['content']['review'] = 'approved'
        self.assertFalse(s1_preflight.blockers(plan))

    def test_migration_image_matches_exact_package(self):
        release = self.release
        plan = dict(release=release, contract=14)
        package = {"migration.sql": "YQ=="}
        files = s1_preflight.migration_files(package, 14)
        files["sha256sums"] = "0"*64
        output = "".join(f"{v}  ./{k}\n" for k, v in files.items())
        with patch.object(s1_preflight, 'verify_selection', return_value=dict(migration_package=package)), \
                patch('subprocess.check_output', return_value=output) as command:
            s1_preflight.check_image(plan, {})
            command.return_value = output.replace("migration.sql", "wrong.sql")
            with self.assertRaisesRegex(Refused, "migration image"):
                s1_preflight.check_image(plan, {})

    def test_wrong_archive_digest_stops_before_parsing(self):
        with self.assertRaisesRegex(Refused, 'artifact digest mismatch'):
            s1_preflight.content(Path(__file__), 'sha256:' + '0'*64)

    def test_s2_mail_destination_is_not_promoted(self):
        items = list(yaml.safe_load_all(self.input["workloads.yaml"]))
        auth, = [obj for obj in items if obj["kind"] == "NetworkPolicy" and obj["metadata"]["name"] == "auth-service"]
        rules = auth["spec"]["egress"]
        rules[:] = [r for r in rules if not any(p.get("port") == 587 for p in r.get("ports", []))]
        rules.append({"to": [{"ipBlock": {"cidr": "192.178.226.108/32"}}], "ports": [{"protocol": "TCP", "port": 587}]})
        def project():
            return render(self.input | {"workloads.yaml": yaml.safe_dump_all(items).encode()}, self.release)
        self.assertNotIn("192.178.226.108/32", str(project()))
        rules[-1]["to"][0]["ipBlock"]["cidr"] = "0.0.0.0/0"
        with self.assertRaises(Refused):
            project()

    def test_runtime_and_boundaries(self):
        self.assertEqual(self.output, render(self.input, self.release))
        self.assertEqual(len(self.release['images']), 22)
        for raw in self.output.values():
            self.assertNotRegex(raw, rb'(?i)\bstaging\b|\bs2\b|10\.72\.|tester-lease|astras2')
        verify_workloads(self.docs, self.release)
        routes = [o for o in self.docs if o['kind'] in ('Ingress', 'IngressRoute')]
        self.assertEqual(len(routes), 1)
        self.assertEqual(routes[0]['spec']['routes'][0]['match'], 'Host(`astracode.app`)')
        self.assertEqual(routes[0]['spec']['tls'], {'secretName': 'production-tls'})
        for key in self.release['images']:
            bad = deepcopy(self.release)
            bad['images'][key] = "invalid:latest"
            with self.assertRaises(Refused):
                verify_workloads(self.docs, bad)

    def test_grafana_https_only(self):
        ingress, = [o for o in self.docs if o["kind"] == "IngressRoute"]
        spec = ingress["spec"]
        self.assertEqual(spec["entryPoints"], ["websecure"])
        product, grafana, assets = spec["routes"]
        self.assertEqual(product["services"], [{"name": "envoy", "port": 8080}])
        self.assertEqual(grafana["services"], [{"name": "grafana", "port": 3000,
                                             "serversTransport": "grafana-timeouts"}])
        self.assertTrue(grafana["match"].startswith(
            "Host(`astracode.app`) && (Path(`/grafana`) || PathPrefix(`/grafana/`))"))
        for denied in ("!PathPrefix(`/grafana/metrics`)", "!PathPrefix(`/grafana/api/live`)",
                       "!HeaderRegexp(`Upgrade`", "!HeaderRegexp(`Connection`"):
            self.assertIn(denied, grafana["match"])
        limits = {o["metadata"]["name"]: o["spec"] for o in self.docs
                  if o["kind"] in ("Middleware", "ServersTransport")}
        self.assertEqual(grafana["middlewares"], [{"name": "grafana-concurrency"}, {"name": "grafana-buffer"}])
        self.assertEqual(assets["match"], grafana["match"] +
                         " && PathPrefix(`/grafana/public/`) && (Method(`GET`) || Method(`HEAD`))")
        self.assertGreater(assets["priority"], grafana.get("priority", len(grafana["match"])))
        self.assertEqual(assets["services"], grafana["services"])
        self.assertEqual(assets["middlewares"], [{"name": "grafana-static-concurrency"}, {"name": "grafana-buffer"}])
        self.assertEqual(limits["grafana-static-concurrency"], {"inFlightReq": {"amount": 64}})
        self.assertEqual(limits["grafana-concurrency"]["inFlightReq"]["amount"], 8)
        self.assertEqual(limits["grafana-buffer"]["buffering"]["maxRequestBodyBytes"], 1048576)
        self.assertEqual(limits["grafana-buffer"]["buffering"]["maxResponseBodyBytes"], 4194304)
        self.assertEqual(limits["grafana-timeouts"]["forwardingTimeouts"],
                         {"dialTimeout": "2s", "idleConnTimeout": "5s", "responseHeaderTimeout": "5s"})
        self.assertNotIn("argocd", str(spec))

    def test_grafana_rejects_unsafe_defaults(self):
        docs = deepcopy(self.docs)
        config, = [o["data"] for o in docs if "grafana.ini" in o.get("data", {})]
        original = config["grafana.ini"]
        for old, new in (("[auth.anonymous]\nenabled = false", "[auth.anonymous]\nenabled = true"),
                         ("allow_sign_up = false", "allow_sign_up = true"),
                         ("role = Viewer", "role = Admin"), ("cookie_secure = true", "cookie_secure = false"),
                         ("viewers_can_edit = false", "viewers_can_edit = true")):
            with self.subTest(setting=old), self.assertRaises(Refused):
                config["grafana.ini"] = original.replace(old, new)
                verify_grafana(docs)
        config["grafana.ini"] = original
        deploy, = [o for o in docs if o["kind"] == "Deployment" and o["metadata"]["name"] == "grafana"]
        env = deploy["spec"]["template"]["spec"]["containers"][0]["env"]
        env.append({"name": "GF_AUTH_ANONYMOUS_ENABLED", "value": "true"})
        with self.assertRaises(Refused):
            verify_grafana(docs)

    def test_unreviewed_surfaces_are_rejected(self):
        for kind in ["StatefulSet", "CronJob", "Pod", "Ingress", "IngressRoute", "Job"]:
            data = dict(self.input)
            data[FILES[0]] += ("\n---\napiVersion: apps/v1\nkind: "+kind+
                               "\nmetadata: {name: extra}\nspec: {image: 'unreviewed:latest'}\n").encode()
            with self.subTest(kind=kind), self.assertRaises(Refused):
                render(data, self.release)

    def test_detached_hook(self):
        for name in FILES:
            for old in (self.release["bundle"], "key: release_format"):
                bad = dict(self.input)
                bad[name] = bad[name].replace(old.encode(), b"key: changed" if old.startswith("key:") else b"changed", 1)
                with self.subTest(name=name, old=old), self.assertRaises(Refused):
                    render(bad, self.release)

    def test_wrong_destination_or_missing_taint(self):
        nodes = [dict(metadata=dict(labels={"astracode.io/node-role":role}),
                      status=dict(addresses=[dict(type="InternalIP",address=ip)],
                                  conditions=[dict(type="Ready",status="True")]),
                      spec=dict(taints=[dict(key="astracode.io/node-role",value="judge",effect="NoSchedule")]))
                 for role,ip in (("app","10.71.0.4"),("judge","10.71.0.36"))]
        apps = []
        def kube(ns, kind):
            return dict(items=nodes if kind == "nodes" else apps)
        destination(kube)
        apps.append(dict(metadata=dict(name="astracode-staging")))
        with self.assertRaises(Refused):
            destination(kube)
        apps.clear()
        nodes[0]["status"]["addresses"][0]["address"] = "10.72.0.4"
        with self.assertRaises(Refused):
            destination(kube)
        nodes[0]["status"]["addresses"][0]["address"] = "10.71.0.4"
        nodes[1]["spec"]["taints"].clear()
        with self.assertRaises(Refused):
            destination(kube)

    def test_live_identity(self):
        pods = {}
        for obj in self.docs:
            if obj["kind"] != "Deployment":
                continue
            spec = obj["spec"]["template"]["spec"]
            statuses = [dict(name=c["name"], ready=True, imageID=c["image"]) for c in spec["containers"]]
            init = [dict(name=c["name"], imageID=c["image"], state={"terminated":{"exitCode":0}})
                    for c in spec.get("initContainers", [])]
            pods.setdefault(obj["metadata"]["namespace"], []).append(dict(metadata={}, spec=spec,
                status=dict(phase="Running", containerStatuses=statuses, initContainerStatuses=init,
                            conditions=[dict(type="Ready",status="True")])))
        def kube(ns, kind):
            return dict(items=pods[ns])
        self.assertEqual(len(runtime(kube,self.release)),20)
        pod = next(p for p in pods["astracode-app"] if p["status"]["initContainerStatuses"])
        for obj, key, value in [(pod["spec"], "ephemeralContainers", [{"name":"extra"}]),
                               (pod["status"], "conditions", []),
                               (pod["status"]["initContainerStatuses"][0],"imageID","different"),
                               (pod["status"]["initContainerStatuses"][0],"state",{"terminated":{"exitCode":1}})]:
            from unittest.mock import patch
            with patch.dict(obj,{key:value}), self.assertRaises(Refused):
                runtime(kube,self.release)
        pods["astracode-judge"][0]["status"]["containerStatuses"][0]["imageID"]="different"
        with self.assertRaises(Refused):
            runtime(kube,self.release)

    def test_argo_manual(self):
        folder = ROOT/'infra/kubernetes/argocd-production/applications'
        apps = list(yaml.safe_load_all(subprocess.check_output(['kustomize','build',folder])))
        project, = [o for o in apps if o["kind"] == "AppProject"]
        self.assertEqual({r["kind"] for r in project["spec"]["namespaceResourceWhitelist"]
                          if r["group"] == "traefik.io"}, {"IngressRoute", "Middleware", "ServersTransport"})
        apps = [o for o in apps if o['kind']=='Application']
        self.assertEqual({o['metadata']['name'] for o in apps},
                         {'astracode-production','astracode-production-notification'})
        for app in apps:
            spec=app['spec']
            self.assertEqual(spec['project'], 'astracode-production')
            self.assertNotIn('automated', spec['syncPolicy'])
            self.assertIs(spec['syncPolicy']['retry']['refresh'], False)
            self.assertEqual(spec['source']['targetRevision'], 'main')
            self.assertEqual(spec['source']['path'], str(SNAPSHOT/'production'))
            self.assertEqual(spec['destination']['server'], 'https://kubernetes.default.svc')
        self.assertEqual({a['spec']['source']['directory']['include'] for a in apps}, set(FILES))

    def test_fail_closed(self):
        now = datetime.now(timezone.utc)
        selection, observed = 'a'*40, 'b'*40
        evidence = dict(selection=selection, observed=observed, release=self.release,
            snapshots={k:digest(v) for k,v in self.input.items()}, verified_at=now.isoformat(),
            applications={k:dict(health='Healthy',sync='Synced',revision=observed)
                          for k in ('astracode-staging','astracode-staging-notification')},
            running={k:v for k,v in self.release['images'].items() if k not in ('kafka-init','migrate')},
            hooks={k:self.release['images'][k] for k in ('kafka-init','migrate')},
            checks=dict.fromkeys(ACCEPTANCE,'PASS'), limitations=[], profile='production-compatible')
        def verify(data):
            validate_evidence(data, selection, self.input, observed, now)
        verify(evidence)
        for key,value in [('observed',selection), ('selection',observed), ('running',{}),
                          ('verified_at',(now-timedelta(days=2)).isoformat()),
                          ('verified_at',(now+timedelta(seconds=1)).isoformat()),
                          ('applications',{}), ('hooks',{}), ('limitations',['missing']),
                          ('release',{}), ('snapshots',{}), ('profile','synthetic'),
                          ('checks',dict(evidence['checks'],judge='BLOCKED'))]:
            with self.subTest(key=key), self.assertRaises(Refused):
                verify(dict(evidence, **{key:value}))


if __name__ == '__main__':
    unittest.main()
