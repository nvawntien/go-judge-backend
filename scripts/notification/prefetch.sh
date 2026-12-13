#!/usr/bin/env bash
# Source-bound callers own the authorization and outer 55s envelope. No fixture execution.
set -euo pipefail
umask 077
current_stage=configuration
stage_started=$SECONDS
finish_stage() {
  printf '{"stage":"%s","exit_status":%d,"elapsed_seconds":%d}\n' "$current_stage" "$1" "$((SECONDS-stage_started))" >> "$PREFETCH_EVIDENCE_DIR/prefetch-stages.jsonl"
}
begin_stage() {
  finish_stage 0
  current_stage=$1
  stage_started=$SECONDS
  printf '{"stage":"%s","result":"running"}\n' "$current_stage" > "$PREFETCH_EVIDENCE_DIR/prefetch-current-stage.json"
}
# All working/evidence/control paths must be outside the immutable checkout.
python3 - <<'PY'
import json,os,re,subprocess
from pathlib import Path
diagnostic_ready=False
try:
    root=Path.cwd().resolve();paths={};diagnostic_ready=False
    for key in ['PREFETCH_CONTROL_DIR','PREFETCH_STATE_DIR','PREFETCH_EVIDENCE_DIR','GITHUB_ENV']:
        path=Path(os.environ[key]).resolve()
        if path.is_relative_to(root) or root.is_relative_to(path) or any(c in str(path) for c in '\r\n'):
            raise SystemExit('Invalid external preparation path')
        paths[key]=path
        if key!='GITHUB_ENV':path.mkdir(mode=0o700,parents=True,exist_ok=True)
    folders=[paths[key] for key in ['PREFETCH_CONTROL_DIR','PREFETCH_STATE_DIR','PREFETCH_EVIDENCE_DIR']]
    if any(a.is_relative_to(b) or b.is_relative_to(a) for i,a in enumerate(folders) for b in folders[i+1:]):
        raise SystemExit('Preparation directories must be disjoint')
    if any(paths['GITHUB_ENV'].is_relative_to(folder) or folder.is_relative_to(paths['GITHUB_ENV']) for folder in folders):
        raise SystemExit('Environment export must be separate from preparation directories')
    diagnostic_ready=True
    profiles={'coordination':('notification','workspace'),'directory':('auth','workspace'),'email':('notification','module')}
    profile=os.environ.get('PREFETCH_PROFILE')
    if profiles.get(profile)!=(os.environ.get('PREFETCH_TARGET_MODULE'),os.environ.get('PREFETCH_WORKSPACE_MODE')):
        raise SystemExit('Unsupported preparation profile')
    for key,size in [('PREFETCH_SOURCE_SHA',40),('PREFETCH_INPUT_MANIFEST_SHA256',64),('PREFETCH_CONTROL_MANIFEST_SHA256',64)]:
        if not re.fullmatch('[0-9a-f]{'+str(size)+'}',os.environ.get(key,'')):
            raise SystemExit('Invalid source or manifest binding')
    revision=subprocess.check_output(['git','rev-parse','HEAD'],text=True,stderr=subprocess.DEVNULL).strip()
    if revision!=os.environ['PREFETCH_SOURCE_SHA']:raise SystemExit('Source binding mismatch')
    caches={}
    for key in ['GOMODCACHE','GOCACHE']:
        raw=os.environ.get(key,'')
        path=Path(raw).resolve()
        if not raw or not Path(raw).is_absolute() or path.is_relative_to(root) or root.is_relative_to(path) or any(c in raw for c in '\r\n'):
            raise SystemExit('Invalid external cache root')
        if any(path.is_relative_to(paths[k]) or paths[k].is_relative_to(path) for k in ['PREFETCH_CONTROL_DIR','PREFETCH_EVIDENCE_DIR']):
            raise SystemExit('Cache roots overlap control or evidence')
        caches[key]=str(path)
    if Path(caches['GOMODCACHE']).is_relative_to(caches['GOCACHE']) or Path(caches['GOCACHE']).is_relative_to(caches['GOMODCACHE']):
        raise SystemExit('Cache roots must be disjoint')
    row={'profile':profile,'source_sha':revision,'input_manifest_sha256':os.environ['PREFETCH_INPUT_MANIFEST_SHA256'],
         'control_manifest_sha256':os.environ['PREFETCH_CONTROL_MANIFEST_SHA256'],'cache_roots':caches,
         'workspace_mode':os.environ['PREFETCH_WORKSPACE_MODE'],'target_module':os.environ['PREFETCH_TARGET_MODULE'],
         'offline_cache_closure':{'modules':False,'test_dependencies':False,'race':True},'result':'running'}
    (paths['PREFETCH_EVIDENCE_DIR']/'prefetch-bindings.json').write_text(json.dumps(row,sort_keys=True,indent=2)+'\n')
except (Exception,SystemExit):
    if diagnostic_ready:
        def pin(key,size):
            value=os.environ.get(key,'')
            return value if re.fullmatch('[0-9a-f]{'+str(size)+'}',value) else None
        profile=os.environ.get('PREFETCH_PROFILE')
        row={'result':'rejected','stage':'configuration','category':'configuration_rejected',
             'profile':profile if profile in ('coordination','directory','email') else None,
             'source_sha':pin('PREFETCH_SOURCE_SHA',40),
             'input_manifest_sha256':pin('PREFETCH_INPUT_MANIFEST_SHA256',64),
             'control_manifest_sha256':pin('PREFETCH_CONTROL_MANIFEST_SHA256',64)}
        folder=paths['PREFETCH_EVIDENCE_DIR']
        (folder/'prefetch-bindings.json').write_text(json.dumps(row,sort_keys=True)+'\n')
        (folder/'prefetch-current-stage.json').write_text(json.dumps({'stage':'configuration','result':'rejected'})+'\n')
    raise SystemExit('Preparation configuration rejected') from None
PY
# The EXIT check runs even on command failure: source mutation never becomes a clean receipt.
finish() {
  local result=$?
  trap - EXIT
  if test -f "$PREFETCH_EVIDENCE_DIR/source-before.json"; then
    if ! source_integrity; then result=1; fi
  fi
  finish_stage "$result"
  PREFETCH_EXIT_STATUS="$result" PREFETCH_FINAL_STAGE="$current_stage" python3 - <<'FINISH_PY'
import json,os
from pathlib import Path
folder=Path(os.environ['PREFETCH_EVIDENCE_DIR']);path=folder/'prefetch-bindings.json'
row=json.loads(path.read_text());row.update(result='passed' if os.environ['PREFETCH_EXIT_STATUS']=='0' else 'failed',
    stage=os.environ['PREFETCH_FINAL_STAGE'],gowork=os.environ.get('GOWORK','off'))
path.write_text(json.dumps(row,sort_keys=True,indent=2)+'\n')
(folder/'prefetch-current-stage.json').write_text(json.dumps({'stage':row['stage'],'result':row['result']})+'\n')
FINISH_PY
  # Publish only after the last integrity gate and final receipt writes succeed.
  if test "$result" -eq 0; then
    printf 'GOWORK=%s\n' "$GOWORK" >> "$GITHUB_ENV"
  fi
  exit "$result"
}
source_integrity() {
  python3 - "${1:-after}" <<'INTEGRITY_PY'
import hashlib,json,os,stat,subprocess,sys
from pathlib import Path
try:
    root=Path.cwd();folder=Path(os.environ['PREFETCH_EVIDENCE_DIR'])
    files={};metadata={}
    entries=[]
    for parent,dirs,names in os.walk(root,followlinks=False):
        dirs[:]=sorted(name for name in dirs if name!='.git')
        entries.extend(Path(parent)/name for name in sorted(dirs+names) if name!='.git')
    for path in sorted(entries):
        name=str(path.relative_to(root));mode=path.lstat().st_mode
        if path.is_symlink():
            if not path.resolve().is_relative_to(root.resolve()):raise ValueError('external source symlink')
            files[name]={'symlink':os.readlink(path),'mode':stat.S_IMODE(mode)}
        elif path.is_file():
            digest=hashlib.sha256(path.read_bytes()).hexdigest()
            files[name]={'sha256':digest,'mode':stat.S_IMODE(mode)}
            if path.name in ('go.mod','go.sum') or path in (root/'go.work',root/'go.work.sum'):metadata[name]=digest
        elif path.is_dir():files[name]={'directory':True,'mode':stat.S_IMODE(mode)}
        else:raise ValueError('unsupported source entry')
    revision=subprocess.check_output(['git','rev-parse','HEAD','HEAD^{tree}'],text=True,stderr=subprocess.DEVNULL).splitlines()
    clean=not subprocess.check_output(['git','status','--porcelain'],stderr=subprocess.DEVNULL).strip()
    if sys.argv[1]=='before':
        if not clean or revision[0]!=os.environ['PREFETCH_SOURCE_SHA']:raise ValueError('source mismatch')
        row={'metadata_sha256':metadata,'source_files':files,'git_clean':True,'source_revision':revision}
        (folder/'source-before.json').write_text(json.dumps(row,sort_keys=True,indent=2)+'\n')
    else:
        before=json.loads((folder/'source-before.json').read_text())
        row={'metadata_sha256':metadata,'metadata_unchanged':metadata==before['metadata_sha256'],
             'source_files_sha256':hashlib.sha256(json.dumps(files,sort_keys=True).encode()).hexdigest(),
             'source_files_unchanged':files==before['source_files'],'git_clean':clean,
             'source_revision':revision,'source_revision_unchanged':revision==before['source_revision']}
        (folder/'source-after.json').write_text(json.dumps(row,sort_keys=True,indent=2)+'\n')
        if not all(row[k] for k in ['metadata_unchanged','source_files_unchanged','git_clean','source_revision_unchanged']):raise ValueError('source mutation')
except Exception:
    raise SystemExit('Frozen source integrity rejected') from None
INTEGRITY_PY
}
trap finish EXIT
begin_stage source_clean_before
source_integrity before
begin_stage goose_download
download_result=0
curl --location --proto '=https' --proto-redir '=https' --max-redirs 3 \
  --max-filesize 43765920 --fail --silent --retry 0 --connect-timeout 10 --max-time 25 \
  --write-out '%{http_code} %{size_download} %{num_redirects}\n' \
  https://github.com/pressly/goose/releases/download/v3.30.0/goose_linux_x86_64 \
  -o "$PREFETCH_STATE_DIR/goose" > "$PREFETCH_EVIDENCE_DIR/goose-response.txt" 2>/dev/null || download_result=$?
printf '%d\n' "$download_result" > "$PREFETCH_EVIDENCE_DIR/goose-exit.txt"
if test -f "$PREFETCH_STATE_DIR/goose"; then
  sha256sum "$PREFETCH_STATE_DIR/goose" > "$PREFETCH_EVIDENCE_DIR/goose-sha256.txt"
  wc -c < "$PREFETCH_STATE_DIR/goose" > "$PREFETCH_EVIDENCE_DIR/goose-bytes.txt"
fi
test "$download_result" -eq 0
begin_stage goose_response
read -r download_status download_bytes download_redirects < "$PREFETCH_EVIDENCE_DIR/goose-response.txt"
[[ "$download_status" == 200 && "$download_bytes" == 43765920 && "$download_redirects" =~ ^[0-3]$ ]]
begin_stage goose_checksum
printf '%s  %s\n' cce6e6371670f0654adc0ece407b81a22e53ba51e24e17a80ff7a0e25cda8548 "$PREFETCH_STATE_DIR/goose" | sha256sum --check --status
chmod 700 "$PREFETCH_STATE_DIR/goose"
begin_stage go_version
GOTOOLCHAIN=local go env GOVERSION > "$PREFETCH_EVIDENCE_DIR/go-version.txt" 2>/dev/null
test "$(cat "$PREFETCH_EVIDENCE_DIR/go-version.txt")" = go1.25.8
begin_stage workspace_prepare
if [[ "$PREFETCH_WORKSPACE_MODE" == workspace ]]; then
  python3 - <<'PY'
import json,os,re
from pathlib import Path
root=Path.cwd().resolve();source=root/'go.work'
if Path(os.environ.get('GOWORK',str(source))).resolve()!=source:raise SystemExit('Unexpected original workspace')
lines=[line.strip() for line in source.read_text().splitlines() if line.strip()]
if lines[:2]!=['go 1.25.8','use ('] or lines[-1]!=')':raise SystemExit('Unsupported frozen workspace directives')
uses=lines[2:-1]
if not uses or any(not re.fullmatch(r'\./[a-zA-Z0-9_/-]+',value) or '..' in Path(value).parts for value in uses):raise SystemExit('Invalid original workspace root')
modules=[(root/value).resolve() for value in uses]
if len(set(modules))!=len(modules) or any(not p.is_relative_to(root) or not (p/'go.mod').is_file() for p in modules):raise SystemExit('Missing original workspace module')
if root/'services'/os.environ['PREFETCH_TARGET_MODULE'] not in modules:raise SystemExit('Target outside original workspace')
folder=Path(os.environ['PREFETCH_STATE_DIR'])/'workspace';folder.mkdir(mode=0o700)
(folder/'go.work').write_text('go 1.25.8\n\nuse (\n'+''.join('  '+json.dumps(str(p))+'\n' for p in modules)+')\n')
(folder/'go.work.sum').write_bytes((root/'go.work.sum').read_bytes())
Path(os.environ['PREFETCH_EVIDENCE_DIR'],'workspace-binding.json').write_text(json.dumps({'go':'1.25.8','original_use':uses,'absolute_use':[str(p) for p in modules]},sort_keys=True,indent=2)+'\n')
PY
  export GOWORK="$PREFETCH_STATE_DIR/workspace/go.work"
else
  export GOWORK=off
fi
export GOTOOLCHAIN=local
begin_stage dependency_download
(cd "services/$PREFETCH_TARGET_MODULE" && go mod download) >/dev/null 2>&1
begin_stage module_closure
(cd "services/$PREFETCH_TARGET_MODULE" && GOPROXY=off GOSUMDB=off go list -m all) >/dev/null 2>&1
python3 - <<'PY_MODULES'
import json,os
from pathlib import Path
p=Path(os.environ['PREFETCH_EVIDENCE_DIR'])/'prefetch-bindings.json';row=json.loads(p.read_text());row['offline_cache_closure']['modules']=True;p.write_text(json.dumps(row,sort_keys=True,indent=2)+'\n')
PY_MODULES
begin_stage test_dependency_closure
(cd "services/$PREFETCH_TARGET_MODULE" && GOPROXY=off GOSUMDB=off go list -deps -test -race -mod=readonly ./internal/adapter/outbound/persistence/postgres) >/dev/null 2>&1
python3 - <<'PY_TESTS'
import json,os
from pathlib import Path
p=Path(os.environ['PREFETCH_EVIDENCE_DIR'])/'prefetch-bindings.json';row=json.loads(p.read_text());row['offline_cache_closure']['test_dependencies']=True;p.write_text(json.dumps(row,sort_keys=True,indent=2)+'\n')
PY_TESTS
begin_stage source_clean_after
source_integrity
begin_stage image_pull
docker --context default pull --platform linux/amd64 postgres@sha256:8a8d55343d6fc456cb183453e3094ff140b984157b36b48f817dd581654f2aec >/dev/null 2>&1
begin_stage image_tag
docker --context default tag postgres@sha256:8a8d55343d6fc456cb183453e3094ff140b984157b36b48f817dd581654f2aec postgres:15.6-alpine >/dev/null 2>&1
begin_stage image_inspect
docker --context default image inspect postgres:15.6-alpine > "$PREFETCH_STATE_DIR/image-inspect.json" 2>/dev/null
begin_stage image_identity
python3 "$PREFETCH_CONTROL_DIR/image_identity.py" \
  --inspect "$PREFETCH_STATE_DIR/image-inspect.json" \
  --index "$PREFETCH_CONTROL_DIR/testdata/postgres-15.6/index.json" \
  --manifest "$PREFETCH_CONTROL_DIR/testdata/postgres-15.6/manifest.json" \
  --config "$PREFETCH_CONTROL_DIR/testdata/postgres-15.6/config.json" \
  --output "$PREFETCH_EVIDENCE_DIR/image-identity.json" >/dev/null 2>&1
begin_stage workspace_export
# Recheck before publishing GOWORK to subsequent fixture steps.
source_integrity
