"""Offline observations of the actual Email campaign cleanup predicate."""
import ast
import json
import os
from pathlib import Path
import re
import tempfile
import textwrap
import unittest
from unittest.mock import patch
from repository import ROOT

WORKFLOW = ROOT / '.github/workflows/notification-email-sql-campaign.yml'
BLOCKS = [textwrap.dedent(block) for block in re.findall(
    r"          (?:timeout 4s )?python3 - <<'PYCODE'[^\n]*\n(.*?)\n          PYCODE", WORKFLOW.read_text(), re.S)]
# cleanup_check has arguments before its heredoc, so select that block separately.
CLEANUP = textwrap.dedent(re.search(
    r"python3 - \"\$stage\" \"\$campaign_token\" <<'PYCODE'\n(.*?)\n          PYCODE", WORKFLOW.read_text(), re.S).group(1))
FUNCTION = next(node for node in ast.parse(CLEANUP).body
                if isinstance(node, ast.FunctionDef) and node.name == 'invocation_processes')
NAMESPACE = {}
exec(compile(ast.Module(body=[FUNCTION], type_ignores=[]), str(WORKFLOW), 'exec'), NAMESPACE)

class EmailProcessCleanup(unittest.TestCase):
    def observe(self, rows, environments=None, final_rows=None, identities=None):
        environments = environments or {}
        def read(pid):
            value = environments.get(pid, b'')
            if isinstance(value, Exception):
                raise value
            return value
        return NAMESPACE['invocation_processes'](rows, read, 'unique-run', 100, 1001, 999, lambda: rows if final_rows is None else final_rows, identities or (lambda pid: (pid, 100)))

    def test_compiler_linker_and_assembler_survive_without_fixture_arguments(self):
        rows = [f'{pid} 1 100 100 1001 S {name} -o /tmp/go-build/object'
                for pid, name in [(101, 'compile'), (102, 'link'), (103, 'asm')]]
        self.assertEqual(self.observe(rows), ({101, 102, 103}, False))

    def test_detached_reparented_child_retains_invocation_marker(self):
        self.assertEqual(self.observe(['200 1 200 200 1001 S detached'],
            {200: b'PATH=/bin\0NOTIFICATION_EMAIL_CAMPAIGN_TOKEN=unique-run\0'}), ({200}, False))

    def test_detached_child_with_cleared_environment_has_live_ancestry(self):
        self.assertEqual(self.observe(['101 1 100 100 1001 S supervisor',
            '201 101 201 201 1001 S detached', '202 201 202 202 1001 S grandchild']),
            ({101, 201, 202}, False))

    def test_unreadable_environment_is_uncertain_not_clean(self):
        self.assertEqual(self.observe(['201 1 201 201 1001 S unknown'],
            {201: PermissionError('denied')}), (set(), True))

    def test_unrelated_process_zombie_and_checker(self):
        rows = ['201 1 201 201 1001 S unrelated', '202 1 100 100 1001 Z compile',
                '999 1 999 999 1001 S checker']
        self.assertEqual(self.observe(rows), (set(), False))

    def test_detached_parent_forks_replacement_then_disappears(self):
        rows = ['201 1 201 201 1001 S detached-parent']
        # Exact C03 race: successor absent from original snapshot; its marked
        # parent disappears before the environment read. No spawned process.
        final = ['202 1 202 202 1001 S detached-successor']
        self.assertEqual(self.observe(rows, {201: FileNotFoundError()}, final), (set(), True))

    def test_uninspected_new_final_identity_is_uncertain_without_reprobing(self):
        self.assertEqual(self.observe([], final_rows=['202 1 202 202 1001 S new']),
                         (set(), True))

    def test_disappeared_initial_identity_cannot_be_reclassified_as_clean(self):
        self.assertEqual(self.observe(['201 1 201 201 1001 S vanished'],
            {201: FileNotFoundError()}, []), (set(), True))

    def test_same_pid_replacement_after_environment_inspection_is_uncertain(self):
        identities = iter([(201, 100), (201, 100), (201, 200)])
        self.assertEqual(self.observe(['201 1 500 500 1001 S original'],
            final_rows=['201 1 600 600 1001 S marked-replacement'],
            identities=lambda pid: next(identities)), (set(), True))

    def test_identity_changes_during_environment_inspection_are_uncertain(self):
        identities = iter([(201, 100), (201, 200), (201, 200)])
        self.assertEqual(self.observe(['201 1 500 500 1001 S process'],
            identities=lambda pid: next(identities)), (set(), True))

    def test_missing_kernel_identity_is_uncertain(self):
        def missing(pid):
            raise FileNotFoundError()
        self.assertEqual(self.observe(['201 1 500 500 1001 S vanished'],
            identities=missing), (set(), True))

    def test_incomplete_process_snapshot_fails_closed(self):
        with self.assertRaises(ValueError):
            self.observe(['101 1'])

    def validate_receipt(self, state, independent):
        block = next(block for block in BLOCKS if "required={'TestEmailCandidateSQLPostLockDeadline'" in block)
        if independent is not None:
            (state.parent / 'email-postflight-cleanup.json').write_text(json.dumps(independent))
        with patch.dict(os.environ, {'RUNNER_TEMP': str(state.parent)}):
            exec(compile(block, str(WORKFLOW), 'exec'), {})

    def clean_postflight(self):
        return {'stage': 'postflight', 'containers': 0, 'fixture_processes': 0,
                'process_observation_uncertain': False}

    def supervisor_success(self):
        # Use the actual frozen supervisor/EmailFake producer, never a fabricated
        # success receipt. Only command responses and independent observations are fake.
        from test_email_fixture_safety import EmailFixtureSafety, EmailFake
        case = EmailFixtureSafety()
        self.addCleanup(case.doCleanups)
        supervisor, fake = case.fixture()
        original = EmailFake.__call__
        groups = {'TestEmailCandidateSQLPostLockDeadline': ['claim', 'launch'],
            'TestEmailCandidateSQLDurableInvariants': ['runtime_privileges',
                'concurrent_claim_and_stale_owner', 'relay_accepted', 'indeterminate',
                'transient_not_accepted']}
        def commands(instance, args, **kwargs):
            output = original(instance, args, **kwargs)
            if '-test.run' in args:
                name = args[args.index('-test.run') + 1].strip('^$')
                output += ''.join('--- PASS: ' + name + '/' + sub + ' (0.01s)\n'
                                  for sub in groups.get(name, []))
            return output
        with patch.object(EmailFake, '__call__', commands):
            self.assertEqual(supervisor.run(), 0)
        self.assertNotIn('process_cleanup_verified', supervisor.receipt)
        self.assertFalse(fake.exists)
        # Consumer expects its fixed workflow path; fixture's private temp dir
        # keeps all test observations isolated without real processes/resources.
        target = supervisor.state.parent / 'email-fixture'
        supervisor.state.rename(target)
        return target

    def test_actual_frozen_supervisor_success_requires_independent_postflight(self):
        self.validate_receipt(self.supervisor_success(), self.clean_postflight())

    def test_missing_independent_postflight_is_rejected(self):
        with self.assertRaises(FileNotFoundError):
            self.validate_receipt(self.supervisor_success(), None)

    def test_uncertain_or_unsupported_independent_postflight_is_rejected(self):
        for change in [{'process_observation_uncertain': True},
                       {'process_observation_uncertain': None}, {'containers': 1},
                       {'fixture_processes': 1}, {'stage': 'preflight'}, {}]:
            with self.subTest(change=change):
                proof = self.clean_postflight() if change else {}
                proof.update(change)
                with self.assertRaisesRegex(SystemExit, 'Independent cleanup evidence'):
                    self.validate_receipt(self.supervisor_success(), proof)

    def test_failed_uncertain_or_unsupported_supervisor_receipt_is_rejected(self):
        for change in [{'result': 'failed'}, {'cleanup_verified': False},
                       {'process_cleanup_verified': None},
                       {'process_cleanup_verified': False},
                       {'process_cleanup_verified': 'true'}]:
            with self.subTest(change=change):
                state = self.supervisor_success()
                receipt = json.loads((state / 'receipt.json').read_text())
                receipt.update(change)
                (state / 'receipt.json').write_text(json.dumps(receipt))
                with self.assertRaisesRegex(SystemExit, 'Incomplete fixture or cleanup evidence'):
                    self.validate_receipt(state, self.clean_postflight())
