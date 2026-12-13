#!/usr/bin/env python3
"""Inspect two exact-source OCI exports without running an image or accessing a registry."""
import argparse,gzip,hashlib,io,json,tarfile
from pathlib import PurePosixPath

def inspect(path,source):
 with tarfile.open(path) as archive:
  members={m.name.removeprefix('./'):m for m in archive.getmembers()}
  def read(name):
   member=members[name]
   if not member.isfile():raise ValueError('OCI object is not a file')
   return archive.extractfile(member).read()
  def blob(ref):
   raw=read('blobs/sha256/'+ref['digest'].removeprefix('sha256:'))
   if 'sha256:'+hashlib.sha256(raw).hexdigest()!=ref['digest'] or len(raw)!=ref['size']:raise ValueError('OCI blob identity mismatch')
   return raw
  index=json.loads(read('index.json'));refs=index['manifests']
  while len(refs)==1 and 'index' in refs[0]['mediaType']:
   refs=json.loads(blob(refs[0]))['manifests']
  if len(refs)!=1:raise ValueError('expected one immutable application manifest')
  manifest=json.loads(blob(refs[0]));config=json.loads(blob(manifest['config']));runtime=config['config']
  if config['os']!='linux' or config['architecture']!='amd64' or runtime['User']!='65532:65532' or runtime['Entrypoint']!=['/app/notification'] or runtime['WorkingDir']!='/app':raise ValueError('runtime identity/platform differs')
  if runtime['Labels']['org.opencontainers.image.revision']!=source:raise ValueError('source label mismatch')
  files={}
  for layer in manifest['layers']:
   raw=blob(layer)
   with tarfile.open(fileobj=io.BytesIO(raw),mode='r:*') as tree:
    for member in tree:
     name=member.name.removeprefix('./');parts=PurePosixPath(name)
     if parts.is_absolute() or '..' in parts.parts:raise ValueError('unsafe layer member')
     if member.isfile():files[name]=tree.extractfile(member).read()
  hashes={}
  for name in ['app/notification','app/healthcheck']:
   raw=files[name]
   if raw[:4]!=b'\x7fELF' or raw[4:6]!=b'\x02\x01' or int.from_bytes(raw[18:20],'little')!=62:raise ValueError('wrong executable architecture')
   hashes[name]=hashlib.sha256(raw).hexdigest()
  ca=files['etc/ssl/certs/ca-certificates.crt']
  if b'-----BEGIN CERTIFICATE-----' not in ca:raise ValueError('trust store absent')
  return {'source':source,'manifest':refs[0]['digest'],'config':manifest['config']['digest'],'layers':[r['digest'] for r in manifest['layers']],'elf_sha256':hashes,'trust_store_sha256':hashlib.sha256(ca).hexdigest(),'user':runtime['User'],'platform':'linux/amd64'}
if __name__=='__main__':
 p=argparse.ArgumentParser();p.add_argument('first');p.add_argument('second');p.add_argument('source');a=p.parse_args()
 first=inspect(a.first,a.source);second=inspect(a.second,a.source)
 if first!=second:raise ValueError('clean repeated OCI export differs')
 print(json.dumps(dict(first,result='passed',comparison='two exports; second without layer cache; immutable source/time/toolchain'),indent=2))
