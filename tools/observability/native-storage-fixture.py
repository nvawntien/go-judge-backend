#!/usr/bin/env python3
"""Native, destructive only to newly created disposable loop files in a container."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import time
import uuid
import shutil

if os.environ.get("M014_NATIVE_FILESYSTEM_FIXTURE") != "1" or not Path("/.dockerenv").exists():
    raise SystemExit("Requires the explicit disposable container fixture")
sys.path.insert(0,"/src/infra/azure/lifecycle")
import telemetry_storage as storage
import native_loop
native_loop.install(storage)
from telemetry_retire import detach
from types import SimpleNamespace

results={}
def run(*args):
    native_loop.prepare(args)
    result=subprocess.run(args,text=True,capture_output=True)
    if result.returncode:raise RuntimeError(str(args)+": "+result.stdout+result.stderr)
    return result.stdout.strip()
def passed(name):
    results[name]="PASS"
    print("PASS",name,flush=True)
def refused(name, action):
    try: action()
    except (ValueError,OSError,KeyError,subprocess.SubprocessError): passed(name)
    else: raise AssertionError("Expected refusal: "+name)
def rewrite(path,value):
    path.write_text(json.dumps(value));path.chmod(0o600)
def image_hash():
    with storage.IMAGE.open("rb") as file:return hashlib.file_digest(file,"sha256").hexdigest()
def state_for_mount():
    row=storage.mounted(storage.MOUNT)
    return dict(boot=Path('/proc/sys/kernel/random/boot_id').read_text().strip(),mount_id=row['id'],source=row['source'],uuid=storage.private_file(storage.IDENTITY)['uuid'],inode=storage.IMAGE.stat().st_ino)

# Reproduce cloud-init's executable installation; source files are intentionally 0644.
installed=Path('/usr/local/libexec/astra/app-disk')
installed.parent.mkdir(parents=True,exist_ok=True)
shutil.copyfile('/src/infra/azure/cloud-init/app-disk.py',installed)
installed.chmod(0o755)
fixture=Path('/fixture')
if list(fixture.iterdir()) or storage.mounted(storage.PARENT) or storage.IMAGE.exists():
    raise SystemExit("Fixture must be empty; no retained data may be used")
Path('/run/astracode').mkdir(exist_ok=True)
Path('/etc/astracode').mkdir(exist_ok=True)
storage.PARENT.mkdir(parents=True,mode=0o700)
started=time.time()
parent=fixture/'parent.ext4'
parent_device=None
try:
    refused('missing_parent_mount',storage.parent_identity)
    with parent.open('xb') as file:os.posix_fallocate(file.fileno(),0,16*1024**3)
    parent_uuid=str(uuid.uuid4())
    run('mkfs.ext4','-q','-F','-m','0','-U',parent_uuid,str(parent))
    run('mount','-t','ext4','-o','loop,nodev,nosuid',str(parent),str(storage.PARENT))
    parent_device=storage.mounted(storage.PARENT)['source']
    for link in (Path('/dev/disk/azure/data/by-lun/0'),Path('/dev/disk/azure/scsi1/lun0'),Path('/dev/disk/by-uuid')/parent_uuid):
        link.parent.mkdir(parents=True,exist_ok=True);link.symlink_to(parent_device)
    expected=Path('/etc/astracode/app-data-uuid');expected.write_text(parent_uuid+'\n')
    expected.write_text(str(uuid.uuid4())+'\n')
    refused('wrong_parent_identity',storage.parent_identity)
    expected.write_text(parent_uuid+'\n')
    # Exhaust reserve before initialization without changing production constants.
    reserve=storage.PARENT/'application-reserved'
    with reserve.open('xb') as file:os.posix_fallocate(file.fileno(),0,5*1024**3)
    refused('insufficient_parent_reserve',lambda:storage.initialize(storage.SIZE))
    if storage.IMAGE.exists():raise AssertionError('Image created despite insufficient reserve')
    reserve.unlink()
    refused('capacity_not_approved',lambda:storage.initialize(None))
    partial=storage.IMAGE.with_name('.telemetry.ext4.initializing')
    partial.parent.mkdir(mode=0o700)
    partial.write_bytes(b'interrupted allocation')
    refused('interrupted_initial_allocation',lambda:storage.initialize(storage.SIZE))
    partial.unlink()
    identity=storage.initialize(storage.SIZE)
    digest=image_hash()
    if storage.initialize(None)!=identity or image_hash()!=digest:raise AssertionError('Retained setup rewrote image')
    passed('exact_4gib_fully_allocated_image')
    passed('idempotent_initialize_preserves_all_image_bytes')
    refused('unmounted_root_not_a_volume',storage.verify_mount)
    identity_bad=dict(identity,uuid=str(uuid.uuid4()))
    rewrite(storage.IDENTITY,identity_bad)
    refused('wrong_ext4_uuid_no_reformat',storage.image_identity)
    rewrite(storage.IDENTITY,identity)
    if image_hash()!=digest:raise AssertionError('UUID refusal rewrote image')
    original=storage.IMAGE.with_name('retained.ext4')
    storage.IMAGE.rename(original);storage.IMAGE.symlink_to(original)
    refused('symlink_image_refused',storage.image_identity)
    storage.IMAGE.unlink();original.rename(storage.IMAGE)
    storage.ensure_mounted()
    if storage.IMAGE.stat().st_size!=storage.SIZE or storage.IMAGE.stat().st_blocks*512<storage.SIZE:raise AssertionError('Sparse/incorrect image')
    passed('exact_mount_and_loop_backing_identity')
    marker=storage.MOUNT/'grafana/retained-fixture'
    marker.write_text('retained fixture bytes')
    snapshot=storage.private_file(storage.ATTESTATION)
    refused('expired_mount_attestation',lambda:storage.current_attestation(snapshot['expires']+1))
    # Retained restart: no workloads exist in this disposable container.
    run('umount',str(storage.MOUNT))
    refused('missing_mount_closes_attestation',storage.attest)
    refused('ambiguous_stale_mount_state_refused',storage.ensure_mounted)
    if list(storage.MOUNT.iterdir()):raise AssertionError('Unmounted fallback directories exist')
    storage.STATE.unlink();storage.ATTESTATION.unlink()
    storage.ensure_mounted()
    if marker.read_text()!='retained fixture bytes':raise AssertionError('Retained bytes lost')
    passed('retained_mount_restart_without_format')
    # The control-plane operations are explicit doubles here; actual native
    # unmount/busy/identity/data retention operations below are not mocked.
    events=[]
    cluster=SimpleNamespace(close_monitoring_templates=lambda:events.append('templates-closed'),
        revoke_monitoring=lambda:events.append('permits-withdrawn'),
        scale=lambda name,replicas:events.append(('scale',name,replicas)))
    close=lambda operation:events.append(('durable-retirement',operation))
    refused('unconfirmed_quiescence_does_not_unmount',lambda:detach('fixture-retirement',cluster,close,is_quiet=lambda _:False,timeout=0))
    (storage.PARENT/'core-write-during-retirement-failure').write_text('core independent')
    passed('core_parent_write_independent_of_retirement_failure')
    busy=subprocess.Popen(['sleep','60'],cwd=storage.MOUNT)
    try:
        refused('busy_unmount_fails_closed_without_force',lambda:detach('fixture-retirement',cluster,close,is_quiet=lambda _:True))
        if not storage.mounted(storage.MOUNT):raise AssertionError('Busy mount detached')
        refused('retirement_closes_attestation',storage.attest)
        refused('retirement_closes_remount',storage.ensure_mounted)
        if not storage.RETIRING.exists():raise AssertionError('Uncertain retirement marker lost')
    finally:
        busy.terminate();busy.wait(timeout=5)
    result=detach('fixture-retirement',cluster,close,is_quiet=lambda _:True)
    if result['status']!='retired-unmounted' or storage.mounted(storage.MOUNT):raise AssertionError('Detach failed')
    if storage.STATE.exists() or storage.RETIRING.exists():raise AssertionError('Ephemeral state not cleared')
    if events[0]!=('durable-retirement','fixture-retirement'):raise AssertionError('Authority was not closed first')
    passed('coordinated_normal_unmount_retains_filesystem')
    storage.ensure_mounted()
    if marker.read_text()!='retained fixture bytes':raise AssertionError('Retirement lost retained data')
    passed('retirement_remount_preserves_retained_bytes_without_format')
    saved=storage.private_file(storage.STATE)
    run('umount',str(storage.MOUNT))
    run('mount','--bind',str(storage.PARENT),str(storage.MOUNT))
    refused('parent_bind_mount_fallback_refused',storage.verify_mount)
    run('umount',str(storage.MOUNT))
    storage.STATE.unlink();storage.ATTESTATION.unlink()
    # A different real filesystem with the same UUID is still the wrong backing file.
    other=fixture/'other.ext4'
    with other.open('xb') as file:os.posix_fallocate(file.fileno(),0,64*1024**2)
    run('mkfs.ext4','-q','-F','-m','0','-U',identity['uuid'],str(other))
    run('mount','-t','ext4','-o','loop,nodev,nosuid',str(other),str(storage.MOUNT))
    rewrite(storage.STATE,state_for_mount())
    refused('wrong_loop_backing_with_matching_uuid',storage.verify_mount)
    run('umount',str(storage.MOUNT));storage.STATE.unlink()
    storage.ensure_mounted()
    # A real ext4 ENOSPC, with a separate successful parent application write.
    before=storage.IMAGE.stat().st_size
    bytes_written=0
    try:
        with (storage.MOUNT/'victorialogs/pressure').open('wb',buffering=0) as file:
            block=b'X'*(1024*1024)
            while True:bytes_written+=file.write(block)
    except OSError as error:
        if error.errno!=28:raise
    else:raise AssertionError('Expected native ENOSPC')
    if storage.IMAGE.stat().st_size!=before or before!=storage.SIZE:raise AssertionError('Image grew')
    application=storage.PARENT/'application-write-after-enospc'
    application.write_bytes(b'A'*1024*1024)
    if application.stat().st_size!=1024*1024:raise AssertionError('Application write failed')
    if storage.free_bytes()<storage.RESERVE:raise AssertionError('Parent reserve lost')
    passed('native_ext4_enospc_hard_4gib_boundary')
    passed('application_file_write_survives_telemetry_enospc')
    # Release fixture pressure, then remove telemetry mount and retain independent parent writes.
    (storage.MOUNT/'victorialogs/pressure').unlink()
    run('sync')
    run('umount',str(storage.MOUNT))
    (storage.PARENT/'application-write-without-telemetry').write_text('core storage independent')
    if list(storage.MOUNT.iterdir()):raise AssertionError('Parent/OS fallback appeared')
    passed('application_write_survives_missing_telemetry_mount')
    passed('no_parent_or_local_path_fallback')
    results.update(scope='native disposable ext4/loop filesystem; no application or Kubernetes liveness claim',image_bytes=storage.SIZE,parent_bytes=16*1024**3,pressure_bytes=bytes_written,parent_free_after=storage.free_bytes(),duration_seconds=time.time()-started,tool_python=sys.version,tool_kernel=run('uname','-r'),image_uuid=identity['uuid'])
    Path('/evidence/storage-result.json').write_text(json.dumps(results,indent=2)+'\n')
except subprocess.CalledProcessError as error:
    print("Native command diagnostic:",error.stderr,flush=True)
    raise
finally:
    if storage.mounted(storage.MOUNT):subprocess.run(['umount',str(storage.MOUNT)],check=False)
    if storage.mounted(storage.PARENT):subprocess.run(['umount',str(storage.PARENT)],check=False)
