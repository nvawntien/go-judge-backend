#!/usr/bin/env python3
"""Export an UNAPPLIED review patch from the immutable PR104 candidate. No SQL/Go/runtime execution."""
import argparse,difflib,hashlib,json,re,subprocess
from pathlib import Path

SOURCE='14e5a70d5b58c6af477862e8b45e20cccfda35e5'
PACKAGE='services/notification/internal/adapter/outbound/persistence/postgres/'
SQL='openspec/changes/add-moderation-notifications/contracts/00003_digest_coordination.sql'
GRANTS='openspec/changes/add-moderation-notifications/contracts/coordination-runtime-grants.sql'
CATALOG='infra/postgres/managed/notification-catalog.sql'
PINS={
 SQL:'98d359bda089e61317e998cfcb727c548e391190fe61ca34299b2784bbbf6343',
 GRANTS:'6580e03f4de14e26df15dae33eae3299f811908e11ac952ffe3fc44ea5ad1f0d',
 PACKAGE+'digest_candidate.go':'6a164a699f3b31de2e5002ebfdd1383f7f828fd8f25921d685337510ba98fb9c',
 PACKAGE+'conflict_candidate.go':'48d17edeae59e864d0fa056edce98632c5b20e81d33805b8037ea0aa2ece135b',
 PACKAGE+'digest_candidate_test.go':'a45c2e03400427f078b02bdda1395053a817db2dfe1e6cc09f2ab05e58da7401',
 PACKAGE+'schema.go':'1f73cca477342a485cd0dda9e3323662dceb6e699c867730d3953c50c4ded1b0',
 PACKAGE+'managed_test.go':'7872aa0f58b674cd13b55f5f15f26d3c2511f16b3ff26372f886158060b808d6',
 'scripts/notification/fixture-roles.sql':'056b22b66c834e9a50f0fcbf612ab099750c862d316c3acd2b3f0835b7071304',
 CATALOG:'aedd2ea6008e63e2b3d5b5e389a78b5c0d5b72d1a2312649244ef2cab100a34c',
 'services/notification/migrations/00001_initial_schema.sql':'e8129b378aadc48d6f7e960ad646d4e5526033ea14884967b167941337d0ea4a',
 'services/notification/migrations/00002_enforce_authoritative_bindings.sql':'c724c3e7ef0a3df34e23d6f3a5c6ce37cc4b23ba3c7dbf8f062eedbac49d534e',
}
BASE={'event_receipts','effect_receipts','recipient_state','inbox_items','channel_deliveries','reminder_fact_aliases','delivery_attempts','attempt_evidence','digest_batches','digest_recipients','transport_dispositions'}
READ={'event_conflict_recoveries','event_conflict_incidents','digest_run_state','digest_requests','digest_rpc_operations','digest_directory_members','digest_effect_attempts'}
INSERT=READ-{'event_conflict_recoveries'}
COLUMNS={'event_conflict_incidents':['first_seen_at'],'digest_run_state':['generation','run_id'],'digest_requests':['snapshot_id','observed_at','observed_at_submicro','expires_at','frozen_at','problem_count','quiz_count','directory_sealed'],'digest_rpc_operations':['calls','window_started_at','window_calls']}
PROMOTED_ROLE_TEST='''package postgres

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"testing"
	"time"
)

// Future promoted-source acceptance only. invariantPool requires the exact
// disposable source marker/authorization; ordinary unit opt-in skips are not PASS.
func TestCoordinationPromotedRuntimePermissions(t *testing.T) {
	parent, pool := invariantPool(t, false)
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	if SchemaVersion != 3 {
		t.Fatal("promotion schema version differs")
	}
	var version int
	if err := pool.QueryRow(ctx, "SELECT version_id FROM goose_db_version ORDER BY id DESC LIMIT 1").Scan(&version); err != nil || version != 3 {
		t.Fatal("actual promoted Goose version differs")
	}
	for _, query := range []string{
		"INSERT INTO event_conflict_recoveries DEFAULT VALUES",
		"DELETE FROM event_conflict_recoveries WHERE false",
		"UPDATE event_conflict_recoveries SET review_reference=review_reference WHERE false",
		"INSERT INTO notification_position_guards DEFAULT VALUES",
		"DELETE FROM notification_position_guards WHERE false",
		"UPDATE digest_requests SET request_id=request_id WHERE false",
		"DELETE FROM digest_directory_members WHERE false",
		"UPDATE goose_db_version SET version_id=version_id WHERE false",
	} {
		_, err := pool.Exec(ctx, query)
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != "42501" {
			t.Fatal("missing exact runtime privilege rejection")
		}
	}
}
'''
def digest(data):return hashlib.sha256(data).hexdigest()
def once(text,old,new):
 if text.count(old)!=1:raise ValueError('source shape differs; do not overwrite another owner revision')
 return text.replace(old,new,1)
def quoted(names):return ','.join("'"+n+"'" for n in sorted(names))
def load(repo):
 values={}
 for path,h in PINS.items():
  data=subprocess.check_output(['git','show',SOURCE+':'+path],cwd=repo,stderr=subprocess.PIPE)
  if digest(data)!=h:raise ValueError('pinned candidate input differs: '+path)
  values[path]=data
 return values
def build(values):
 """Pure source transformation; unit fixtures exercise rejection, not SQL acceptance."""
 grants=values[GRANTS].decode()
 sql_code='\n'.join(line.split('--',1)[0] for line in grants.splitlines())
 if 'GRANT OPTION' in sql_code.upper() or re.search(r'GRANT\s+(INSERT|UPDATE|DELETE).*ON\s+event_conflict_recoveries',sql_code,re.I):raise ValueError('operator recovery authority leaked to runtime')
 expected={'SELECT':READ,'INSERT':INSERT}
 for operation,names in expected.items():
  match=re.search(r'GRANT '+operation+r' ON ([^;]+) TO',grants)
  if not match or set(match[1].split(','))!=names:raise ValueError('candidate runtime grant inventory differs')
 actual={table:cols.split(',') for cols,table in re.findall(r'GRANT UPDATE\(([^)]+)\) ON (\w+) TO',grants)}
 if actual!=COLUMNS:raise ValueError('candidate column grants differ')
 schema=values[PACKAGE+'schema.go'].decode()
 schema=once(schema,'const SchemaVersion = 2','const SchemaVersion = 3')
 schema=once(schema,"AND NOT has_table_privilege(current_user,'public.goose_db_version','DELETE')", "AND NOT has_table_privilege(current_user,'public.goose_db_version','DELETE')\n AND NOT has_table_privilege(current_user,'public.event_conflict_recoveries','INSERT,UPDATE,DELETE')\n AND NOT has_table_privilege(current_user,'public.notification_position_guards','INSERT,UPDATE,DELETE')\n AND has_function_privilege(current_user,'public.notification_lock_position(text,integer,bigint)','EXECUTE')")
 schema=once(schema,"a.privilege_type='SELECT'", "(a.privilege_type='SELECT' AND c.relname IN("+quoted(BASE|READ|{'goose_db_version'})+"))")
 pattern=r"\(a\.privilege_type='INSERT' AND c\.relname IN\(([^)]+)\)\)"
 match=re.search(pattern,schema)
 if not match or set(re.findall(r"'([^']+)'",match[1]))!=BASE:raise ValueError('base INSERT allowlist differs')
 schema=once(schema,match[0],"(a.privilege_type='INSERT' AND c.relname IN("+quoted(BASE|INSERT)+"))")
 old="('recipient_state','version'),('inbox_items','read_at'),('transport_dispositions','category')"
 extra=','.join("('"+table+"','"+col+"')" for table in sorted(COLUMNS) for col in COLUMNS[table])
 schema=once(schema,old,old+','+extra)
 tests=values[PACKAGE+'managed_test.go'].decode()
 tests=once(tests,'"wrong_version", "owner"','"wrong_version", "schema2", "owner"')
 tests=once(tests,'"notification_service", 2','"notification_service", 3')
 tests=once(tests,'case "owner":','case "schema2":\n\t\t\t\tversion = 2\n\t\t\tcase "owner":')
 exports={PACKAGE+'schema.go':schema.encode(),PACKAGE+'managed_test.go':tests.encode(),
 'services/notification/migrations/00003_digest_coordination.sql':values[SQL],
 'scripts/notification/fixture-roles.sql':(once(values['scripts/notification/fixture-roles.sql'].decode(),
 'GRANT SELECT ON ALL TABLES IN SCHEMA public TO notification_app;',
 'GRANT SELECT ON '+','.join(sorted(BASE|READ|{'goose_db_version'}))+' TO notification_app;')+'\n'+grants.replace(':"runtime"','notification_app')).encode()}
 for name in ['digest_candidate.go','conflict_candidate.go','digest_candidate_test.go']:exports[PACKAGE+name]=values[PACKAGE+name]
 exports[PACKAGE+'schema3_coordination_live_test.go']=PROMOTED_ROLE_TEST.encode()
 patch=''
 for path,data in sorted(exports.items()):
  before=values.get(path,b'')
  patch+=''.join(difflib.unified_diff(before.decode().splitlines(True),data.decode().splitlines(True),fromfile='a/'+path if before else '/dev/null',tofile='b/'+path))
 tables=re.findall(r'^CREATE TABLE (\w+)',values[SQL].decode(),re.M)
 if set(tables)!=READ|{'notification_position_guards'}:raise ValueError('coordination relation inventory differs')
 return exports,patch,{
  'source':SOURCE,'artifact_kind':'UNAPPLIED promotion review source; NOT authorization/readiness',
  'exports':{p:digest(v) for p,v in sorted(exports.items())},'public_tables_excluding_goose':len(BASE)+len(tables),
  'schema_before':2,'schema_after_in_unapplied_patch':3,'input_sha256':{p:digest(v) for p,v in sorted(values.items())},
  'frozen_migrations':{p:digest(v) for p,v in values.items() if p.startswith('services/notification/migrations/')},
  'candidate_sql_acceptance':False,'promotion_authorized':False,'applied_to_repository':False,
  'schema3_catalog_fingerprint':None,'catalog_query_sha256':digest(values[CATALOG]),
  'deferred_platform_surfaces':{
   'infra/postgres/managed/owner.sql':'exact managed grants including submicro, no recovery INSERT; Platform review required',
   'infra/postgres/managed/package-prefixes.sh':'generate real0..3 catalogs/prefixes under authorized fixture; never invent fingerprints',
   'infra/postgres/migrations.Dockerfile':'review actual package and source-specific image/catalog evidence',
   'infra/postgres/managed/coordinator.py':'preserve serialized writer fencing and genuine schema3 target/prefix observations',
   'infra/azure/lifecycle/notification_smoke.py':'actual new schema/catalog/no-effects/rollback acceptance, not old schema2 receipt reuse'},
  'remaining_acceptance':['five exact14e5 candidate groups + independent cleanup','separate promotion authorization','promoted Goose/schema/ACL/role and legacy-schema rejection tests','actual managed catalog/prefix/image verification','owner-reviewed consumer mapping/adoption and real producer/server integration'],
 }
def main():
 parser=argparse.ArgumentParser(description=__doc__);parser.add_argument('--repo',type=Path,default=Path(__file__).resolve().parents[2]);parser.add_argument('--output',required=True,type=Path);args=parser.parse_args()
 repo=args.repo.resolve();out=args.output.resolve()
 worktrees=subprocess.check_output(['git','worktree','list','--porcelain'],cwd=repo,text=True)
 roots=[repo,*[Path(line[9:]).resolve() for line in worktrees.splitlines() if line.startswith('worktree ')]]
 if any(out.is_relative_to(root) for root in roots):raise SystemExit('output must be outside every registered worktree; no promotion')
 if out.exists():raise SystemExit('output exists; do not overwrite a previous review artifact')
 values=load(repo);exports,patch,manifest=build(values)
 out.mkdir(parents=True)
 for path,data in exports.items():target=out/'files'/path;target.parent.mkdir(parents=True,exist_ok=True);target.write_bytes(data)
 (out/'promotion.patch').write_text(patch);(out/'catalog-input.sql').write_bytes(values[CATALOG])
 (out/'manifest.json').write_text(json.dumps(manifest,indent=2,sort_keys=True)+'\n')
 print('UNAPPLIED source review artifact:',out,'; no SQL, Go, checkout, migration or Platform file modified')
if __name__=='__main__':main()
