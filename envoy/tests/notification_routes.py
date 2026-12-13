#!/usr/bin/env python3
"""Focused default-off/opt-in route contract checks; no staging acceptance claim."""
import importlib.util
from pathlib import Path
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
spec = importlib.util.spec_from_file_location("edge_generate", ROOT / "generate.py")
generator = importlib.util.module_from_spec(spec)
spec.loader.exec_module(generator)


def routes(config):
    return config['static_resources']['listeners'][0]['filter_chains'][0]['filters'][0]['typed_config']['route_config']['virtual_hosts'][0]['routes']


class NotificationRoutes(unittest.TestCase):
    def test_default_off_and_opt_in_preserve_core(self):
        expected = {
            'GET /api/v1/notifications', 'GET /api/v1/notifications/unread-count',
            'PATCH /api/v1/notifications/{notification_id}/read',
            'POST /api/v1/notifications/events/ticket', 'GET /events/notifications',
        }
        for production in (False, True):
            disabled, enabled = generator.build(production), generator.build(production, notifications=True)
            baseline = {r['name']: r for r in routes(disabled) if 'metadata' in r}
            active = {r['name']: r for r in routes(enabled) if 'metadata' in r}
            self.assertEqual(len(baseline), 50)
            self.assertEqual(set(active) - set(baseline), expected)
            for name, route in baseline.items():
                self.assertEqual(active[name], route, name)
            self.assertNotIn('notification-service', [c['name'] for c in disabled['static_resources']['clusters']])
            cluster = next(c for c in enabled['static_resources']['clusters'] if c['name'] == 'notification-service')
            tls = cluster['transport_socket']['typed_config']
            self.assertEqual(tls['sni'], 'notification-service')
            context = tls['common_tls_context']
            self.assertEqual(context['validation_context']['match_typed_subject_alt_names'],
                             [{'san_type': 'DNS', 'matcher': {'exact': 'notification-service'}}])
            self.assertEqual(context['validation_context']['trusted_ca']['filename'], '/etc/envoy/secrets/notification-upstream/ca.crt')
            self.assertEqual(context['tls_certificates'][0]['private_key']['filename'], '/etc/envoy/secrets/notification-gateway/tls.key')
            for name in expected:
                route = active[name]
                filters = route.get('typed_per_filter_config', {})
                if name == 'GET /events/notifications':
                    self.assertNotIn(generator.JWT, filters)
                    self.assertEqual(route['route'], {'cluster': 'notification-service', 'timeout': '0s', 'idle_timeout': '75s'})
                else:
                    self.assertEqual(filters[generator.JWT]['requirement_name'], 'access_token')
                    self.assertTrue(route['metadata']['filter_metadata']['envoy.filters.http.lua']['protected'])
                # Preserve invalid/duplicate/unknown query values so the owning
                # handlers, not edge filtering, enforce the strict r1 contract.
                self.assertEqual(route['metadata']['filter_metadata']['envoy.filters.http.lua']['query'], ['*'])
            self.assertTrue(all('grpc' not in r['name'].lower() for r in routes(enabled)))

    def test_explicit_render_does_not_activate_canonical_bootstrap(self):
        before = (ROOT / 'envoy.prod.yaml').read_bytes()
        denied = subprocess.run(['python3', str(ROOT / 'generate.py'), '--notifications'], capture_output=True)
        self.assertNotEqual(denied.returncode, 0)
        with tempfile.TemporaryDirectory(prefix='notification-edge-') as temporary:
            args = ['python3', str(ROOT / 'generate.py'), '--notifications', '--output-dir', temporary]
            subprocess.run(args, check=True, capture_output=True)
            subprocess.run(args + ['--check'], check=True, capture_output=True)
            self.assertIn('notification-service', (Path(temporary) / 'envoy.prod.yaml').read_text())
        self.assertEqual((ROOT / 'envoy.prod.yaml').read_bytes(), before)

    def test_membership_opt_in_leaves_notification_routes_and_tls_intact(self):
        expected = {
            'GET /api/v1/me/membership', 'POST /api/v1/me/membership/checkout',
            'GET /api/v1/admin/users/{user_id}/membership', 'POST /api/v1/admin/users/{user_id}/membership',
            'DELETE /api/v1/admin/users/{user_id}/membership',
        }
        for notifications in (False, True):
            baseline = generator.build(True, notifications=notifications)
            combined = generator.build(True, notifications=notifications, membership=True)
            self.assertEqual(combined['static_resources']['clusters'], baseline['static_resources']['clusters'])
            before = {route['name']: route for route in routes(baseline) if 'metadata' in route}
            after = {route['name']: route for route in routes(combined) if 'metadata' in route}
            self.assertEqual(set(after) - set(before), expected)
            self.assertEqual({name: after[name] for name in before}, before)
            for name in expected:
                route = after[name]
                self.assertEqual(route['route'], {'cluster': 'auth-service', 'timeout': '3s'})
                self.assertEqual(route['typed_per_filter_config'][generator.JWT]['requirement_name'], 'access_token')
        denied = subprocess.run(['python3', str(ROOT / 'generate.py'), '--membership'], capture_output=True)
        self.assertNotEqual(denied.returncode, 0)

    def test_quiz_moderation_adds_only_the_seven_protected_problem_operations(self):
        expected = {
            'PUT /api/v1/quizzes/{quiz_id}/draft': '/api/v1/quizzes/[^/]+/draft',
            'POST /api/v1/quizzes/{quiz_id}/reviews': '/api/v1/quizzes/[^/]+/reviews',
            'GET /api/v1/content-reviews': '/api/v1/content-reviews',
            'GET /api/v1/content-reviews/{review_id}': r'/api/v1/content\-reviews/[^/]+',
            'GET /api/v1/content-reviews/{review_id}/decisions/{decision_id}': r'/api/v1/content\-reviews/[^/]+/decisions/[^/]+',
            'POST /api/v1/content-reviews/{review_id}/claim': r'/api/v1/content\-reviews/[^/]+/claim',
            'POST /api/v1/content-reviews/{review_id}/decisions': r'/api/v1/content\-reviews/[^/]+/decisions',
        }
        for profile in ({}, {'notifications': True, 'membership': True}):
            baseline = generator.build(True, **profile)
            enabled = generator.build(True, quiz_moderation=True, **profile)
            self.assertEqual(enabled['static_resources']['clusters'], baseline['static_resources']['clusters'])
            before = {route['name']: route for route in routes(baseline) if 'metadata' in route}
            after = {route['name']: route for route in routes(enabled) if 'metadata' in route}
            self.assertEqual(set(after) - set(before), set(expected))
            self.assertEqual({name: after[name] for name in before}, before)
            for name, path_regex in expected.items():
                with self.subTest(profile=profile, route=name):
                    route = after[name]
                    method = name.split()[0]
                    queue = name == 'GET /api/v1/content-reviews'
                    if queue:
                        self.assertEqual(route['match']['path'], path_regex)
                    else:
                        self.assertEqual(route['match']['safe_regex']['regex'], path_regex)
                    metadata = route['metadata']['filter_metadata']['envoy.filters.http.lua']
                    # Let the owning handler reject unknown, repeated and malformed queries.
                    self.assertEqual(metadata['query'], ['*'] if method == 'GET' else [])
                    self.assertEqual(route['match']['headers'],
                                     [{'name': ':method', 'string_match': {'exact': method}}])
                    self.assertEqual(route['route'], {'cluster': 'problem-service', 'timeout': '3s'})
                    filters = route['typed_per_filter_config']
                    self.assertEqual(filters[generator.JWT]['requirement_name'], 'access_token')
                    self.assertEqual(filters['envoy.filters.http.rbac']['rbac'], generator.authorization(True))
                    self.assertTrue(route['metadata']['filter_metadata']['envoy.filters.http.lua']['protected'])
                    self.assertEqual(route['response_headers_to_add'], [{
                        'header': {'key': 'cache-control', 'value': 'no-store'},
                        'append_action': 'OVERWRITE_IF_EXISTS_OR_ADD',
                    }])

    def test_quiz_moderation_requires_separate_output(self):
        args = ['python3', str(ROOT / 'generate.py'), '--notifications', '--membership', '--quiz-moderation']
        denied = subprocess.run(args + ['--output-dir', str(ROOT / '.')], capture_output=True)
        self.assertNotEqual(denied.returncode, 0)
        self.assertIn(b'require a separate --output-dir', denied.stderr)
        with tempfile.TemporaryDirectory(prefix='quiz-moderation-edge-') as temporary:
            args += ['--output-dir', temporary]
            subprocess.run(args, check=True, capture_output=True)
            subprocess.run(args + ['--check'], check=True, capture_output=True)
            generated = (Path(temporary) / 'envoy.prod.yaml').read_text()
            self.assertIn('POST /api/v1/content-reviews/{review_id}/decisions', generated)


if __name__ == '__main__':
    unittest.main(verbosity=2)
