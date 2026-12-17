"""Exercise the actual rootless init command against a real filesystem."""
import os
from pathlib import Path
import subprocess
import tempfile
import unittest
import yaml


class StorageIdentity(unittest.TestCase):
    def test_retained_identity_and_wrong_filesystem_fail_closed(self):
        source = Path(__file__).resolve().parents[1] / 'components/on-demand/observability.yaml'
        deployment = next(d for d in yaml.safe_load_all(source.read_text()) if d['kind'] == 'Deployment')
        init = deployment['spec']['template']['spec']['initContainers'][0]
        with tempfile.TemporaryDirectory() as directory:
            actual = os.statvfs(directory)
            command = [part.replace('/verified-data', directory).replace('/platform/telemetry_storage.py', str(Path(__file__).resolve().parents[2] / 'azure/lifecycle/telemetry_storage.py')) for part in init['command']]
            valid = dict(os.environ, EXPECTED_FSID=str(actual.f_fsid), EXPECTED_BYTES=str(actual.f_blocks * actual.f_frsize))
            for changes, success in [({}, True), ({'EXPECTED_FSID': str(actual.f_fsid ^ 1)}, False),
                                     ({'EXPECTED_FSID': str(actual.f_fsid ^ (1 << 40))}, False),
                                     ({'EXPECTED_BYTES': str(actual.f_blocks * actual.f_frsize + 4096)}, False),
                                     ({'EXPECTED_FSID': ''}, False)]:
                with self.subTest(changes=changes):
                    result = subprocess.run(command, env=valid | changes, capture_output=True)
                    self.assertEqual(result.returncode == 0, success)


if __name__ == '__main__':
    unittest.main()
