#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
venv=${NOTIFICATION_CHECK_VENV:-${TMPDIR:-/tmp}/astracode-notification-checks}
if [[ ! -x "$venv/bin/python" ]]; then python3 -m venv "$venv"; fi
"$venv/bin/python" -m pip install --disable-pip-version-check -q -r docs/architecture/contracts/notification/checks/requirements.lock
checks=docs/architecture/contracts/notification/checks
"$venv/bin/python" "$checks/validate-contracts.py"
"$venv/bin/python" "$checks/validate-lifecycle.py"
"$venv/bin/python" -m unittest discover -s "$checks" -p 'test_*.py' -v
"$venv/bin/python" scripts/notification/generate-contracts.py --check
compiler=${TMPDIR:-/tmp}/astracode-notification-protoc36.1
python3 scripts/notification/prepare-protoc.py "$compiler"
NOTIFICATION_PROTOC_ROOT="$compiler" "$venv/bin/python" - <<'PYTHON'
import os,sys,subprocess
from pathlib import Path
sys.path.insert(0,'docs/architecture/contracts/notification/checks')
from repository import ROOT,CONTRACTS,load_repository,artifact_path
model,paths=load_repository();compiler=Path(os.environ['NOTIFICATION_PROTOC_ROOT'])
sources=[artifact_path(ROOT,CONTRACTS,item,paths) for s in model['native']['sets'] for item in s['artifacts'] if item.endswith('.proto')]
subprocess.run([str(compiler/'bin/protoc'),'-I',str(CONTRACTS/'proto'),'-I',str(ROOT),'-I',str(compiler/'include'),'--descriptor_set_out='+str(compiler/'notification.pb'),'--include_imports',*[str(p) for p in sources]],check=True)
# Reuse the selected-set checker for every actually promoted/generated approved set.
for item in model['native']['sets']:
    if item['state']=='approved' and item.get('generation_evidence'):
        subprocess.run([sys.executable,str(ROOT/'scripts/notification/generate-contracts.py'),'--set',item['id'],'--check'],cwd=ROOT,env={**os.environ,'PATH':str(compiler/'bin')+os.pathsep+os.environ['PATH']},check=True)

PYTHON
python3 scripts/notification/check-codegen.py "$compiler/bin/protoc"
npm --prefix docs/architecture/contracts/events/checks ci --ignore-scripts
npm --prefix docs/architecture/contracts/events/checks test
npm --prefix docs/architecture/contracts/events/checks run test:archive
