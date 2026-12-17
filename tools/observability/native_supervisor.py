"""Durable original process observations for a single acceptance owner.

SIGKILL/host loss cannot be made recoverable by invented completion receipts.
A continuation needs the original live supervisor and original successful records.
"""
import hashlib, json, os, signal, subprocess, sys, time, uuid
from pathlib import Path
from native_resume import process_identity, same_process
from native_retirement import clock_identity


def atomic(path, value):
    path=Path(path);path.parent.mkdir(parents=True,exist_ok=True)
    pending=path.with_suffix(path.suffix+'.next')
    with pending.open('w') as stream:
        json.dump(value,stream,indent=2);stream.write('\n');stream.flush();os.fsync(stream.fileno())
    pending.replace(path)
    descriptor=os.open(path.parent,os.O_DIRECTORY)
    try:os.fsync(descriptor)
    finally:os.close(descriptor)


class Supervised:
    def __init__(self, supervisor, child, row, path):
        self.supervisor=supervisor;self.child=child;self.row=row;self.path=path
    def __getattr__(self, key): return getattr(self.child,key)
    def poll(self):
        code=self.child.poll()
        if code is not None and self.row['state']=='RUNNING':
            self.row.update(state='EXITED',exit_code=code,finished_monotonic=time.monotonic(),finished_utc=time.time())
            atomic(self.path,self.row)
        return code
    def wait(self, timeout=600):
        try:code=self.child.wait(timeout=timeout)
        except subprocess.TimeoutExpired:
            self.row['deadline_exceeded']=True;atomic(self.path,self.row)
            raise
        if self.row['state']=='RUNNING':
            self.row.update(state='EXITED',exit_code=code,finished_monotonic=time.monotonic(),finished_utc=time.time())
            atomic(self.path,self.row)
        self.supervisor.heartbeat()
        return code


class Supervisor:
    def __init__(self, root):
        self.root=Path(root);self.path=self.root/'supervision.json';self.children=[];self.old_handlers={}
        assert not self.path.exists(),'New supervision identity required'
        self.row=dict(run_id=uuid.uuid4().hex,state='RUNNING',parent=process_identity(os.getpid()),
                      command=list(sys.argv),clock=clock_identity(),started_monotonic=time.monotonic(),started_utc=time.time())
        self.heartbeat()
    def heartbeat(self):
        self.row.update(heartbeat_monotonic=time.monotonic(),heartbeat_utc=time.time());atomic(self.path,self.row)
    def install_signals(self):
        def interrupted(number,frame):
            # Python handlers do not supply siginfo; never infer a sender.
            for sig in self.old_handlers:signal.signal(sig,signal.SIG_IGN)
            self.row.update(signal=number,signal_sender='unknown',state='INTERRUPTED');self.heartbeat()
            raise InterruptedError('Acceptance supervisor received signal '+str(number))
        for number in (signal.SIGTERM,signal.SIGINT,signal.SIGHUP):
            self.old_handlers[number]=signal.signal(number,interrupted)
    def restore_signals(self):
        for number,handler in self.old_handlers.items():signal.signal(number,handler)
    def spawn(self, command, **options):
        self.heartbeat();started=time.monotonic();utc=time.time()
        command=list(map(str,command));child=subprocess.Popen(command,**options)
        # posix_spawn can return while /proc still exposes the parent's argv.
        # Observe the intended executed command, never seal that transient hash.
        expected=hashlib.sha256(b'\0'.join(os.fsencode(v) for v in command)+b'\0').hexdigest()
        end=time.monotonic()+2
        while True:
            try:identity=process_identity(child.pid)
            except FileNotFoundError:identity=None
            if identity and identity['command_sha256']==expected:break
            if time.monotonic()>=end or child.poll() is not None:
                child.kill();child.wait(timeout=5)
                raise RuntimeError('Executed child identity unavailable; no original process proof')
            time.sleep(.005)
        path=self.root/'executions'/('%03d.json'%len(self.children))
        row=dict(kind='process',state='RUNNING',run_id=self.row['run_id'],command=list(map(str,command)),
                 parent=self.row['parent'],process=identity,clock=self.row['clock'],
                 started_monotonic=started,started_utc=utc,exit_code=None,
                 timing_scope='spawn call and parent-observed wait/poll completion; not kernel exit timestamps')
        atomic(path,row);wrapped=Supervised(self,child,row,path);self.children.append(wrapped);return wrapped
    def execution(self, child=None, *, started=None, command=None):
        if child is not None:
            assert child.poll()==0 and child.row['state']=='EXITED','Successful original process execution required'
            return dict(path=str(child.path.relative_to(self.root)),**child.row)
        assert started is not None and command,'Original inline operation interval required'
        row=dict(kind='inline',state='RETURNED',run_id=self.row['run_id'],parent=self.row['parent'],
                 clock=self.row['clock'],command=command,started_monotonic=started,
                 finished_monotonic=time.monotonic())
        path=self.root/'executions'/('inline-'+uuid.uuid4().hex+'.json');atomic(path,row)
        return dict(path=str(path.relative_to(self.root)),**row)
    def live(self):
        self.heartbeat()
        assert same_process(self.row['parent']),'Parent identity changed'
    def finish(self, status):
        self.row.update(state=status,finished_monotonic=time.monotonic(),finished_utc=time.time());self.heartbeat();self.restore_signals()


def verify_execution(root, execution, supervision):
    assert execution['run_id']==supervision['run_id'] and execution['clock']==supervision['clock']
    assert execution['parent']==supervision['parent'],'Original parent provenance required'
    path=root/execution['path'];assert path.resolve().is_relative_to(root.resolve())
    original=json.loads(path.read_text());assert original=={k:v for k,v in execution.items() if k!='path'},'Execution receipt differs from original'
    assert execution['command'] and supervision['started_monotonic']<=execution['started_monotonic']<=execution['finished_monotonic']<=supervision['heartbeat_monotonic']
    if execution['kind']=='process':assert execution['state']=='EXITED' and type(execution['exit_code']) is int and execution['exit_code']==0 and execution['process']
    else:assert execution['kind']=='inline' and execution['state']=='RETURNED' and 'exit_code' not in execution


def verify_supervision(root, manifest):
    value=json.loads((root/'supervision.json').read_text())
    assert value['state']=='RUNNING' and value['run_id']==manifest['run_id']
    assert value['clock']==clock_identity() and same_process(value['parent'])
    assert 0<=time.monotonic()-value['heartbeat_monotonic']<15,'Stale supervisor heartbeat'
    assert manifest['live_processes'],'Owner/browser/authority supervision required'
    for row in manifest['live_processes']:
        path=root/row['path'];assert path.resolve().is_relative_to(root.resolve())
        original=json.loads(path.read_text());assert original['run_id']==value['run_id'] and original['state']=='RUNNING'
        assert original['process']==row['process'] and same_process(row['process']),'Required fixture process exited or identity changed'
    assert len(manifest['live_processes'])==5 and len({(r['process']['pid'],r['process']['start_ticks']) for r in manifest['live_processes']})==5,'Distinct live process identities required'
    assert {r['role'] for r in manifest['live_processes']}=={'owner','judge-observer','authority','edge','resource-browser'}
    return value
