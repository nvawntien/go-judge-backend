#!/usr/bin/env python3
"""Scoped approved generation; default checks never generate unapproved external contracts."""
import argparse,hashlib,json,subprocess,sys,tempfile,filecmp,shutil
from pathlib import Path
ROOT=Path(__file__).resolve().parents[2]
sys.path.insert(0,str(ROOT/'docs/architecture/contracts/notification/checks'))
from repository import load_repository
from lifecycle import need,validate_contract_lifecycle
p=argparse.ArgumentParser();p.add_argument('--check',action='store_true');p.add_argument('--set');a=p.parse_args()
model,paths=load_repository();validate_contract_lifecycle(model)
manifest=json.loads((ROOT/'services/notification/contracts.json').read_text())
r=model['rest']['contracts']['notification-rest']
need(manifest['rest_revision']==r['revision'] and manifest['rest_sha256']==r['sha256'],'Foundation REST baseline changed without coordinated revision review')
for name,digest in manifest['interfaces'].items():need(hashlib.sha256((ROOT/name).read_bytes()).hexdigest()==digest,'shared interface changed without manifest/review: '+name)
if a.set:
 s=next((s for s in model['native']['sets'] if s['id']==a.set),None)
 need(s is not None and s['state']=='approved','native set lacks owner approval')
 sources=[ROOT/x.removeprefix('@repo:') for x in s['artifacts'] if x.startswith('@repo:proto/')]
 need(sources and len(sources)==len(s['artifacts']),'generation requires approved sources promoted into proto/; no external draft generation')
 for cmd,expected in [('protoc','libprotoc 36.1'),('protoc-gen-go','protoc-gen-go v1.36.11'),('protoc-gen-go-grpc','protoc-gen-go-grpc 1.6.2')]:
  need(subprocess.check_output([cmd,'--version'],text=True).strip()==expected,'unpinned native generator '+cmd)
 with tempfile.TemporaryDirectory(prefix='notification-generation-') as d:
  subprocess.run(['protoc','-I',str(ROOT),'--go_out='+d,'--go_opt=module=go-judge-system','--go-grpc_out='+d,'--go-grpc_opt=module=go-judge-system',*[str(x.relative_to(ROOT)) for x in sources]],cwd=ROOT,check=True)
  for f in Path(d).rglob('*.go'):
   target=ROOT/f.relative_to(d)
   if a.check:need(target.is_file() and target.read_bytes()==f.read_bytes(),'generated diff: '+str(target))
   else:target.parent.mkdir(parents=True,exist_ok=True);shutil.copyfile(f,target)
 print('Selected approved set generated/checked; owner must record actual generation/compile evidence atomically before commit')
else:
 need(a.check,'select approved CONTRACT_SET or --check')
 print('PASS frozen REST/shared interfaces; external generation remains limited to recorded approved sets')
