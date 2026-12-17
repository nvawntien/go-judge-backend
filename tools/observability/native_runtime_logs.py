"""Bounded private CRI log snapshots for the disposable native fixture only.

This independent observer never participates in permit renewal. It preserves
original CRI bytes, not parsed application data, with explicit per-attempt
identity and capture failures. Output must be reviewed before publication.
"""
import hashlib,json,os,re,signal,stat,subprocess,sys,time
from pathlib import Path

COMPONENTS={'alloy','victorialogs','prometheus','grafana','grafana-plugin'}
PER_CONTAINER=128*1024
TOTAL=4*1024*1024
MAX_CONTAINERS=32


def handoff_private(fixture,output,owner):
    """Give the fixture owner only this observer's private outputs."""
    fixture=Path(fixture);output=Path(output)
    if output != fixture/'native-runtime-logs' or output.is_symlink():
        raise ValueError('fixed private fixture directory required')
    if not output.exists():return
    if not stat.S_ISDIR(output.lstat().st_mode):raise ValueError('private output directory required')
    os.chown(output,*owner,follow_symlinks=False);os.chmod(output,0o700,follow_symlinks=False)
    for path in output.iterdir():
        if path.name not in ('index.json','index.next') and not re.fullmatch(r'[a-f0-9]{64}\.(log|next)',path.name):continue
        if not stat.S_ISREG(path.lstat().st_mode):raise ValueError('regular private capture required')
        os.chown(path,*owner,follow_symlinks=False);os.chmod(path,0o600,follow_symlinks=False)


def observe(rows, log_root, output, *, now=time.time):
    """Capture a bounded current tail per immutable CRI attempt; preserve old tails."""
    log_root=Path(log_root).resolve();output=Path(output);output.mkdir(mode=0o700,parents=True,exist_ok=True)
    index_path=output/'index.json'
    index=json.loads(index_path.read_text()) if index_path.exists() else dict(containers={},errors=[])
    used=sum(p.stat().st_size for p in output.glob('*.log') if p.is_file())
    for row in rows:
        labels=row.get('labels',{});meta=row.get('metadata',{});component=meta.get('name');pod=labels.get('io.kubernetes.pod.name','');uid=labels.get('io.kubernetes.pod.uid','');ident=row.get('id','');attempt=meta.get('attempt')
        if labels.get('io.kubernetes.pod.namespace')!='astracode-app' or component not in COMPONENTS:continue
        if not (re.fullmatch(r'[a-z0-9]([-a-z0-9]*[a-z0-9])?',pod) and re.fullmatch(r'[a-f0-9-]{36}',uid) and re.fullmatch(r'[a-f0-9]{64}',ident) and type(attempt) is int and 0<=attempt<10000):
            index['errors'].append(dict(kind='invalid-container-identity',observed_at=now()));continue
        if ident not in index['containers'] and len(index['containers'])>=MAX_CONTAINERS:
            index['errors'].append(dict(kind='container-limit',observed_at=now()));continue
        source=log_root/('astracode-app_'+pod+'_'+uid)/component/(str(attempt)+'.log')
        dest=output/(ident+'.log')
        try:
            resolved=source.resolve(strict=True)
            if not resolved.is_relative_to(log_root) or not resolved.is_file():raise ValueError('outside pod logs')
            size=resolved.stat().st_size;old=dest.stat().st_size if dest.exists() else 0
            allowed=min(PER_CONTAINER,max(0,TOTAL-used+old))
            if allowed==0:raise ValueError('total capture limit')
            with resolved.open('rb') as f:
                f.seek(max(0,size-allowed));raw=f.read(allowed)
            pending=output/(ident+'.next');pending.write_bytes(raw);pending.chmod(0o600);pending.replace(dest);used+=len(raw)-old
            index['containers'][ident]=dict(container_id=ident,namespace='astracode-app',pod=pod,pod_uid=uid,container=component,attempt=attempt,cri_state=row.get('state'),observed_at=now(),source_size=size,captured_bytes=len(raw),truncated=size>len(raw),sha256=hashlib.sha256(raw).hexdigest(),file=dest.name)
        except (OSError,ValueError) as error:
            # Keep prior successful bytes if CRI deletes its old attempt first.
            index['errors'].append(dict(kind='capture-unavailable',container_id=ident,error_type=type(error).__name__,observed_at=now()))
    index['errors']=index['errors'][-256:]
    pending=output/'index.next';pending.write_text(json.dumps(index,indent=2)+'\n');pending.chmod(0o600);pending.replace(index_path)
    return index


def main():
    if not Path('/.dockerenv').exists() or os.environ.get('M014_NATIVE_STACK')!='1':raise SystemExit('Disposable native fixture only')
    if len(sys.argv)!=2 or Path(sys.argv[1])!=Path('/fixture/native-runtime-logs'):raise SystemExit('Fixed private fixture output required')
    fixture=Path('/fixture');info=fixture.stat();owner=(info.st_uid,info.st_gid);output=Path(sys.argv[1])
    running=True
    def stop(*_):
        nonlocal running
        running=False
    signal.signal(signal.SIGTERM,stop);signal.signal(signal.SIGINT,stop)
    try:
        while running and not Path('/fixture/native-runtime-logs.stop').exists():
            try:
                try:
                    value=json.loads(subprocess.check_output(['/bin/crictl','ps','-a','-o','json'],stderr=subprocess.DEVNULL,timeout=5))
                    observe(value['containers'],Path('/var/log/pods'),output)
                finally:handoff_private(fixture,output,owner)
            except Exception as error:
                # Do not expose source data or block the separate permit issuer.
                print('log-observer '+type(error).__name__,flush=True)
            time.sleep(1)
    finally:handoff_private(fixture,output,owner)

if __name__=='__main__':main()
