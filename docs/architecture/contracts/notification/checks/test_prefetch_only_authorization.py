"""Offline execution of the three-profile preflight's actual admission gates."""
import copy
import hashlib
import json
import os
from pathlib import Path
import re
import tempfile
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[5]
WORKFLOW = ROOT / '.github/workflows/notification-prefetch-only.yml'


def embedded(marker):
    text = WORKFLOW.read_text()
    body = text.split("<<'" + marker + "'\n", 1)[1].split('\n          ' + marker + '\n', 1)[0]
    return '\n'.join(line[10:] for line in body.splitlines()) + '\n'


def definitions(marker, before):
    namespace = {}
    exec(compile(embedded(marker).split(before, 1)[0], str(WORKFLOW) + ':' + marker, 'exec'), namespace)
    return namespace


class PrefetchAuthorizationTests(unittest.TestCase):
    def setUp(self):
        self.url = 'https://github.com/nvawntien/astracode/pull/104#issuecomment-12345'
        self.workflow = WORKFLOW.read_bytes()
        self.expected = {
            'branch': 'campaign/notification-prefetch-three-profiles-once',
            'control_manifest_sha256': 'a' * 64,
        }
        for index, profile in enumerate(('coordination', 'directory', 'email'), 1):
            self.expected[profile + '_source'] = str(index) * 40
            self.expected[profile + '_input_manifest_sha256'] = str(index) * 64
        self.bound = dict(self.expected, workflow_sha256=hashlib.sha256(self.workflow).hexdigest())
        self.approval = {
            'html_url': self.url, 'user': {'login': 'nvawntien'}, 'author_association': 'OWNER',
            'body': 'NOTIFICATION_PREFLIGHT_ONLY_APPROVED\n\n' + '\n'.join(k + '=' + v for k, v in self.bound.items()),
        }
        self.verify = definitions('AUTHORIZATION', "folder=Path(os.environ['RUNNER_TEMP'])")['verify_approval']

    def check(self, approval=None, workflow=None, url=None):
        return self.verify(self.approval if approval is None else approval, self.url if url is None else url,
                           self.workflow if workflow is None else workflow, self.expected)

    def test_actual_owner_exact_three_profile_authority(self):
        self.assertEqual(self.check(), self.bound)

    def test_sql_grants_quotes_requests_and_peer_pass_are_not_authority(self):
        for marker in ('NOTIFICATION_EMAIL_SQL_APPROVED', 'NOTIFICATION_FROZEN_SQL_REPLACEMENT_APPROVED',
                       '> NOTIFICATION_PREFLIGHT_ONLY_APPROVED', 'REQUEST NOTIFICATION_PREFLIGHT_ONLY_APPROVED',
                       '[PASS] independent technical reviewer'):
            with self.subTest(marker=marker):
                approval = copy.deepcopy(self.approval)
                approval['body'] = approval['body'].replace('NOTIFICATION_PREFLIGHT_ONLY_APPROVED', marker)
                with self.assertRaises(ValueError):
                    self.check(approval)

    def test_actual_owner_and_exact_comment_provenance_required(self):
        mutations = ({'user': {'login': 'peer'}}, {'author_association': 'MEMBER'}, {'html_url': self.url + '9'}, {'user': {}})
        for mutation in mutations:
            with self.subTest(mutation=mutation):
                approval = dict(self.approval, **mutation)
                with self.assertRaises(ValueError):
                    self.check(approval)

    def test_every_source_input_workflow_control_and_branch_binding_is_exact(self):
        for key, value in self.bound.items():
            for replacement in ('', value + '0'):
                with self.subTest(key=key, replacement=replacement):
                    approval = copy.deepcopy(self.approval)
                    approval['body'] = approval['body'].replace(key + '=' + value, key + '=' + replacement)
                    with self.assertRaises(ValueError):
                        self.check(approval)
        with self.assertRaises(ValueError):
            self.check(workflow=self.workflow + b'\n# changed controller\n')

    def test_duplicate_and_conflicting_bindings_rejected(self):
        for key, value in self.bound.items():
            for extra in (key + '=' + value, key + '=another'):
                with self.subTest(key=key, extra=extra):
                    approval = copy.deepcopy(self.approval)
                    approval['body'] += '\n' + extra
                    with self.assertRaises(ValueError):
                        self.check(approval)

    def test_creation_trailer_is_distinct_single_exact_pr104_reference(self):
        with tempfile.TemporaryDirectory() as folder:
            environment = {'RUNNER_TEMP': folder, 'CREATION_MESSAGE': 'reviewed metadata only\n\nNotification-Prefetch-Authorization: ' + self.url}
            with patch.dict(os.environ, environment):
                exec(compile(embedded('TRAILER'), str(WORKFLOW) + ':TRAILER', 'exec'), {})
            self.assertEqual(Path(folder, 'prefetch-auth-ref').read_text(), self.url)
            for message in (
                'Notification-Frozen-SQL-Authorization: ' + self.url,
                'Notification-Email-SQL-Authorization: ' + self.url,
                'Notification-Prefetch-Authorization: ' + self.url.replace('/104#', '/108#'),
                environment['CREATION_MESSAGE'] + '\nNotification-Prefetch-Authorization: ' + self.url,
            ):
                with self.subTest(message=message), patch.dict(os.environ, RUNNER_TEMP=folder, CREATION_MESSAGE=message):
                    with self.assertRaises(SystemExit):
                        exec(compile(embedded('TRAILER'), str(WORKFLOW) + ':TRAILER', 'exec'), {})


class PrefetchInputAndScopeTests(unittest.TestCase):
    def test_actual_manifest_checks_digest_files_and_rejects_unbound_values(self):
        checked = definitions('PINS', "workspace=Path(os.environ['GITHUB_WORKSPACE'])")['checked_manifest']
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            target = root / 'input';target.write_bytes(b'accepted source')
            manifest = root / 'manifest.sha256'
            raw = (hashlib.sha256(target.read_bytes()).hexdigest() + '  input\n').encode()
            manifest.write_bytes(raw)
            digest = hashlib.sha256(raw).hexdigest()
            self.assertEqual(checked(root, manifest, digest), {'input'})
            for unbound in ('CONTROL_MANIFEST_SHA', '', '0' * 64):
                with self.subTest(unbound=unbound), self.assertRaises(SystemExit):
                    checked(root, manifest, unbound)
            target.write_bytes(b'changed frozen input')
            with self.assertRaises(SystemExit):
                checked(root, manifest, digest)

    def test_actual_manifest_rejects_empty_traversal_duplicate_and_symlink(self):
        checked = definitions('PINS', "workspace=Path(os.environ['GITHUB_WORKSPACE'])")['checked_manifest']
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder);target = root / 'input';target.write_bytes(b'source')
            digest = hashlib.sha256(target.read_bytes()).hexdigest()
            (root / 'link').symlink_to(target)
            manifest = root / 'manifest.sha256'
            for raw in ('', digest + '  ../input\n', digest + '  /absolute\n', digest + '  link\n',
                        (digest + '  input\n') * 2):
                with self.subTest(raw=raw):
                    manifest.write_text(raw)
                    with self.assertRaises(SystemExit):
                        checked(root, manifest, hashlib.sha256(raw.encode()).hexdigest())

    def test_only_first_creation_attempt_one_hosted_preparation_can_run(self):
        text = WORKFLOW.read_text()
        for condition in ("github.repository == 'nvawntien/astracode'", "github.event.created == true", 'github.event.deleted == false',
                          'github.run_attempt == 1', 'test "$RUNNER_ENVIRONMENT" = github-hosted',
                          "github.ref == 'refs/heads/campaign/notification-prefetch-three-profiles-once'"):
            self.assertIn(condition, text)
        self.assertEqual(text.count('runs-on:'), 1)
        self.assertIn('runs-on: ubuntu-latest', text)
        self.assertIn('timeout-minutes: 10', text)
        self.assertIn('timeout-minutes: 2\n        uses: actions/setup-go@', text)
        self.assertEqual(text.count('persist-credentials: false'), 4)
        self.assertIn('cache: false', text)
        # Only shared preparation is called: no SQL gate, supervisor, fixture,
        # compile, image build, or container creation command exists in this job.
        for forbidden in (r'NOTIFICATION_FIXTURE_ALLOW', r'AUTH_DIRECTORY_FIXTURE_ALLOW', r'postgres_fixture[.]py',
                          r'\bmake\b', r'\bgo\s+(?:test|build|run|install)\b', r'\bdocker\s+(?:run|create|build|compose)\b',
                          r'\b(?:psql|goose)\s+(?:up|down|status|version)\b', r'workflow_dispatch:'):
            self.assertNotRegex(text, forbidden)

    def test_three_profiles_use_external_controls_and_explicit_workspace_modes(self):
        text = WORKFLOW.read_text()
        self.assertEqual(text.count('timeout --signal=TERM --kill-after=5s 55s bash "$PREFETCH_CONTROL_DIR/prefetch.sh"'), 3)
        for profile, module, mode, work in (
            ('coordination', 'notification', 'workspace', '"$PWD/go.work"'),
            ('directory', 'auth', 'workspace', '"$PWD/go.work"'),
            ('email', 'notification', 'module', 'off'),
        ):
            title = profile.capitalize() if profile != 'email' else 'Email'
            block = text.split('      - name: Prepare ' + title + ' profile only\n', 1)[1].split('\n      - name:', 1)[0]
            self.assertIn('working-directory: sources/' + profile, block)
            self.assertIn('PREFETCH_TARGET_MODULE: ' + module, block)
            self.assertIn('PREFETCH_WORKSPACE_MODE: ' + mode, block)
            self.assertIn('export GOWORK=' + work, block)
            self.assertIn('PREFETCH_STATE_DIR="$RUNNER_TEMP/prefetch-state/' + profile + '"', block)
            self.assertIn('PREFETCH_EVIDENCE_DIR="$RUNNER_TEMP/prefetch-evidence/' + profile + '"', block)
        self.assertLess(text.index('Verify actual preflight-only owner authorization'), text.index('Prepare pinned Go toolchain once'))
        self.assertIn('if: always()', text)
        self.assertIn('path: ${{ runner.temp }}/prefetch-evidence/', text)
        self.assertNotIn('path: ${{ runner.temp }}/prefetch-state/', text)


if __name__ == '__main__':
    unittest.main()
