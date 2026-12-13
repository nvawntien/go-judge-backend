"""Repository I/O shared by the three small validation commands; no network or runtime actions."""
from pathlib import Path
import hashlib,json,re
import yaml
from lifecycle import need

CONTRACTS=Path(__file__).resolve().parents[1]
ROOT=CONTRACTS.parents[3]
PROGRAM=ROOT/'docs/architecture/notification'
def digest(data):return hashlib.sha256(data).hexdigest()
def read_json(path):return json.loads(path.read_text())
def location(base,change_id):
    active=base/change_id;archived=list((base/'archive').glob('*-'+change_id))
    need(not(active.exists() and archived),'active and archived duplicate: '+change_id)
    if active.exists():return active
    need(len(archived)==1,'missing or ambiguous archive: '+change_id)
    return archived[0]
def rest_path(root,entry):
    return root/entry['canonical_path'] if entry['state']=='published' else location(root/'openspec/changes',entry['owner_change'])/entry['draft_relative_path']
def artifact_path(root,contracts,item,rest_paths):
    if item.startswith('@repo:'):
        relative=item.removeprefix('@repo:')
        need(relative.startswith('proto/') and '..' not in relative.split('/'),'invalid promoted native source')
        return root/relative
    return rest_paths[item[1:]] if item.startswith('@') else contracts/item
def blocks(text):
    return {b.splitlines()[0].strip():('### Requirement: '+b.strip()).strip() for b in re.split(r'^### Requirement: ',text,flags=re.M)[1:]}
def load_repository(root=ROOT):
    contracts=root/'docs/architecture/contracts/notification';program=root/'docs/architecture/notification'
    ledger=read_json(program/'ledger.json');rest=read_json(contracts/'rest-contracts.json');native=read_json(contracts/'contract-sets.json')
    # Retain historical receipts and operational inputs separately from OpenSpec progress.
    for child in ledger['children']:
        path=root/child['task_evidence_path'];record=read_json(path)
        need(record['schema_version']==1 and record['change_id']==child['change_id'],'child task record identity mismatch')
        need(set(record['tasks'])=={t['id'] for t in child['tasks']},'child task record accounting mismatch')
        for ref,e in record['evidence'].items():
            need(ref.startswith(child['key']+'.') and ref not in ledger['evidence'],'task evidence namespace collision')
            need(e.get('change_id')==child['change_id'],'foreign child evidence')
            ledger['evidence'][ref]=e
        if "implementation_base" in record:child["implementation_base"]=record["implementation_base"]
        for task in child['tasks']:
            need('status' not in task and 'evidence' not in task,'duplicate central task status authority')
            task.update(record['tasks'][task['id']])
    paths={k:rest_path(root,v) for k,v in rest['contracts'].items()}
    model={'root':root,'ledger':ledger,'rest':rest,'native':native,'task_states':{},'locations':{},'contract_paths':{k:str(p.relative_to(root)) for k,p in paths.items()},'contract_hashes':{k:digest(p.read_bytes()) for k,p in paths.items()},'native_hashes':{},'generated_sets':{}}
    if (program/"dev-ready.json").exists():model["dev_ready"]=read_json(program/"dev-ready.json")
    candidates=list((root/'openspec/changes').rglob('notification.openapi.yaml'))
    candidates += [p for p in [contracts/'notification.openapi.yaml',root/'docs/architecture/contracts/openapi/notification.yaml'] if p.exists()]
    model['notification_authorities']=[str(p.relative_to(root)) for p in candidates]
    for c in ledger['children']:
        p=location(root/'openspec/changes',c['change_id'])
        tasks=(p/'tasks.md').read_text()
        if p.parent.name=='archive':
            need(not re.search(r'^\s*- \[ \]',tasks,re.M),'archived change has open tasks')
        rows=re.findall(r'^- \[([ xX])\] \d+\.\d+ ([A-Z]\d\d)\b',tasks,re.M)
        need(len(rows)==len({i for _,i in rows}),'duplicate task checkbox')
        need([i for _,i in rows]==[t['id'] for t in c['tasks']],'task order / ledger differs')
        model['task_states'][c['key']]={i:state.lower()=='x' for state,i in rows}
        model['locations'][c['key']]='archived' if p.parent.name=='archive' else 'active'
    for s in native['sets']:
        hashes={};generated=[]
        for item in s['artifacts']:
            p=artifact_path(root,contracts,item,paths)
            hashes[item]=digest(p.read_bytes())
            if p.suffix=='.proto':
                package=re.search(r'option go_package = "go-judge-system/([^;]+);',p.read_text()).group(1)
                generated.extend((root/package).glob(p.stem+'*.go'))
        model['native_hashes'][s['id']]=hashes;model['generated_sets'][s['id']]=bool(generated)
    adr=root/'docs/architecture/adr/0015-notification-moderator-directory.md'
    model['adr_status']=re.search(r'^\| Status \| (\w+) \|',adr.read_text(),re.M).group(1);model['adr_hash']=digest(adr.read_bytes())
    return model,paths

def validate_immutable_sources(root,baseline):
    for group in ['event_files','accepted_adrs']:
        for name,h in baseline[group].items():need(digest((root/name).read_bytes())==h,'immutable accepted source changed: '+name)
    for cap,expected in baseline['canonical_requirements'].items():
        current=blocks((root/'openspec/specs'/cap/'spec.md').read_text())
        for name,h in expected.items():need(name in current and digest(current[name].encode())==h,'accepted canonical requirement changed: '+name)

def validate_sources_and_docs(model):
    root=model['root'];contracts=root/'docs/architecture/contracts/notification';program=root/'docs/architecture/notification'
    baseline=read_json(contracts/'checks/source-baseline.json')
    validate_immutable_sources(root,baseline)
    files={root/'services/notification/README.md'}|set(program.rglob('*.md'))|set(contracts.rglob('*.md'))|{root/'docs/architecture/README.md',root/'docs/architecture/contracts/README.md',root/'docs/architecture/adr/0015-notification-moderator-directory.md'}
    for c in model['ledger']['children']:files.update(location(root/'openspec/changes',c['change_id']).rglob('*.md'))
    def anchors(path):
        result=set();seen={};fence=False
        for line in path.read_text().splitlines():
            if re.match(r'^\s*(```|~~~)',line):fence=not fence;continue
            if fence:continue
            m=re.match(r'^#{1,6}\s+(.+?)\s*#*$',line)
            if not m:continue
            slug=re.sub(r'[^\w -]','',re.sub(r'<[^>]*>','',m[1]).lower()).replace(' ','-');n=seen.get(slug,0);seen[slug]=n+1;result.add(slug+('-'+str(n) if n else ''))
        return result
    links=0
    for p in files:
        for target in re.findall(r'\]\(([^)]+)\)',p.read_text()):
            if '://' in target or target.startswith('mailto:'):continue
            filename,_,fragment=target.partition('#');q=(p.parent/filename).resolve() if filename else p
            need(q.exists(),str(p.relative_to(root))+': missing '+target)
            if fragment and q.is_file() and q.suffix=='.md':need(fragment in anchors(q),'missing anchor '+target)
            links+=1
    return len(files),links

def validate_accounting(model):
    root=model['root'];owned={};scenarios=0
    for child in model['ledger']['children']:
        p=location(root/'openspec/changes',child['change_id']);meta=yaml.safe_load((p/'.openspec.yaml').read_text())
        need(bool(meta.get('skip_specs',False))==child['skip_specs'],'skip_specs mismatch')
        for artifact in ['proposal.md','design.md','tasks.md']:need((p/artifact).is_file(),'missing child artifact: '+artifact)
        for field in ['gate1','gate2','merge','staging','archive','activation']:need(child['lifecycle'].get(field),'missing lifecycle obligation: '+field)
        for task in child['tasks']:need(task.get('owned_files') and task.get('acceptance') and task.get('parent_cards'),'missing task ownership/acceptance/cards')
        ids=[]
        for spec in (p/'specs').rglob('spec.md'):
            for name,body in blocks(spec.read_text()).items():
                rid=re.match(r'(NC-\d\d|NTF-RT\d\d)',name).group(1)
                need(rid not in owned,'duplicate requirement ownership');owned[rid]=child['key'];ids.append(rid)
                need('SHALL' in body and '#### Scenario:' in body and '- **WHEN**' in body and '- **THEN**' in body,'invalid scenario')
                scenarios+=body.count('#### Scenario:')
        need(set(ids)==set(child['requirement_ids']),'delta/ledger ownership mismatch')
        need(not ids if child['skip_specs'] else bool(ids),'delta disposition mismatch')
    # Approved digest-only restart/commit-race correction adds two NC-04 cases;
    # keep exact accounting rather than weakening it to an open-ended minimum.
    need(len(owned)==12 and scenarios==48,'unexpected program behavioral accounting')
    cards=set(model['ledger']['card_ids'])
    need(cards=={f'T{n:02}' for n in range(1,15)},'stable program card inventory changed')
    need(set(re.findall(r'^### (T\d\d)$',(root/'docs/architecture/notification/contributors.md').read_text(),re.M))==cards,'contributor card inventory differs')
    need({ref for c in model['ledger']['children'] for t in c['tasks'] for ref in t['parent_cards']}==cards,'leaf/card mapping differs')
    need(next(c for c in model['ledger']['children'] if c['key']=='foundation')['adapter_gates']==[],'external adapters block unrelated Foundation')
    text=(root/'docs/architecture/notification/program.md').read_text();diagram=re.search(r'```mermaid\n(.*?)```',text,re.S).group(1)
    labels={'F':'foundation','A':'inbox','B':'moderation','C':'realtime','D':'email','E':'reminder','S':'smtp','I':'integration'}
    got={(labels[a],labels[b]) for a,b in re.findall(r'^\s*([FABCDEIS])(?:\[.*?\])?\s*-->\s*([FABCDEIS])',diagram,re.M)}
    need(len(got)==11 and got=={(p,c['key']) for c in model['ledger']['children'] for p in c['prerequisites']},'DAG diagram drift')
    return scenarios


def verify_source_checkpoint(root,source,covered_paths,receipt_paths):
    """A review binds an implementation ancestor. A later receipt commit need not know its own SHA."""
    import subprocess
    need(bool(covered_paths),'review coverage paths missing')
    subprocess.run(['git','merge-base','--is-ancestor',source,'HEAD'],cwd=root,check=True,capture_output=True)
    changed=subprocess.check_output(['git','diff',source,'--name-only','--',*covered_paths],cwd=root,text=True).splitlines()
    need(all(p in receipt_paths for p in changed),'implementation/contract changed after covered source review')


def validate_review_coverage(model):
    # Before merge, later receipt-only commits are permitted; code/contract changes need a new source review.
    for child in model['ledger']['children']:
        if child['status']!='Gate2Approved':continue
        review=model['ledger']['evidence'][child['receipts']['gate2']]
        directory=location(model['root']/'openspec/changes',child['change_id'])
        metadata=['docs/architecture/notification/ledger.json',child['task_evidence_path'],
                  str((directory/'tasks.md').relative_to(model['root'])),str((directory/'progress.md').relative_to(model['root']))]
        # A bounded evidence directory is permitted, not arbitrary architecture or API edits.
        changed=__import__('subprocess').check_output(['git','diff',child['head_sha'],'--name-only'],cwd=model['root'],text=True).splitlines()
        metadata.extend(p for p in changed if p.startswith(str(directory.relative_to(model['root']))+'/evidence/'))
        verify_source_checkpoint(model['root'],child['head_sha'],review.get('covered_paths',[]),metadata)
