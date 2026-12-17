#!/usr/bin/env python3
"""Pinned generator/compile/diff probe in temp files only; no Auth/Problem/Contest or runtime proto generated."""
import os,subprocess,sys,tempfile
from pathlib import Path
ROOT=Path(__file__).resolve().parents[2]
protoc=sys.argv[1]
for cmd,expected in [([protoc,'--version'],'libprotoc 36.1'),(['protoc-gen-go','--version'],'protoc-gen-go v1.36.11'),(['protoc-gen-go-grpc','--version'],'protoc-gen-go-grpc 1.6.2')]:
 assert subprocess.check_output(cmd,text=True).strip()==expected,'unreviewed generator version'
with tempfile.TemporaryDirectory(prefix='notification-codegen-probe-') as folder:
 root=Path(folder);source=root/'foundation_probe.proto'
 source.write_text('syntax="proto3"; package synthetic.foundation; option go_package="go-judge-system/pkg/pb/notificationfixture;notificationfixture"; message Probe {} service ToolProbe { rpc Check(Probe) returns (Probe); }\n')
 outputs=[]
 for name in ['first','second']:
  out=root/name;out.mkdir()
  subprocess.run([protoc,'-I',str(root),'--go_out='+str(out),'--go_opt=module=go-judge-system','--go-grpc_out='+str(out),'--go-grpc_opt=module=go-judge-system',source.name],cwd=root,check=True)
  files=sorted(out.rglob('*.go'));assert len(files)==2
  outputs.append({str(p.relative_to(out)):p.read_bytes() for p in files})
 assert outputs[0]==outputs[1],'nondeterministic generated output'
 env=dict(os.environ,GOTOOLCHAIN='go1.25.8',GOWORK='off')
 subprocess.run(['go','test',*[str(p) for p in sorted((root/'first').rglob('*.go'))]],cwd=ROOT/'pkg',env=env,check=True)
print('PASS pinned self-owned synthetic codegen, deterministic diff and compile; no external/runtime generation')
