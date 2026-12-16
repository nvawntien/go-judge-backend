import io
import json
import unittest
from unittest.mock import patch

import verify


class Isolation(unittest.TestCase):
    def test_direct_denial_required_even_after_filtered_listing(self):
        denied = (403, {"error": {"code": "AuthorizationFailed"}})
        empty = (200, {"value": []})
        for response, direct, allowed in (
            (denied, denied, True), (empty, denied, True), (empty, empty, False),
            (denied, (404, {"error": {"code": "ResourceGroupNotFound"}}), False),
            ((200, {"value": [{"name": "visible"}]}), denied, False),
            ((200, {"value": [], "nextLink": "private"}), denied, False),
            ((403, {"error": {"code": "arbitrary-secret"}}), denied, False),
            (denied, (200, {"name": "visible"}), False),
            (denied, (401, {}), False)):
            calls = []

            def call(url, token):
                calls.append(url)
                status, body = direct if "/resourcegroups/" in url else response
                r = io.BytesIO(json.dumps(body).encode())
                r.status = status
                return r

            with self.subTest(response=response, direct=direct), patch.object(verify, "call", call), \
                    patch("builtins.print") as log:
                if allowed:
                    verify.isolation("private", ("shared", "target"))
                else:
                    with self.assertRaises(ValueError):
                        verify.isolation("private", ("shared", "target"))
                self.assertEqual(len(calls), 4)
                self.assertIn("shared/resourcegroups/astra-s4-shared?", calls[1])
                self.assertIn("target/resourcegroups/astra-s1?", calls[3])
                for hidden in ("private", "arbitrary-secret", "visible"):
                    self.assertNotIn(hidden, str(log.call_args_list))

    def test_nonempty_or_changed_lineage_stops_first_install(self):
        record = dict(version=4, lineage="00000000-0000-4000-8000-000000000001", serial=1,
                      outputs={}, resources=[])
        for delta in (dict(resources=[{}]), dict(outputs={"one": 1}), dict(serial=2),
                      dict(lineage="00000000-0000-4000-8000-000000000002"), {}):
            replies = [b"", json.dumps(record), json.dumps(record | delta)]
            with patch.dict(verify.os.environ, {"RUNNER_TEMP": "/tmp"}), patch("builtins.print"), \
                    patch.object(verify.subprocess, "run", side_effect=[
                        verify.subprocess.CompletedProcess([], 0, stdout=x) for x in replies]):
                if delta:
                    with self.assertRaises(ValueError):
                        verify.read_backend("t", "c", "s", True)
                else:
                    verify.read_backend("t", "c", "s", True)
