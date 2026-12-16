"""Run only inside the disposable, networkless migration-image rehearsal."""
from datetime import datetime, timedelta, timezone
import os
import json
from pathlib import Path
import runpy
import secrets
import subprocess
import uuid
import time

from coordinator import GateError, reconcile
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
service = Path('/run/astra/control/pg_service.conf')
service.write_text('[astra_bootstrap]\nhost=/tmp\ndbname=postgres\n' + ''.join(
    f'[astra_bootstrap_{o}]\nhost=/tmp\ndbname={o}_db\n' for o in owners))
service.chmod(0o600)
os.environ['PGSERVICEFILE'] = str(service)
credentials = Path('/tmp/first')
credentials.mkdir(mode=0o700)
for key in (*owners, "drain", "fencer", "auth-review-account",
            "auth-email-recipient", "auth-rating", "submission-review-solve"):
    (credentials/key).write_text(secrets.token_hex(32))
password = (credentials/'fencer').read_text()
bootstrap = runpy.run_path('/managed/bootstrap-host.py')['bootstrap']
(credentials/'drain').write_text(password)
try:
    bootstrap(cluster, credentials, 14)
except ValueError:
    assert sql("SELECT count(*) FROM pg_database WHERE datname='auth_db'") == '0'
else:
    raise AssertionError("duplicate credential accepted")
(credentials/'drain').write_text(secrets.token_hex(32))
bootstrap(cluster, credentials, 14)
try:
    bootstrap(cluster, credentials, 14)
except subprocess.CalledProcessError:
    pass
else:
    raise AssertionError("repeated provisioning accepted")
service.write_text(''.join(f'[astra_fence_{owner}]\nhost=postgres.astracode-app.svc\n'
                           f'dbname={owner}_db\nuser=astra_fence_service\npassword={password}\n'
                           'sslmode=verify-full\nsslrootcert=/run/astra/pg-ca/ca.crt\n' for owner in owners))
service.chmod(0o600)
os.environ['PGSERVICEFILE'] = str(service)
deadline = datetime.now(timezone.utc)+timedelta(minutes=4)
operation = dict(id=str(uuid.uuid4()), action='bootstrap', slot='s1', contract_version=14,
                 deadline=deadline.isoformat(), system_id=cluster, migration_files=files,
                 target_versions=versions, rollback_versions=versions, recovery_point='isolated-empty')


install = runpy.run_path('/managed/first-install.py')['first_install']
for expected, closed in (("0", True), (cluster, False)):
    try:
        install(operation, root, expected, job["run_goose"], lambda: closed)
    except GateError:
        pass
    else:
        raise AssertionError("first install accepted wrong target or withdrawn approval")


def interrupt(attempt, passwords, renew):
    job['run_goose'](attempt, passwords, renew)
    raise InterruptedError("simulate coordinator loss between Goose exit and finish")


mode = os.environ.get("TEST_INTERRUPTION", "0")
assert mode in ("0", "1", "partial")
interrupted = mode == "1"
if mode == "partial":
    # Recover only a pristine, never-opened installation onto a separate volume.
    # Preserve the failed database and every durable operation marker.
    subprocess.run(["pg_basebackup", "-h", "/tmp", "-D", "/tmp/pristine", "-X", "stream",
                    "--checkpoint=fast", "--manifest-checksums=SHA256"], check=True)
    subprocess.run(["pg_verifybackup", "/tmp/pristine"], check=True)

    def partial(attempt, passwords, renew):
        interrupt(attempt, {"auth": passwords["auth"]}, renew)

    try:
        install(operation, root, cluster, partial, lambda: True)
    except InterruptedError:
        pass
    else:
        raise AssertionError("expected partial installation")
    for owner in owners:
        assert sql("SELECT operation FROM astra_control.migration_fence", owner+"_db") == operation["id"]
    assert sql("SELECT max(version_id) FROM goose_db_version", "auth_db") == str(versions["auth"])
    assert sql("SELECT to_regclass('public.goose_db_version') IS NULL", "learning_db") == "t"
    try:
        install(dict(operation, id=str(uuid.uuid4())), root, cluster, partial, lambda: True)
    except GateError:
        pass
    else:
        raise AssertionError("partial bootstrap permitted retry")
    subprocess.run(["pg_ctl", "-D", "/tmp/pg", "-m", "fast", "-w", "stop"], check=True)
    subprocess.run(["pg_ctl", "-D", "/tmp/pristine", "-o",
        "-k /tmp -h 127.0.0.1 -p 5432 -c ssl=on -c ssl_cert_file=/run/astra/pg-ca/ca.crt -c ssl_key_file=/tmp/key",
        "-l", "/tmp/pristine.log", "-w", "start"], check=True)
    assert sql("SHOW port") == "5432"
    assert sql("SELECT system_identifier FROM pg_control_system()") == cluster
    operation.update(id=str(uuid.uuid4()))
    print("partial bootstrap fenced, recovered pristine prelaunch backup on separate data directory")
if interrupted:
    try:
        install(operation, root, cluster, interrupt, lambda: True)
    except InterruptedError:
        pass
    else:
        raise AssertionError("expected retained operation")
    prior = operation["id"]
    for owner in owners:
        assert sql('SELECT operation FROM astra_control.migration_fence', owner+'_db') == prior
    operation.update(action="recover", reconcile_attempt=prior, prior_job_exit_verified=True)
else:
    Path("/run/astra/control/system_id").write_text(cluster)
    approval = Path("/run/astra/provision/s1-first-install.json")
    approval.write_text(json.dumps(operation))
    subprocess.run(["python3", "-B", "/platform/first-install.py"], check=True)
    approval.unlink()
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


# A second, independent data directory and port. No restore over the source.
if mode == "0":
    run = subprocess.run
    start = time.monotonic()
    run(["pg_basebackup", "-h", "/tmp", "-D", "/tmp/recovered", "-X", "stream",
         "--checkpoint=fast", "--manifest-checksums=SHA256"], check=True)
    run(["pg_verifybackup", "/tmp/recovered"], check=True)
    restored = time.monotonic()
    run(["pg_ctl", "-D", "/tmp/recovered", "-o",
         "-k /tmp -h 127.0.0.1 -p 55432 -c ssl=on -c ssl_cert_file=/run/astra/pg-ca/ca.crt -c ssl_key_file=/tmp/key",
         "-l", "/tmp/recovery.log", "-w", "start"], check=True)
    os.environ["PGPORT"] = "55432"
    service.write_text(service.read_text().replace("host=", "port=55432\nhost="))
    assert sql("SHOW port") == "55432"
    assert sql("SELECT system_identifier FROM pg_control_system()") == cluster
    for scope in ("core", "notification", "learning", "contest", "discussion", "analytics"):
        group = job["migration_owners"](scope, 14)
        operation.update(id=str(uuid.uuid4()))
        assert reconcile(operation, root, unexpected, lambda: deadline, owners=group,
                         before_migrate=unexpected) == {o: versions[o] for o in group}
    assert sql("SELECT count(*) FROM design_challenges", "learning_db") == "3"
    print("isolated DB-only backup and restore seconds", round(restored-start,2),
          round(time.monotonic()-restored,2))

# Synthetic Auth rows on the isolated restore only. No actual login or delivery.
if mode == "0":
    uid = str(uuid.uuid4())
    admin = Path('/managed/tests/first-admin.sql').read_text()
    def auth_sql(statement):
        return sql(statement, 'auth_db')

    auth_sql(f"""INSERT INTO public.users(id,username,email,password,updated_at)
        VALUES ('{uid}','fixture','owner@example.invalid','invalid',clock_timestamp());
        UPDATE public.users SET is_active=true,updated_at=clock_timestamp() WHERE id='{uid}';""")
    inputs = dict(slot='s1', operation='first-admin', system_id=cluster, account_id=uid,
                  email_sha256=auth_sql("SELECT encode(sha256(convert_to(email,'UTF8')),'hex') FROM users"),
                  observed_at=auth_sql("SELECT updated_at FROM users"),
                  expires_at=auth_sql("SELECT clock_timestamp()+interval '2 minutes'"))

    prepare = runpy.run_path('/managed/tests/first-admin.py')['prepare']
    for key in ('observed_at', 'expires_at'):
        inputs[key] = datetime.fromisoformat(inputs[key]).astimezone(timezone.utc).isoformat().replace('+00:00','Z')
    for invalid in (dict(slot='s2'), dict(account_id="bad"), dict(expires_at="now"),
                    dict(email_sha256="0"*64 + "\n\\quit"), dict(extra="field")):
        try:
            prepare(json.dumps(inputs | invalid), cluster)
        except ValueError:
            continue
        raise AssertionError("malformed approval accepted")

    # In this disposable cluster only, use an ephemeral TLS bootstrap connection.
    bootstrap_password = secrets.token_hex(32)
    auth_sql(f'''ALTER ROLE CURRENT_USER PASSWORD '{bootstrap_password}' ''')
    service.write_text(service.read_text() + '[astra_bootstrap_auth]\nhost=postgres.astracode-app.svc\n'
                       'port=55432\ndbname=auth_db\nsslmode=verify-full\nsslrootcert=/run/astra/pg-ca/ca.crt\n'
                       f'password={bootstrap_password}\n')

    def promote(**overrides):
        prefix = ''.join(f"\\set {k} '{v}'\n" for k,v in (inputs | overrides).items())
        return subprocess.run(['psql','-XqAtv','ON_ERROR_STOP=1','service=astra_bootstrap_auth'],
                              input=prefix+admin, text=True, capture_output=True)

    assert promote().returncode != 0
    for sequence, event in enumerate(('registered','verified'), 1):
        auth_sql(f"""INSERT INTO outbox_facts VALUES ('{sequence}','{sequence}','auth','user',
            '{uid}','fixture','fixture',{sequence},'fixture','fixture');
            INSERT INTO outbox_publications(id,fact_id,full_type,destination,message_key,lane,
                payload,state,partition,broker_offset,dispatch_generation,outcome_generation)
            VALUES ('{sequence}','{sequence}','astracode.auth.user-{event}.v1','fixture',
                '{uid}','fixture','','PUBLISHED',0,{sequence},0,0);""")
    for invalid in (dict(slot="s2"),dict(system_id="0"),dict(email_sha256="0"*64),
                    dict(account_id=str(uuid.uuid4())),dict(expires_at="2000-01-01 UTC"),
                    dict(observed_at="2000-01-01 UTC"),dict(expires_at="infinity")):
        assert promote(**invalid).returncode != 0
        assert auth_sql("SELECT role FROM users") == "user"
    admin_approval = Path('/run/astra/provision/first-admin.json')
    admin_approval.write_text(json.dumps(inputs))
    admin_approval.chmod(0o400)
    try:
        subprocess.run(['python3', '-IB', '/managed/tests/first-admin.py'], check=True)
    finally:
        admin_approval.unlink()
    assert promote().returncode != 0
    assert auth_sql("SELECT role FROM users") == "admin"
    assert auth_sql("SELECT count(*) FROM auth_account_state_facts") == "2"
    print("isolated Auth first administrator guards and replay verified")
