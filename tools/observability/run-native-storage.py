#!/usr/bin/env python3
"""Run native storage tests on the local Docker engine, never on a live host."""
import argparse
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile

parser=argparse.ArgumentParser()
parser.add_argument('--tool-image',required=True,help='Exact local image configuration digest with Python3, util-linux and e2fsprogs')
parser.add_argument('--output',type=Path,required=True)
args=parser.parse_args()
if not re.fullmatch('sha256:[a-f0-9]{64}',args.tool_image):raise SystemExit('Exact local fixture image required')
endpoint=subprocess.check_output(['docker','context','inspect','default','--format','{{.Endpoints.docker.Host}}'],text=True).strip()
if os.environ.get('DOCKER_HOST') or os.environ.get('DOCKER_TLS_VERIFY') or endpoint!='unix:///var/run/docker.sock':raise SystemExit('Local default Docker engine required')
# Privileged Docker snapshots existing device nodes at container creation.
# Fail before the fixture if the host prerequisite is absent; never load a
# kernel module or manufacture host device nodes as an implicit repair.
if not Path('/sys/module/loop').exists() or not Path('/dev/loop-control').exists():
    raise SystemExit('Existing loop kernel/device prerequisite unavailable; no host repair authorized')
args.output.mkdir(parents=True,exist_ok=True)
root=Path(__file__).resolve().parents[2]
work=Path(tempfile.mkdtemp(prefix='m014-native-storage-',dir='/var/tmp'))
(work/'data').mkdir();(work/'evidence').mkdir()
command=['docker','--context','default','run','--rm','--user','0','--privileged','--network','none','--memory','512m','--label','astracode.fixture=m014-task51','--tmpfs','/etc/astracode','--tmpfs','/run/astracode','--tmpfs','/srv/astracode','-e','M014_NATIVE_FILESYSTEM_FIXTURE=1','-e','PYTHONDONTWRITEBYTECODE=1','-v',str(root)+':/src:ro','-v',str(work/'data')+':/fixture','-v',str(work/'evidence')+':/evidence','--entrypoint','python3',args.tool_image,'/src/tools/observability/native-storage-fixture.py']
(args.output/'invocation.json').write_text(json.dumps(dict(command=command,fixture=str(work),scope='disposable local container only'),indent=2)+'\n')
with (args.output/'native-storage.txt').open('w') as output:result=subprocess.run(command,stdout=output,stderr=subprocess.STDOUT)
print((args.output/'native-storage.txt').read_text())
if result.returncode:raise SystemExit(result.returncode)
shutil.copyfile(work/'evidence/storage-result.json',args.output/'storage-result.json')
# These two exact disposable image files are no longer mounted after container removal.
for name in ('parent.ext4','other.ext4'):(work/'data'/name).unlink(missing_ok=True)
print('Native storage evidence:',args.output)
