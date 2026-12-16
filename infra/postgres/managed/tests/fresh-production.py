"""Run only inside the disposable, networkless migration-image rehearsal."""
from datetime import datetime, timedelta, timezone
import os
from pathlib import Path
import runpy
import secrets
import subprocess
import uuid

from coordinator import GateError, password_verifier, reconcile
import release_profile

job = runpy.run_path('/platform/gitops-migrate.py')
root = Path('/migrations')
files = {name: sha for sha, name in (row.split() for row in (root/'sha256sums').read_text().splitlines())}
owners = release_profile.owners(14)
versions = {key: int((root/(key+'.version')).read_text()) for key in owners}


def sql(statement, db='postgres'):
    return subprocess.run(['psql', '-XqAtv', 'ON_ERROR_STOP=1', '-h', '/tmp', '-d', db],
                          input=statement, text=True, check=True, stdout=subprocess.PIPE).stdout.strip()


cluster = sql('SELECT system_identifier FROM pg_control_system()')
prefix = '\\set expected_system_id ' + cluster + '\n'
for name in ('bootstrap', 'notification-bootstrap', 'contest-bootstrap', 'learning-bootstrap',
             'discussion-bootstrap', 'analytics-bootstrap'):
    sql(prefix+'\\i /managed/'+name+'.sql\n')
password = secrets.token_hex(32)
sql(prefix+"\\set verifier '"+password_verifier(password)+"'\n\\i /managed/fencer-login.sql\n")
service = Path('/tmp/services')
service.write_text(''.join(f'[astra_fence_{owner}]\nhost=postgres.astracode-app.svc\n'
                           f'dbname={owner}_db\nuser=astra_fence_service\npassword={password}\n'
                           'sslmode=verify-full\nsslrootcert=/run/astra/pg-ca/ca.crt\n' for owner in owners))
service.chmod(0o600)
os.environ['PGSERVICEFILE'] = str(service)
deadline = datetime.now(timezone.utc)+timedelta(minutes=4)
operation = dict(id=str(uuid.uuid4()), action='bootstrap', slot='s1', contract_version=14,
                 deadline=deadline.isoformat(), system_id=cluster, migration_files=files,
                 target_versions=versions, rollback_versions=versions, recovery_point='isolated-empty')


def empty(changed, before, targets):
    assert set(changed) == set(owners) and not any(before.values())


def interrupt(attempt, passwords, renew):
    job['run_goose'](attempt, passwords, renew)
    raise InterruptedError("simulate coordinator loss between Goose exit and finish")


interrupted = os.environ.get("TEST_INTERRUPTION") == "1"
if interrupted:
    try:
        reconcile(operation, root, interrupt, lambda: deadline, owners=owners, before_migrate=empty)
    except InterruptedError:
        pass
    else:
        raise AssertionError("expected retained operation")
    prior = operation["id"]
    for owner in owners:
        assert sql('SELECT operation FROM astra_control.migration_fence', owner+'_db') == prior
    operation.update(action="recover", reconcile_attempt=prior, prior_job_exit_verified=True)
else:
    assert reconcile(operation, root, job['run_goose'], lambda: deadline,
                     owners=owners, before_migrate=empty) == versions
print('fresh', versions, flush=True)


def unexpected(*args):
    raise AssertionError('reconciliation tried to acquire a writer')


if not interrupted:
    operation.update(action='deploy')
for scope in ('core', 'notification', 'learning', 'contest', 'discussion', 'analytics'):
    group = job['migration_owners'](scope, 14)
    operation.update(id=str(uuid.uuid4()), observed_versions={o: versions[o] for o in group})
    if interrupted:
        try:
            reconcile(dict(operation, action="deploy", reconcile_attempt=None), root,
                      unexpected, lambda: deadline, owners=group, before_migrate=unexpected)
        except GateError:
            pass
        else:
            raise AssertionError("retained fence permitted an ordinary retry")
    assert reconcile(operation, root, unexpected, lambda: deadline, owners=group,
                     before_migrate=unexpected) == {o: versions[o] for o in group}
for owner in owners:
    db = owner+'_db'
    assert sql("SELECT count(*) FROM astra_control.migration_fence", db) == "0"
    assert sql(f"SELECT has_table_privilege('{owner}_runtime','goose_db_version','INSERT,UPDATE,DELETE')", db) == "f"
assert sql("SELECT astra_control.practice_status()", 'submission_db') == 'ready'
assert sql("SELECT has_table_privilege('notification_runtime','premium_mail','SELECT,INSERT,UPDATE,DELETE') OR has_any_column_privilege('notification_runtime','premium_mail','SELECT,INSERT,UPDATE')", 'notification_db') == 'f'
assert sql("SELECT has_column_privilege('learning_runtime','design_answers','score','UPDATE') AND NOT has_column_privilege('learning_runtime','design_answers','drawing','UPDATE')", 'learning_db') == 't'
print('repeat scopes, ledger isolation, practice registry, grants and empty fences verified')
