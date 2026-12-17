#!/usr/bin/env python3
"""Install sealed bytes only into temporary root mirrors inside a disposable container."""
import argparse
import json
import os
from pathlib import Path
import sys
import tempfile

p=argparse.ArgumentParser();p.add_argument('--installer-dir',type=Path,required=True);p.add_argument('--package',type=Path,required=True);p.add_argument('--sha256',required=True);p.add_argument('--source',required=True)
a=p.parse_args()
if os.geteuid()!=0 or not Path('/.dockerenv').exists() or os.environ.get('M014_READER_CONTAINER')!='1':raise SystemExit('Disposable root filesystem fixture only')
sys.path.insert(0,str(a.installer_dir))
from reader_install import install
from reader_package import capability
raw=a.package.read_bytes();result={}
for role in ['app','judge']:
 with tempfile.TemporaryDirectory() as directory:
  root=Path(directory);(root/'etc/astracode').mkdir(parents=True)
  (root/'etc/astracode/node-role').write_text(role)
  kept=root/'etc/astracode/core-settings';kept.write_text('synthetic executor/schema settings retained')
  evidence=install(raw,a.sha256,a.source,role,root=root,observe=lambda role:None)
  assert capability(root,role)==evidence
  assert install(raw,a.sha256,a.source,role,root=root,observe=lambda role:None)==evidence
  assert kept.read_text()=='synthetic executor/schema settings retained'
  result[role]=dict(source=evidence['source'],package_sha256=evidence['package_sha256'],verified_files=len(evidence['files']),formats=evidence['formats'],idempotent=True,core_settings_preserved=True)
print(json.dumps(dict(scope='native root filesystem mirrors; service quiescence callback is a fixture; no live host installation',roles=result),indent=2))
