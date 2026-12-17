#!/usr/bin/env python3
"""Permanent contract/API checks: no task-pending, ADR-Proposed or null-F-READY assumption."""
import copy,json,re
import yaml
from jsonschema import Draft202012Validator,FormatChecker
from openapi_spec_validator import validate
from repository import ROOT,CONTRACTS as contracts,load_repository,validate_sources_and_docs,artifact_path
from lifecycle import validate_contract_lifecycle
model,paths=load_repository()
# Existing OpenAPI framework: validate both documents and every request/response example.
api=yaml.safe_load(paths['notification-rest'].read_text())
validate(api)
ops=[o for m in api['paths'].values() for o in m.values()]
assert len(ops)==5 and len({o['operationId'] for o in ops})==5
examples=0
for filename,owner in [('notification.openapi.yaml','Notification'),('problem-moderation.openapi.yaml','Problem')]:
    key='notification-rest' if owner=='Notification' else 'problem-moderation'
    doc=yaml.safe_load(paths[key].read_text());validate(doc)
    assert doc.get('x-planning-only') == (model['rest']['contracts'][key]['state']!='published')
    selected=set(model['rest']['contracts'][key]['operation_ids'])
    found=set()
    for methods in doc['paths'].values():
        for op in methods.values():
            if not isinstance(op,dict) or op.get('operationId') not in selected:continue
            found.add(op['operationId'])
            assert op['x-owner']==owner and op['x-compatibility'].startswith('NON-BREAKING')
            assert {'positive','negative'} <= op['x-request-examples'].keys()
            if owner=='Notification':assert op['x-authorization-policy']=='docs/architecture/notification/authorization.md'
            for response in op['responses'].values():
                for content in response.get('content',{}).values():
                    if 'example' in content and '$ref' in content['schema']:
                        Draft202012Validator({**doc,'$ref':content['schema']['$ref']},format_checker=FormatChecker()).validate(content['example']);examples+=1
            if 'requestBody' in op:
                c=op['requestBody']['content']['application/json'];v=Draft202012Validator({**doc,'$ref':c['schema']['$ref']},format_checker=FormatChecker())
                v.validate(c['example']);assert list(v.iter_errors(op['x-request-examples']['negative']['body']));examples+=1
    assert found==selected
for name in ['InboxPage','UnreadCount','ReadState']:
    assert {'unread_count','version'}<=set(api['components']['schemas'][name]['required'])
item=api['paths']['/api/v1/notifications']['get']['responses']['200']['content']['application/json']['example']['data']['items'][0]
v=Draft202012Validator({**api,'$ref':'#/components/schemas/Notification'},format_checker=FormatChecker())
for key,value in [('reason_category','unsafe free text'),('reference',{'contest_id':'11111111-1111-4111-8111-111111111111','schedule_revision':'1','starts_at':'2026-12-06T02:00:00Z'})]:
    bad=copy.deepcopy(item);bad[key]=value;assert list(v.iter_errors(bad))
assert item['reference']['subject']=='9223372036854775807'
cases=json.loads((contracts/'api-cases.json').read_text());assert cases['planning_only'] and len(cases['cases'])==14
assert {c['operation'] for c in cases['cases']}<={o['operationId'] for o in ops}|{'all'}
claims_schema=json.loads((contracts/'ticket-claims.schema.json').read_text());Draft202012Validator.check_schema(claims_schema)
claims={'iss':'astracode/notification-service','aud':'notification-stream','purpose':'notification_stream','sub':'11111111-1111-4111-8111-111111111111','role':'moderator','session_iat':100,'session_exp':230,'iat':200,'exp':230}
cv=Draft202012Validator(claims_schema,format_checker=FormatChecker());cv.validate(claims)
for key,value in [('purpose','submission_stream'),('sub','not-a-uuid'),('role','contributor')]:
    bad={**claims,key:value};assert list(cv.iter_errors(bad))
fixtures=json.loads((contracts/'refinement-cases.json').read_text());assert fixtures['planning_only']
a=fixtures['policy_cases'][0];assert a['session_iat']<=a['cutoff']<a['ticket_iat'] and a['expected']=='revoked'
a=fixtures['policy_cases'][1];assert min(a['ticket_iat']+60,a['session_exp'])==a['expected_ticket_exp']
for c in fixtures['version_cases']:
    if 'arrival_versions' in c:
        seen=-1;accepted=[]
        for value in c['arrival_versions']:
            if int(value)>seen:accepted.append(value);seen=int(value)
        assert accepted==c['accepted_versions']
    else:assert c['first_read_at']==c['retry_read_at'] and c['retry_version']==c['after_insert_version']
for c in fixtures['offset_cases']:
    if 'observed' not in c:continue
    prefix=None
    for off in c['observed']:
        if off not in c['durable']:break
        prefix=off+1
    assert prefix==c['expected_commit_next']
assert len(fixtures['native_recovery_cases'])==4 and len(fixtures['digest_cases'])==3
native_paths={s['id']:[artifact_path(ROOT,contracts,p,paths) for p in s['artifacts']] for s in model['native']['sets']}
protos=[p for values in native_paths.values() for p in values if p.suffix=='.proto'];assert len(protos)==4
assert sum(len(re.findall(r'\brpc\s+\w+',p.read_text())) for p in protos)==6
proto=next(p for p in native_paths['contest-reminder'] if p.suffix=='.proto').read_text()
assert 'rpc ResolveReminderAttempt(ResolveReminderAttemptRequest) returns (ReminderAttemptState)' in proto
assert 'message ReminderOutcomeEvidence' in proto and 'int64 outcome_revision' in proto
assert 'ReminderAttemptState state = 1' in proto
sets=json.loads((contracts/'contract-sets.json').read_text())
for s in sets['sets']:
    assert all(artifact_path(ROOT,contracts,p,paths).is_file() for p in s['artifacts'])
assert 'directory' not in next(p for p in native_paths['auth-email'] if p.suffix=='.proto').read_text().lower()


validate_contract_lifecycle(model)
files,links=validate_sources_and_docs(model)
print(f'PASS permanent contracts: {examples} API examples; 14 API cases, shared schema/negative/identity/offset/version fixtures; 4 proto files/6 methods (protoc separately)')
print(f'PASS immutable event/ADR/canonical boundaries and {files} Markdown files/{links} links; contract lifecycle compatible')
print('LIMIT: source/API validation is not runtime, hosted-review, physical-fence or managed readiness evidence')
