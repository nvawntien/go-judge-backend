#!/usr/bin/env python3
"""Install the checksum-pinned official Goose release tool, without building with a different Go toolchain."""
import hashlib,os,subprocess,sys,urllib.request
from pathlib import Path
URL='https://github.com/pressly/goose/releases/download/v3.30.0/goose_linux_x86_64'
SHA256='cce6e6371670f0654adc0ece407b81a22e53ba51e24e17a80ff7a0e25cda8548'
p=Path(sys.argv[1]).resolve();p.parent.mkdir(parents=True,exist_ok=True)
if p.exists() and hashlib.sha256(p.read_bytes()).hexdigest()==SHA256:
 print('Verified pinned official Goose v3.30.0',SHA256);raise SystemExit(0)
with urllib.request.urlopen(URL,timeout=30) as response:
 data=response.read(100_000_001)
if len(data)>100_000_000 or hashlib.sha256(data).hexdigest()!=SHA256:raise SystemExit('Goose release checksum mismatch')
p.write_bytes(data);os.chmod(p,0o700)
version=subprocess.check_output([str(p),'-version'],text=True).strip()
if version!='goose version: v3.30.0':raise SystemExit('Unexpected Goose version')
print('Verified pinned official Goose v3.30.0',SHA256)
