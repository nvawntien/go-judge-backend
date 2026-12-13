#!/usr/bin/env python3
"""Independently verify hosted invocation cleanup; never kills or retries work.

The caller supplies the bounded stage and opaque invocation token as CLI args.
Only aggregate counts are retained; source/token/process environments are not logged.
"""
import json,os,re,subprocess,sys,time
from pathlib import Path

if len(sys.argv)!=3:
    raise SystemExit('Invalid cleanup invocation')
stage,token=sys.argv[1:]
source=os.environ.get('SOURCE_SHA','')
all_containers=os.environ.get('CLEANUP_ALL_CONTAINERS','0')
if (not re.fullmatch(r'[a-z][a-z0-9_-]{0,63}',stage)
    or not re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9._-]{0,127}',token)
    or not re.fullmatch(r'[a-f0-9]{40}',source)
    or all_containers not in ('0','1')):
    raise SystemExit('Invalid cleanup invocation')
try:
    temporary=Path(os.environ['RUNNER_TEMP'])
    evidence=Path(os.environ.get('CLEANUP_EVIDENCE_DIR',str(temporary)))
    if (any(c in str(temporary)+str(evidence) for c in '\r\n')
        or not temporary.is_absolute() or not evidence.is_absolute()
        or evidence.resolve()!=evidence.absolute()
        or not evidence.resolve().is_relative_to(temporary.resolve())
        or not evidence.is_dir()):
        raise ValueError()
except (KeyError,OSError,ValueError):
    raise SystemExit('Invalid cleanup evidence destination') from None

command=['docker','--context','default','ps','--all','--quiet']
if all_containers!='1':command+=['--filter','label=astracode.notification.fixture='+source]
raw=subprocess.check_output(command,text=True,timeout=4)
# The marker is inherited by the timed invocation and every compiler/test child,
# even after setsid/reparenting. The scanner itself never inherits it.
marker=('NOTIFICATION_FROZEN_INVOCATION='+sys.argv[2]).encode()
root=Path('/proc');deadline=time.monotonic()+3;processes=0;uncertain=0;seen=set()
entries=list(root.iterdir())
if len(entries)>32768:raise SystemExit('Process inspection bound exceeded')
def identity(entry):
    # comm can contain spaces or parentheses; starttime detects PID reuse.
    fields=(entry/'stat').read_text()[:8192].rsplit(') ',1)[1].split()
    return fields[0],fields[19]
def gone_or_zombie(entry):
    try:
        observed=identity(entry)
        if observed[0]=='Z':seen.add((entry.name,observed[1]));return True
        return False
    except FileNotFoundError:return not entry.exists()
    except (OSError,ValueError,IndexError):return False
for entry in entries:
    if time.monotonic()>deadline:raise SystemExit('Process inspection deadline exceeded')
    if not entry.name.isdigit():continue
    try:
        if entry.stat().st_uid!=os.getuid():continue
        before=identity(entry)
        if before[0]=='Z':seen.add((entry.name,before[1]));continue
        with (entry/'environ').open('rb') as stream:environment=stream.read(2097153)
        if len(environment)>2097152:raise ValueError('Process environment exceeds inspection bound')
        after=identity(entry)
        if before[1]!=after[1]:raise ValueError('Process identity changed during inspection')
        seen.add((entry.name,after[1]))
        if after[0]=='Z':continue
        if marker in environment.split(b'\0'):processes+=1
    except (OSError,ValueError,IndexError):
        # A confirmed exit/zombie is harmless; permission/read/identity uncertainty
        # on any same-UID live process cannot establish complete cleanup.
        if not gone_or_zombie(entry):uncertain+=1
# One bounded second census detects replacement descendants created after
# the first listing, including when their marked parent exited during inspection.
# No retry: a new/reused live same-UID identity makes cleanup unproven.
final_entries=list(root.iterdir());new_identities=0
if len(final_entries)>32768:raise SystemExit('Process inspection bound exceeded')
for entry in final_entries:
    if time.monotonic()>deadline:raise SystemExit('Process inspection deadline exceeded')
    if not entry.name.isdigit():continue
    try:
        if entry.stat().st_uid!=os.getuid():continue
        observed=identity(entry)
        if (entry.name,observed[1]) not in seen:new_identities+=1
    except (OSError,ValueError,IndexError):
        # An uninspected final entry may have spawned an unlisted child
        # before exiting. Its disappearance cannot establish cleanup.
        uncertain+=1
status={'stage':sys.argv[1],'containers':len(raw.split()),'fixture_processes':processes,'process_inspection_uncertain':uncertain,'new_live_identities':new_identities}
print(json.dumps(status));(evidence/('frozen-'+stage+'-cleanup.json')).write_text(json.dumps(status,indent=2)+'\n')
if raw.strip() or processes or uncertain or new_identities:raise SystemExit('Independent process/container cleanup not verified')
