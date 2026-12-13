#!/usr/bin/env python3
"""Optional legacy and operational receipt writer. Ordinary progress uses OpenSpec tasks.md."""
import argparse,fcntl,json,re,subprocess,tempfile
from pathlib import Path
from repository import ROOT,load_repository,location
from lifecycle import need,validate_program
p=argparse.ArgumentParser();p.add_argument('--change',required=True);p.add_argument('--task',required=True);p.add_argument('--receipt',required=True);a=p.parse_args()
model,_=load_repository();child=next(c for c in model['ledger']['children'] if c['change_id']==a.change)
need((child['key']=='realtime' and a.task=='C05') or child['status']=='Implementing','task changes require authorized implementation state')
need(a.task in [t['id'] for t in child['tasks']],'unknown child task')
e=json.loads(Path(a.receipt).read_text());need(e.get('kind')=='task_acceptance' and e.get('task_id')==a.task and e.get('change_id')==a.change,'invalid task receipt identity')
subprocess.run(['git','merge-base','--is-ancestor',e['subject_sha'],'HEAD'],cwd=ROOT,check=True,capture_output=True)
record_path=ROOT/child['task_evidence_path'];task_path=location(ROOT/'openspec/changes',a.change)/'tasks.md'
# Serialize legacy writers and restore both paths on validation failure.
with open(Path(tempfile.gettempdir())/('astracode-notification-task-'+a.change+'.lock'),'w') as lock:
 fcntl.flock(lock,fcntl.LOCK_EX)
 original_record=record_path.read_text();original_tasks=task_path.read_text();record=json.loads(original_record)
 need(record['tasks'][a.task]['status']=='pending','task already completed; coordinate corrections')
 ref=child['key']+'.'+a.task+'.'+e['subject_sha'][:12]
 record['evidence'][ref]=e;record['tasks'][a.task]={'status':'complete','evidence':ref}
 text,n=re.subn(r'(?m)^- \[ \]( \d+\.\d+ '+re.escape(a.task)+r'\b)',r'- [x]\1',original_tasks);need(n==1,'task checkbox not unique/pending')
 try:
  record_path.write_text(json.dumps(record,indent=2)+'\n');task_path.write_text(text)
  candidate,_=load_repository();validate_program(candidate)
 except BaseException:
  record_path.write_text(original_record);task_path.write_text(original_tasks);raise
 print('Record together in ONE commit:',record_path.relative_to(ROOT),task_path.relative_to(ROOT))
