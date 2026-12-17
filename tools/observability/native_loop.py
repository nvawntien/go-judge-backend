"""Expose a dynamic loop device in a disposable container's private /dev only."""
import fcntl,os,stat,subprocess
from pathlib import Path

def prepare(command):
    if not command or command[0]!='mount' or not any('loop' in str(v).split(',') for v in command):return
    if os.geteuid()!=0 or not Path('/.dockerenv').exists():raise ValueError('disposable root only')
    # Never operate on a host /dev or a bind-mounted view of it.
    kind=subprocess.check_output(['findmnt','-n','-o','FSTYPE','-T','/dev'],text=True).strip()
    if kind!='tmpfs':raise ValueError('private Docker /dev tmpfs required')
    with open('/dev/loop-control','rb') as control:minor=fcntl.ioctl(control.fileno(),0x4C82)
    if not 0<=minor<1048576:raise ValueError('invalid loop device number')
    path=Path('/dev/loop'+str(minor))
    if path.is_symlink():raise ValueError('loop device symlink refused')
    if not path.exists():os.mknod(path,stat.S_IFBLK|0o600,os.makedev(7,minor))
    info=path.stat()
    if not stat.S_ISBLK(info.st_mode) or info.st_rdev!=os.makedev(7,minor):raise ValueError('private loop device differs')

def install(storage):
    original=storage.command
    def command(*args):prepare(args);return original(*args)
    storage.command=command
