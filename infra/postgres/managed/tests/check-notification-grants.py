"""Explicit local software test: python3 infra/postgres/managed/tests/check-notification-grants.py.

Reuses check-fence's isolated PostgreSQL pattern and cached Goose binary. Creates
only a fresh network=none/tmpfs fixture, with no ports, retained data, credentials,
Azure access, pulls or builds. No enrollment/permission flags are synthesized.
"""

import contextlib
from pathlib import Path
import runpy
import subprocess
import tempfile
import sys
import time

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[3]
sys.dont_write_bytecode = True
run = runpy.run_path(str(HERE / 'check-fence.py'))['run']
PG = 'postgres:15.6-alpine@sha256:8a8d55343d6fc456cb183453e3094ff140b984157b36b48f817dd581654f2aec'
BASE = ('goose_db_version,event_receipts,effect_receipts,recipient_state,inbox_items,'
        'channel_deliveries,reminder_fact_aliases,delivery_attempts,attempt_evidence,'
        'digest_batches,digest_recipients,transport_dispositions').split(',')
COORDINATION = ('event_conflict_incidents,event_conflict_recoveries,digest_run_state,'
                'digest_requests,digest_rpc_operations,digest_directory_members,digest_effect_attempts').split(',')


def main():
    with tempfile.TemporaryDirectory() as temp, contextlib.ExitStack() as cleanup:
        # Use cached tools only; never execute an old image's migrations or grant SQL.
        donor = run('docker', 'create', '--pull=never', 'astra-m013-migrator:offline')
        try:
            run('docker', 'cp', donor + ':/usr/local/bin/goose', temp)
        finally:
            run('docker', 'rm', donor)
        container = run('docker', 'run', '-d', '--rm', '--pull=never', '--network=none',
                        '--cpus=1', '--memory=512m', '--tmpfs', '/var/lib/postgresql/data',
                        '-e', 'POSTGRES_HOST_AUTH_METHOD=trust',
                        '-v', f'{ROOT}/services/notification/migrations:/migrations:ro', PG)
        cleanup.callback(run, 'docker', 'stop', container)
        base = ['docker', 'exec', '-i', container]

        def sql(statement, *, success=True, state='42501', message='Notification guard is not owner-private'):
            args = [*base, 'psql', '-XqAt', '-v', 'ON_ERROR_STOP=1', '-v', 'VERBOSITY=verbose',
                    '-U', 'postgres', '-d', 'notification_db']
            if success:
                return run(*args, data=statement)
            result = subprocess.run(args, input=statement, capture_output=True, text=True, timeout=15)
            if result.returncode == 0 or f'ERROR:  {state}:' not in result.stderr:
                raise AssertionError('expected SQLSTATE ' + state + ': ' + result.stderr[-1000:])
            if state == 'P0001' and message not in result.stderr:
                raise AssertionError('reconciliation failed for an unrelated reason')

        def check(statement):
            if sql(statement) != 't':
                raise AssertionError(statement)

        def reconcile():
            sql('\\set owner notification_owner\n\\set runtime notification_runtime\n'
                + (ROOT / 'infra/postgres/managed/owner.sql').read_text()
                + '\nSELECT astra_control.allow_runtime();')

        for _ in range(100):
            if subprocess.run([*base, 'pg_isready', '-h', '127.0.0.1'], capture_output=True).returncode == 0:
                break
            time.sleep(.15)
        else:
            raise RuntimeError('local PostgreSQL did not become ready')
        run(*base, 'psql', '-XqAt', '-v', 'ON_ERROR_STOP=1', '-U', 'postgres', '-d', 'postgres',
            data='CREATE DATABASE notification_db;')
        sql('''CREATE ROLE notification_owner NOLOGIN;
CREATE ROLE notification_runtime NOLOGIN;
CREATE ROLE notification_service NOLOGIN INHERIT;
CREATE ROLE astra_fencer NOLOGIN;
CREATE ROLE grant_drift NOLOGIN;
GRANT notification_runtime TO notification_service;
REVOKE ALL ON DATABASE notification_db FROM PUBLIC;
GRANT CONNECT ON DATABASE notification_db TO notification_runtime,notification_owner;
ALTER SCHEMA public OWNER TO notification_owner;''')
        run('docker', 'cp', str(Path(temp) / 'goose'), container + ':/goose')
        if run(*base, '/goose', '-version') != 'goose version: v3.30.0':
            raise AssertionError('cached Goose is not v3.30.0')
        for version in (3, 4):
            run('docker', 'exec', '-e', 'PGOPTIONS=-c role=notification_owner', container,
                '/goose', '-dir', '/migrations', 'postgres',
                'host=/var/run/postgresql user=postgres dbname=notification_db sslmode=disable',
                'up-to', str(version))
            guards = ['notification_effect_target_guards']
            if version == 4:
                guards.append('notification_position_guards')
            # An unreviewed relation must not become readable on reconciliation.
            sql('CREATE TABLE IF NOT EXISTS public.unreviewed_private (id integer);')
            for iteration in range(3):
                # Poison both ACL layers; table REVOKE alone leaves column grants.
                for guard in guards:
                    cols = sql(f"SELECT string_agg(quote_ident(attname),',') FROM pg_attribute WHERE attrelid='public.{guard}'::regclass AND attnum>0 AND NOT attisdropped")
                    sql(f'GRANT ALL ON public.{guard} TO notification_runtime,PUBLIC; '
                        f'GRANT ALL ({cols}) ON public.{guard} TO notification_runtime,PUBLIC;')
                sql('GRANT EXECUTE ON FUNCTION public.notification_serialize_effect_targets(),'
                    'public.notification_recheck_effect_target() TO notification_runtime,PUBLIC;')
                if version == 4:
                    sql('GRANT EXECUTE ON FUNCTION public.notification_lock_position(text,integer,bigint) TO PUBLIC;')
                reconcile()
                for guard in guards:
                    check(f"""SELECT NOT EXISTS (
 SELECT FROM pg_class c CROSS JOIN LATERAL aclexplode(c.relacl) a
 WHERE c.oid='public.{guard}'::regclass AND a.grantee<>c.relowner)
 AND NOT EXISTS (SELECT FROM pg_attribute col JOIN pg_class c ON c.oid=col.attrelid
 CROSS JOIN LATERAL aclexplode(col.attacl) a
 WHERE c.oid='public.{guard}'::regclass AND a.grantee<>c.relowner)""")
                    for role in ('notification_runtime', 'notification_service'):
                        check(f"SELECT NOT has_table_privilege('{role}','public.{guard}','SELECT,INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER') AND NOT has_any_column_privilege('{role}','public.{guard}','SELECT,INSERT,UPDATE,REFERENCES')")
                        sql(f'SET ROLE {role}; SELECT * FROM public.{guard}', success=False)
                        sql(f'SET ROLE {role}; DELETE FROM public.{guard}', success=False)
                for table in BASE + (COORDINATION if version == 4 else []):
                    check(f"SELECT has_table_privilege('notification_service','public.{table}','SELECT')")
                check("SELECT NOT has_table_privilege('notification_runtime','public.unreviewed_private','SELECT')")
                for helper in ('notification_serialize_effect_targets()', 'notification_recheck_effect_target()'):
                    check(f"SELECT NOT has_function_privilege('notification_service','public.{helper}','EXECUTE')")
                # Positive runtime DML and negative ledger/mutation probes use actual identities.
                sql('SET ROLE notification_service; SELECT * FROM public.inbox_items; UPDATE public.inbox_items SET read_at=now() WHERE false;')
                sql('SET ROLE notification_service; DELETE FROM public.goose_db_version', success=False)
                sql('SET ROLE notification_service; UPDATE public.inbox_items SET effect_key=effect_key WHERE false', success=False)
                if version == 4:
                    sql("SET ROLE notification_service; SELECT public.notification_lock_position('grant-test',0,1);")
                    check("SELECT count(*)=1 FROM public.notification_position_guards WHERE topic='grant-test'")
                    sql('SET ROLE notification_service; INSERT INTO public.event_conflict_recoveries DEFAULT VALUES', success=False)
                    check("SELECT NOT EXISTS(SELECT FROM pg_proc p CROSS JOIN LATERAL aclexplode(p.proacl) a WHERE p.oid='public.notification_lock_position(text,integer,bigint)'::regprocedure AND a.grantee<>p.proowner AND (a.grantee<>'notification_runtime'::regrole OR a.is_grantable))")
            # Refuse authority reachable through SET ROLE, even with NOINHERIT.
            sql('ALTER ROLE notification_runtime NOINHERIT')
            for membership in ('GRANT pg_read_all_data TO notification_runtime',
                               'GRANT notification_owner TO notification_service',
                               'GRANT grant_drift TO notification_runtime'):
                if 'grant_drift' in membership:
                    sql('GRANT SELECT(target_id) ON public.notification_effect_target_guards TO grant_drift')
                sql('BEGIN; ' + membership + '; SELECT astra_control.allow_runtime(); COMMIT;',
                    success=False, state='P0001')
                # Failed SQL is not an accepted reconciliation; transaction exit rolls it back.
                check("SELECT NOT pg_has_role('notification_runtime','pg_read_all_data','MEMBER') AND NOT pg_has_role('notification_service','notification_owner','MEMBER')")
                if 'grant_drift' in membership:
                    sql('REVOKE SELECT(target_id) ON public.notification_effect_target_guards FROM grant_drift')
            sql('ALTER ROLE notification_runtime INHERIT')
            for helper in (['notification_serialize_effect_targets()'] +
                           (['notification_lock_position(text,integer,bigint)'] if version == 4 else [])):
                sql('BEGIN; GRANT EXECUTE ON FUNCTION public.' + helper +
                    ' TO grant_drift; SELECT astra_control.allow_runtime(); COMMIT;',
                    success=False, state='P0001', message='Notification guard function privileges exceed scope')
            reconcile()
            print(f'PASS schema {version}: repeated owner.sql reconciliation, exact read allowlist, private table/column ACLs, PUBLIC cleanup, inherited rejection, runtime DML and approved EXECUTE')
    print('PASS isolated fixture stopped; no retained database accessed')


if __name__ == '__main__':
    main()
