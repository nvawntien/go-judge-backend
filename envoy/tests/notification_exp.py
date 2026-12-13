#!/usr/bin/env python3
"""Offline lexical-Lua/config checks only; real verified-JWT forwarding stays in integration.py."""
import base64,json,subprocess
from pathlib import Path
ROOT=Path(__file__).resolve().parents[1]
def token(raw):return 'e30.'+base64.urlsafe_b64encode(raw.encode()).decode().rstrip('=')+'.synthetic'
cases=[('{"exp":230}','230'),('{"exp":9007199254740991}','9007199254740991'),('{"exp":230.00000000000000001}',None),('{"exp":2.3e2}',None),('{"exp":9007199254740992}',None),('{"exp":"230"}',None),('{"exp":230,"exp":231}',None),('{"exp":230,"\\u0065xp":230.00000000000000001}',None),('{"x":{"exp":231},"exp":230}','230'),('{"x":"exp:231","exp":230}','230'),('{"future_revision":999999999999999999999999,"exp":230}','230'),('{}',None),('{"exp":-1}',None),('{"exp":0}',None)]
rows=[]
for raw,expected in cases:rows.append('{token='+json.dumps(token(raw))+', expected='+(json.dumps(expected) if expected else 'nil')+'}')
source=(ROOT/'edge.lua').read_text()
script=source+'\nlocal cases={'+','.join(rows)+'}\nfor i,c in ipairs(cases) do assert(exact_exp(c.token)==c.expected, "expiry lexical case "..i) end\nprint("PASS 14 exact expiry lexical Lua cases")\n'
subprocess.run(['luajit','-'],input=script,text=True,check=True)
import yaml
for path in ['envoy.yaml','envoy.prod.yaml']:
 config=yaml.safe_load((ROOT/path).read_text());h=config['static_resources']['listeners'][0]['filter_chains'][0]['filters'][0]['typed_config'];filters=h['http_filters']
 mutation=filters[0]['typed_config']['mutations']['request_mutations'];assert {'remove':'x-token-exp'} in mutation
 provider=next(f for f in filters if f['name']=='envoy.filters.http.jwt_authn')['typed_config']['providers']['access_token'];assert {'claim_name':'exp','header_name':'x-token-exp'} in provider['claim_to_headers']
 assert filters.index(next(f for f in filters if f['name']=='envoy.filters.http.jwt_authn'))>0
routes=[x for x in json.loads((ROOT/'routes.json').read_text()) if not x.get('feature')];assert len(routes)==50 and all('notification' not in x['path'] for x in routes)
print('PASS dev/prod expiry sanitization/extraction and unchanged inactive Notification routes')
