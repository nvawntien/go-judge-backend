"""Disposable observer logic only; never evidence of installed guest state."""
import hashlib
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from k3s_dependency_probe import DependencyProbe, FIREWALL_HASHES, HELPERS, K3S_HASHES, classify, properties


class DependencyTests(unittest.TestCase):
    def setUp(self):
        self.units = {'astra-k3s.service': {'LoadState': 'loaded', 'ActiveState': 'active', 'SubState': 'running', 'Result': 'success', 'DropInPaths': ''}, 'astra-host-firewall.service': {'ActiveState': 'active', 'Result': 'success'}}
        self.assets = dict(HELPERS, **{'astra-k3s.service': K3S_HASHES['app'][1], 'astra-host-firewall.service': FIREWALL_HASHES[1]})
        self.gates = {'firewall': True, 'disk': True, 'credential': True, 'epoch': True}

    def state(self, **changes):
        args = dict(units=self.units, assets=self.assets, role='app', verify_code=0, cycle=False, gates=self.gates);args.update(changes)
        return classify(**args)

    def test_current_active_gates(self):
        self.assertEqual(self.state(), 'K3S_HEALTHY')
        self.units['cloud-final.service'] = {'ActiveState': 'failed', 'Result': 'exit-code'}
        self.assertEqual(self.state(), 'K3S_HEALTHY')
        self.assertEqual(properties('ActiveState=inactive\nSubState=dead\nResult=success\n')['ActiveState'], 'inactive')

    def test_real_old_edges_form_cycle_and_exact_reviewed_hashes(self):
        import graphlib
        root = Path(__file__).resolve().parents[4]
        firewall = (root / 'infra/azure/cloud-init/astra-host-firewall.service').read_text()
        self.assertEqual(hashlib.sha256(firewall.encode()).hexdigest(), FIREWALL_HASHES[1])
        self.assertEqual(hashlib.sha256(firewall.replace('After=network', 'After=cloud-final.service network').encode()).hexdigest(), FIREWALL_HASHES[0])
        for node in K3S_HASHES:
            take = True; lines = []
            for line in (root / 'infra/azure/cloud-init/astra-k3s.service.tftpl').read_text().splitlines(True):
                if line.startswith('%{ if node == "app"'):take = node == 'app';continue
                if line.startswith('%{ endif'):take = True;continue
                if take:lines.append(line)
            current = ''.join(lines).replace('${node}', node).replace('${mode}', 'server' if node == 'app' else 'agent')
            old = current.replace('After=network-online.target astra-host-firewall.service', 'After=cloud-final.service network-online.target astra-host-firewall.service')
            self.assertEqual(hashlib.sha256(current.encode()).hexdigest(), K3S_HASHES[node][1])
            self.assertEqual(hashlib.sha256(old.encode()).hexdigest(), K3S_HASHES[node][0])
        with self.assertRaises(graphlib.CycleError):
            list(graphlib.TopologicalSorter({'multi-user.target': {'astra-k3s.service'}, 'astra-k3s.service': {'astra-host-firewall.service'}, 'astra-host-firewall.service': {'cloud-final.service'}, 'cloud-final.service': {'multi-user.target'}}).static_order())
        self.assertEqual(self.state(cycle=True), 'K3S_ORDERING_CYCLE')

    def test_inactive_is_terminal_not_a_passive_wait(self):
        self.units['astra-k3s.service']['ActiveState'] = 'inactive'
        self.assertEqual(self.state(), 'K3S_INACTIVE')
        self.units['astra-k3s.service']['ActiveState'] = 'activating'
        self.assertEqual(self.state(), 'K3S_NATURALLY_ACTIVATING')
        self.assertEqual(self.state(cycle=True), 'K3S_ORDERING_CYCLE')

    def test_known_legacy_bytes_stop_even_if_verify_misses_target_cycle(self):
        for name, digest in [('astra-k3s.service', K3S_HASHES['app'][0]), ('astra-host-firewall.service', FIREWALL_HASHES[0])]:
            assets = dict(self.assets); assets[name] = digest
            self.assertEqual(self.state(assets=assets), 'K3S_LEGACY_ORDERING_REQUIRES_REVIEW')

    def test_failed_dependency_and_missing_unit(self):
        self.units['astra-host-firewall.service']['Result'] = 'exit-code'
        self.assertEqual(self.state(), 'K3S_FAILED_UNIT_OR_DEPENDENCY')
        self.units['astra-k3s.service']['LoadState'] = 'not-found'
        self.assertEqual(self.state(), 'K3S_UNIT_NOT_LOADED')

    def test_unknown_asset_dropin_or_unverified_gate_stops(self):
        for name in ['astra-k3s.service', '/usr/local/libexec/astra/reset-epochs']:
            assets = dict(self.assets);assets[name] = 'unexpected'
            self.assertIn(self.state(assets=assets), ('K3S_UNREVIEWED_UNIT_BYTES', 'K3S_UNREVIEWED_HELPER_BYTES'))
        self.units['astra-k3s.service']['DropInPaths'] = '/synthetic/override.conf'
        self.assertEqual(self.state(), 'K3S_DROPIN_REQUIRES_REVIEW')
        self.units['astra-k3s.service']['DropInPaths'] = ''
        self.assertEqual(self.state(gates=dict(self.gates, disk=False)), 'K3S_GATE_UNVERIFIED')
        self.assertEqual(self.state(verify_code=1), 'K3S_UNIT_VERIFY_FAILED')

    def test_diagnostic_stdout_and_stderr_remain_private(self):
        with tempfile.TemporaryDirectory() as temp:
            p = object.__new__(DependencyProbe);p.root = Path(temp);p.details = []
            with patch.object(p, 'run', return_value=(1, 'synthetic private journal', 'private error')):
                p.capture('journal', ['journalctl', '--boot=0'])
            result = p.finish('readiness', 'K3S_ORDERING_CYCLE')
            self.assertNotIn('synthetic', str(result))
            self.assertNotIn('journal', str(result))
            self.assertIn('synthetic private journal', (p.root / 'readiness.json').read_text())
            self.assertEqual((p.root / 'readiness.json').stat().st_mode & 0o077, 0)

    def test_oversize_is_not_silently_truncated(self):
        p = object.__new__(DependencyProbe);p.details = []
        with patch.object(p, 'run', return_value=(0, 'x' * 12289, '')):
            with self.assertRaises(ValueError):p.capture('journal', ['journalctl', '--boot=0'])

    def test_wrong_node_nonroot_and_nonce_rejected(self):
        with self.assertRaises(ValueError):DependencyProbe('0' * 32, 110, 'other')
        with self.assertRaises(ValueError):DependencyProbe('../bad', 110, 'app')
        with patch('k3s_dependency_probe.os.geteuid', return_value=1000):
            with self.assertRaises(ValueError):DependencyProbe('0' * 32, 110, 'app')
        with self.assertRaises(ValueError):DependencyProbe('0' * 32, 121, 'judge')


if __name__ == '__main__':unittest.main()
