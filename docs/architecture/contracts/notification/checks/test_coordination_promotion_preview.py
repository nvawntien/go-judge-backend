"""Offline source-promotion rehearsal only: no Go, PostgreSQL, Docker or patch application."""
import importlib.util,json,subprocess,sys,tempfile,unittest
from pathlib import Path
from unittest import mock
from repository import ROOT
spec=importlib.util.spec_from_file_location('coordination_promotion',ROOT/'scripts/notification/prepare-coordination-promotion.py')
tool=importlib.util.module_from_spec(spec);spec.loader.exec_module(tool)

def synthetic_source():
 # Deliberately synthetic text for transformation tests, NOT runtime/approval evidence.
 grants='GRANT EXECUTE ON FUNCTION notification_lock_position(text,integer,bigint) TO :"runtime";\n'
 for op,names in [('SELECT',tool.READ),('INSERT',tool.INSERT)]:grants+='GRANT '+op+' ON '+','.join(sorted(names))+' TO :"runtime";\n'
 for table,cols in tool.COLUMNS.items():grants+='GRANT UPDATE('+','.join(cols)+') ON '+table+' TO :"runtime";\n'
 schema="package postgres\nconst SchemaVersion = 2\nvar policy = `AND NOT has_table_privilege(current_user,'public.goose_db_version','DELETE')\n a.privilege_type='SELECT' OR (a.privilege_type='INSERT' AND c.relname IN("+tool.quoted(tool.BASE)+"))\n ('recipient_state','version'),('inbox_items','read_at'),('transport_dispositions','category')`\n"
 return {tool.SQL:('\n'.join('CREATE TABLE '+n+' ();' for n in sorted(tool.READ|{'notification_position_guards'}))).encode(),tool.GRANTS:grants.encode(),tool.CATALOG:b'-- synthetic catalog query, no fingerprint\n',
 tool.PACKAGE+'schema.go':schema.encode(),tool.PACKAGE+'managed_test.go':b'"wrong_version", "owner"\n"notification_service", 2\ncase "owner":\n',
 'scripts/notification/fixture-roles.sql':b'GRANT SELECT ON ALL TABLES IN SCHEMA public TO notification_app;\n',**{tool.PACKAGE+n:b'// synthetic unchanged helper\n' for n in ['digest_candidate.go','conflict_candidate.go','digest_candidate_test.go']}}

class CoordinationPromotionPreview(unittest.TestCase):
 def test_preview_never_claims_promotion_or_fingerprint(self):
  source=synthetic_source();exports,patch,manifest=tool.build(source)
  self.assertEqual(len(exports),8);self.assertEqual(manifest['public_tables_excluding_goose'],19)
  self.assertFalse(manifest['candidate_sql_acceptance']);self.assertFalse(manifest['promotion_authorized']);self.assertFalse(manifest['applied_to_repository'])
  self.assertIsNone(manifest['schema3_catalog_fingerprint']);self.assertEqual(manifest['source'],tool.SOURCE)
  self.assertEqual(exports['services/notification/migrations/00003_digest_coordination.sql'],source[tool.SQL])
  self.assertIn('const SchemaVersion = 3',exports[tool.PACKAGE+'schema.go'].decode())
  self.assertIn('case "schema2":',exports[tool.PACKAGE+'managed_test.go'].decode())
  self.assertIn('--- /dev/null',patch);self.assertNotIn('infra/postgres/managed/owner.sql',exports)
  self.assertIn('42501',exports[tool.PACKAGE+'schema3_coordination_live_test.go'].decode())
  self.assertEqual(source,synthetic_source()) # Pure transformation did not alter even input fixtures.
 def test_exact_helper_exports_and_deterministic_output(self):
  source=synthetic_source();first=tool.build(source);second=tool.build(source)
  self.assertEqual(first,second)
  for name in ['digest_candidate.go','conflict_candidate.go','digest_candidate_test.go']:self.assertEqual(first[0][tool.PACKAGE+name],source[tool.PACKAGE+name])
 def test_runtime_has_precise_column_updates_not_recovery_inserts(self):
  exports,_,_=tool.build(synthetic_source());schema=exports[tool.PACKAGE+'schema.go'].decode();roles=exports['scripts/notification/fixture-roles.sql'].decode()
  self.assertIn("('digest_requests','observed_at_submicro')",schema)
  self.assertIn("'public.event_conflict_recoveries','INSERT,UPDATE,DELETE'",schema)
  self.assertIn("'public.notification_position_guards','INSERT,UPDATE,DELETE'",schema)
  self.assertIn('notification_app',roles);self.assertNotIn(':"runtime"',roles)
  self.assertNotIn('SELECT ON ALL TABLES',roles)
  insert=roles.split('GRANT INSERT ON ')[1].split(' TO ')[0].split(',')
  self.assertNotIn('event_conflict_recoveries',insert)
 def test_operator_grant_or_grant_option_is_rejected(self):
  for addition in ['GRANT INSERT ON event_conflict_recoveries TO :"runtime";','GRANT SELECT ON digest_requests TO :"runtime" WITH GRANT OPTION;']:
   source=synthetic_source();source[tool.GRANTS]+=addition.encode()
   with self.assertRaisesRegex(ValueError,'authority leaked'):tool.build(source)
 def test_missing_precision_grant_and_unexpected_relation_are_rejected(self):
  for path,old,new in [(tool.GRANTS,b'observed_at_submicro,',b''),(tool.GRANTS,b'GRANT SELECT ON ',b'GRANT SELECT ON unexpected,'),(tool.SQL,b'CREATE TABLE ',b'CREATE TABLE unexpected ();\nCREATE TABLE ')]:
   source=synthetic_source();source[path]=source[path].replace(old,new,1)
   with self.assertRaises(ValueError):tool.build(source)
 def test_changed_baseline_schema_is_not_silently_overwritten(self):
  source=synthetic_source();source[tool.PACKAGE+'schema.go']=source[tool.PACKAGE+'schema.go'].replace(b'SchemaVersion = 2',b'SchemaVersion = 99')
  with self.assertRaisesRegex(ValueError,'source shape differs'):tool.build(source)
 def test_pinned_loader_rejects_changed_candidate_bytes(self):
  with mock.patch.object(tool.subprocess,'check_output',return_value=b'wrong candidate bytes'):
   with self.assertRaisesRegex(ValueError,'pinned candidate input differs'):tool.load(ROOT)
 def test_output_in_any_worktree_and_existing_artifact_are_refused(self):
  forbidden=ROOT/'promotion-preview-must-not-exist'
  result=subprocess.run([sys.executable,str(ROOT/'scripts/notification/prepare-coordination-promotion.py'),'--output',str(forbidden)],cwd=ROOT,capture_output=True,text=True,timeout=5)
  self.assertNotEqual(result.returncode,0);self.assertIn('every registered worktree',result.stderr);self.assertFalse(forbidden.exists())
  with tempfile.TemporaryDirectory() as folder:
   result=subprocess.run([sys.executable,str(ROOT/'scripts/notification/prepare-coordination-promotion.py'),'--output',folder],cwd=ROOT,capture_output=True,text=True,timeout=5)
   self.assertNotEqual(result.returncode,0);self.assertIn('output exists',result.stderr)
