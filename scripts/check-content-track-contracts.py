#!/usr/bin/env python3
"""Validate the implemented OpenAPI and synthetic schema fixtures (no network)."""
from pathlib import Path

import yaml
from jsonschema import Draft202012Validator
from openapi_spec_validator import validate

root = Path(__file__).resolve().parents[1]
paths = [root / 'docs/architecture/contracts/openapi/problem.yaml',
         root / 'openspec/changes/archive/2026-12-15-add-content-tracks/contracts/problem.openapi.yaml']
assertions = 0
for path in paths:
    document = yaml.safe_load(path.read_text())
    validate(document)

    def resolve(value):
        if isinstance(value, dict):
            if '$ref' in value:
                target = document
                assert value['$ref'].startswith('#/')
                for key in value['$ref'][2:].split('/'):
                    target = target[key]
                return resolve(target)
            return {key: resolve(item) for key, item in value.items()}
        if isinstance(value, list):
            return [resolve(item) for item in value]
        return value

    expanded = resolve(document)
    schemas = expanded['components']['schemas']
    for name, value, expected in [
        ('Track', 'dsa', True), ('Track', 'beyond-leetcode', True),
        ('Track', None, False), ('Track', '', False), ('Track', 'system-design', False),
        ('Track', 'DSA', False), ('Track', ' dsa ', False), ('Track', [], False),
        ('UpdateProblem', {}, True), ('UpdateProblem', {'track': 'dsa'}, True),
        ('UpdateProblem', {'track': None}, False),
        ('Error404', {'status': 'error', 'code': 40400, 'msg': 'Unavailable'}, True),
        ('Error404', {'status': 'error', 'code': 40400, 'msg': 'Unavailable', 'data': {}}, False),
    ]:
        assert Draft202012Validator(schemas[name]).is_valid(value) == expected, (path, name)
        assertions += 1
    operations = [operation for methods in document['paths'].values() for operation in methods.values()]
    expected_operations = 27 if path == paths[0] else 15
    assert len(operations) == len({operation['operationId'] for operation in operations}) == expected_operations
    for operation in operations:
        assert not operation['security'] or operation['security'] == [
            {'gatewayCookie': []}, {'gatewayBearer': []}]
    if path == paths[0]:
        queue = expanded['paths']['/api/v1/moderation/interview-reviews']['get']
        page = queue['responses']['200']['content']['application/json']['schema']['properties']['data']
        rows = page['properties']['items']
        assert rows['maxItems'] == 10 and rows['items']['additionalProperties'] is False
        assert not {'source', 'testcases', 'author_id'} & rows['items']['properties'].keys()
        for route in ['/api/v1/moderation/interview-reviews', '/api/v1/me/problems', '/api/v1/me/problems/{slug}', '/api/v1/me/quizzes/{quiz_id}']:
            operation = expanded['paths'][route]['get']
            assert operation['security']
            assert operation['responses']['200']['headers']['Cache-Control']['schema']['const'] == 'no-store'
        teaser = dict(id=1, slug='fixture', title='Fixture', difficulty='hard', track='beyond-leetcode',
                      description='', input_format='', output_format='', created_at='', time_limit=0, memory_limit=0)
        catalog = expanded['paths']['/api/v1/problems']['get']['responses']['200']['content']['application/json']['schema']
        item = Draft202012Validator(catalog['properties']['data']['properties']['items']['items'])
        assert item.is_valid(teaser)
        for field in ['description', 'input_format', 'output_format', 'author_id', 'hints', 'tags', 'examples']:
            assert not item.is_valid({**teaser, field: 'private'})
        personal = expanded['paths']['/api/v1/me/problems']['get']['responses']['200']['content']['application/json']['schema']
        allowed = Draft202012Validator(personal['properties']['data']['properties']['items']['items'])
        tagged = {**teaser, 'tags': [{'id': 1, 'name': 'Example', 'slug': 'company-example'}]}
        assert not item.is_valid(tagged)
        assert allowed.is_valid(tagged) and allowed.is_valid(teaser)
        for field in ['description', 'input_format', 'output_format', 'author_id', 'hints', 'examples']:
            assert not allowed.is_valid({**tagged, field: 'private'})
        assertions += 21
        moderation = [('/api/v1/content-reviews', 'get', 'listModeratorQuizReviews'),
                      ('/api/v1/content-reviews/{review_id}', 'get', 'getModeratorSubmittedQuizReview'),
                      ('/api/v1/content-reviews/{review_id}/claim', 'post', 'claimContentReview'),
                      ('/api/v1/content-reviews/{review_id}/decisions', 'post', 'decideContentReview')]
        for route, method, identity in moderation:
            operation = expanded['paths'][route][method]
            assert operation['operationId'] == identity
            assert operation['x-default-registration'] is False
            for response in operation['responses'].values():
                assert response['headers']['Cache-Control']['schema']['const'] == 'no-store'
            assertions += 1
        authoring = [('/api/v1/quizzes/{quiz_id}/draft', 'put', 'CommunityQuizDraft'),
                     ('/api/v1/quizzes/{quiz_id}/reviews', 'post', 'CommunityQuizReview')]
        for route, method, name in authoring:
            operation = expanded['paths'][route][method]
            assert operation['x-default-registration'] is False
            body = operation['requestBody']['content']['application/json']['example']
            fixture = operation['responses']['200']['content']['application/json']
            assert Draft202012Validator(fixture['schema']).is_valid(fixture['example'])
            assertions += 1
            cases = [(body, True), ({**body, 'actor_id': 'untrusted'}, False)]
            for key in body:
                cases += [({**body, key: None}, False),
                          ({k: v for k, v in body.items() if k != key}, False)]
            for response in operation['responses'].values():
                assert response['headers']['Cache-Control']['schema']['const'] == 'no-store'
            if name == 'CommunityQuizDraft':
                assert schemas[name]['x-runtime-validation']
                cases += [({**body, 'track': value}, value in ('dsa','beyond-leetcode'))
                          for value in ['dsa','beyond-leetcode','',None,'unknown']]
                # JSON Schema character lengths cannot enforce normalized UTF8 byte budgets;
                # the formal contract explicitly leaves these to the owning validator.
                cases += [({**body, 'revision_number': value}, False)
                          for value in [1, '0', '01', '-1', '1e2']]
                cases += [({**body, 'options': value}, False)
                          for value in [[], ['A', 'B', 'C'], ['A', 'A', 'C', 'D']]]
                cases += [({**body, 'correct_option': value}, False) for value in [0, 5, '1']]
                cases += [({**body, 'expected_revision_id': ''}, True)]
            else:
                cases += [({**body, 'review_id': value}, False)
                          for value in ['00000000-0000-0000-0000-000000000000',
                                        'not-an-id', 'AAAAAAAA-0000-0000-0000-000000000001']]
            for value, expected in cases:
                assert Draft202012Validator(schemas[name]).is_valid(value) == expected, (path, name, value)
                assertions += 1
            # Response references cannot leak a private question, key or explanation.
            leaked = {**fixture['example'], 'data': {**fixture['example']['data'], 'explanation': 'private'}}
            assert not Draft202012Validator(fixture['schema']).is_valid(leaked)
            assertions += 1
    print(f'PASS {path.relative_to(root)}: formal OpenAPI, local refs, {expected_operations} operations/auth alternatives')
print(f'PASS {assertions} synthetic schema assertions (not runtime feature tests)')
