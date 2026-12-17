#!/usr/bin/env python3
"""Validation/generation compiler: pinned official release, only named archive entries extracted."""
import hashlib,os,sys,urllib.request,zipfile,io
from pathlib import Path
URL='https://github.com/protocolbuffers/protobuf/releases/download/v36.1/protoc-36.1-linux-x86_64.zip'
SHA256='c4bc672d9d49214dc8cafdceadf4df92182d6ca8e3ec65a56b2d7de5602669b4'
target=Path(sys.argv[1]);target.mkdir(parents=True,exist_ok=True)
archive=target/'protoc.zip'
if not archive.exists() or hashlib.sha256(archive.read_bytes()).hexdigest()!=SHA256:
 with urllib.request.urlopen(URL,timeout=30) as response:data=response.read(20_000_001)
 if len(data)>20_000_000 or hashlib.sha256(data).hexdigest()!=SHA256:raise SystemExit('Protoc checksum mismatch')
 archive.write_bytes(data)
with zipfile.ZipFile(io.BytesIO(archive.read_bytes())) as z:
 for name in z.namelist():
  if name=='bin/protoc' or (name.startswith('include/google/protobuf/') and name.endswith('.proto') and '..' not in name.split('/')):
   p=target/name;p.parent.mkdir(parents=True,exist_ok=True);p.write_bytes(z.read(name))
os.chmod(target/'bin/protoc',0o700)
print('Verified libprotoc36.1 official archive',SHA256)
