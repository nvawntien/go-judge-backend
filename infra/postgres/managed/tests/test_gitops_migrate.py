"""Finite Job safety: quiescence, node uncertainty and private writer cleanup."""

import os
import io
import json
from pathlib import Path
import runpy
import signal
import subprocess
import sys
import tempfile
from urllib.error import HTTPError, URLError
import unittest
from unittest.mock import Mock, patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
module = runpy.run_path(Path(__file__).resolve().parents[1] / "gitops-migrate.py")
quiesce, run_goose, GateError = (module[n] for n in ("quiesce", "run_goose", "GateError"))


def nodes(ready=True):
    return {"items": [{"metadata": {"labels": {"astracode.io/node-role": role}},
        "status": {"conditions": [{"type": "Ready", "status": "True" if ready else "False"}]}}
        for role in ("app", "judge")]}


class NativeMigration(unittest.TestCase):
    def test_first_v3_rollout_requires_verified_zero_schema_and_no_pods(self):
        for fault in (None, "established", "pods", "permission", "transport", "node-loss", "missing-core", "uncertain-404"):
            with self.subTest(fault=fault), tempfile.TemporaryDirectory() as temporary:
                package = Path(temporary)
                (package / "notification.0.catalog").write_text("a" * 64)
                connection = Mock()
                connection.inspect.return_value = 3 if fault == "established" else 0
                calls = []
                node_reads = [0]
                def request(path, body=None):
                    calls.append((path, body))
                    if path == "/api/v1/nodes":
                        node_reads[0] += 1
                        return nodes(not (fault == "node-loss" and node_reads[0] > 1))
                    if fault == "missing-core" and "/auth-service/scale" in path:
                        raise HTTPError(path, 404, "Not Found", {}, io.BytesIO(b'{}'))
                    if "/notification-service/scale" in path:
                        self.assertIsNone(body, "Missing first-install Deployment must not be scaled")
                        if fault == "transport":
                            raise URLError("fixture uncertainty")
                        status = {"reason": "NotFound", "details": {"name": "notification-service", "group": "apps", "kind": "deployments"}}
                        raw = b'{}' if fault == "uncertain-404" else json.dumps(status).encode()
                        raise HTTPError(path, 403 if fault == "permission" else 404, "fixture", {}, io.BytesIO(raw))
                    return {} if body else {"items": [{}] if fault == "pods" else []}
                verify = module["verify_first_notification_install"]
                with patch.dict(verify.__globals__, Session=Mock(return_value=connection)):
                    run = lambda: quiesce(request, notification=True, timeout=0,
                        first_notification_install=lambda: verify(package, "12345"))
                    if fault is None:
                        run()
                        connection.preflight.assert_called_once_with("12345")
                        connection.verify_files.assert_called_once_with({}, 0)
                        connection.close.assert_called_once()
                        self.assertEqual(node_reads[0], 2)
                    else:
                        with self.assertRaises((GateError, HTTPError, URLError)) as raised:
                            run()
                        if isinstance(raised.exception, HTTPError):
                            raised.exception.close()

    def test_v3_quiesces_notification_before_four_owner_migration(self):
        def request(path, body=None):
            return nodes() if path == "/api/v1/nodes" else ({} if body else {"items": []})
        observed = Mock(side_effect=request)
        quiesce(observed, notification=True)
        scales = [(call.args[0], call.args[1]) for call in observed.call_args_list if len(call.args) == 2]
        self.assertEqual(len(scales), 7)
        self.assertIn(("/apis/apps/v1/namespaces/astracode-app/deployments/notification-service/scale",
                       {"spec": {"replicas": 0}}), scales)

    def test_unready_nodes_prevent_any_scale_or_migration(self):
        request = Mock(return_value=nodes(False))
        with self.assertRaises(GateError):
            quiesce(request)
        self.assertEqual(request.call_count, 1)

    def test_all_old_pods_are_gone_before_returning(self):
        calls = []
        remaining = [True]
        def request(path, body=None):
            calls.append((path, body))
            if path == "/api/v1/nodes":
                return nodes()
            if body is not None:
                return {}
            return {"items": [{"metadata": {"name": "old-submission"}}] if remaining[0] else []}
        def stopped(_):
            remaining[0] = False
        quiesce(request, pause=stopped)
        writes = [(p, b) for p, b in calls if b is not None]
        self.assertEqual(len(writes), 6)
        self.assertTrue(all(p.endswith("/scale") and b == {"spec": {"replicas": 0}} for p, b in writes))
        self.assertEqual(calls[-1], ("/api/v1/nodes", None))
        self.assertFalse(remaining[0])

    def test_remaining_pod_blocks_migration_on_timeout(self):
        def request(path, body=None):
            if path == "/api/v1/nodes":
                return nodes()
            return {} if body is not None else {"items": [{}]}
        with self.assertRaisesRegex(GateError, "have not terminated"):
            quiesce(request, timeout=0)

    def test_node_loss_after_quiescence_still_blocks_migration(self):
        reads = [0]
        def request(path, body=None):
            if path == "/api/v1/nodes":
                reads[0] += 1
                return nodes(reads[0] == 1)
            return {} if body is not None else {"items": []}
        with self.assertRaises(GateError):
            quiesce(request)

    def test_one_use_credentials_are_private_and_removed(self):
        process = Mock()
        process.wait.return_value = 0
        process.poll.return_value = 0
        paths = []
        def create(*args, **kwargs):
            root = Path(kwargs["env"]["ASTRA_MIGRATION_CREDENTIAL_DIR"])
            paths.append(root)
            self.assertEqual(root.stat().st_mode & 0o777, 0o700)
            self.assertEqual((root / "operation").read_text(), "fixture-attempt")
            self.assertEqual((root / "auth").stat().st_mode & 0o777, 0o600)
            return process
        renew = Mock()
        with patch.object(subprocess, "Popen", side_effect=create):
            run_goose("fixture-attempt", {"auth": "synthetic-writer"}, renew)
        self.assertFalse(paths[0].exists())
        renew.assert_called_once()

    def test_lost_fence_stops_child_before_credentials_disappear(self):
        process = Mock(pid=12345)
        process.wait.side_effect = [subprocess.TimeoutExpired("fixture", 2), 0]
        process.poll.return_value = None
        renew = Mock(side_effect=[None, GateError("fence lost")])
        with patch.object(subprocess, "Popen", return_value=process), patch.object(os, "killpg") as kill:
            with self.assertRaisesRegex(GateError, "fence lost"):
                run_goose("fixture-attempt", {"auth": "synthetic-writer"}, renew)
            kill.assert_called_once_with(12345, signal.SIGTERM)


if __name__ == "__main__":
    unittest.main()
