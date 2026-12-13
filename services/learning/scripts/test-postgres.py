#!/usr/bin/env python3
"""Disposable candidate-schema tests; no shared or production database is used."""
import sys
import hashlib
import os
import pathlib
import subprocess
import time
import uuid
import tempfile
root = pathlib.Path(__file__).resolve().parents[3]
name = 'astracode-learning-test-' + uuid.uuid4().hex[:10]
cache_name = name + '-redis'

def run(args, **kw):
    return subprocess.run(args, text=True, check=True, **kw)
try:
    run(['docker', 'run', '-d', '--name', name, '-p', '127.0.0.1::5432', '-e', 'POSTGRES_HOST_AUTH_METHOD=trust', '-e', 'POSTGRES_DB=learning_persistence_test', 'postgres:15.6-alpine'], stdout=subprocess.DEVNULL)
    for _ in range(60):
        r = subprocess.run(['docker', 'exec', name, 'pg_isready', '-h', '127.0.0.1', '-U', 'postgres', '-d', 'learning_persistence_test'], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        if r.returncode == 0:
            break
        time.sleep(0.25)
    else:
        raise RuntimeError('fixture unavailable')
    run(['docker','exec',name,'createdb','-U','postgres','learning_db'],stdout=subprocess.DEVNULL)
    candidate = (root / 'openspec/changes/add-learning-roadmaps/contracts/learning-schema.sql').read_bytes()
    # Synthetic fixture filename only. This does not allocate Learning's migration.
    with tempfile.TemporaryDirectory(prefix='learning-goose-candidate-') as directory:
        staged=pathlib.Path(directory)
        staged.chmod(0o755)
        sql=staged/'00001_candidate_fixture_only.sql'
        sql.write_bytes(candidate)
        sql.chmod(0o644)
        for database in ('learning_persistence_test','learning_db'):
            run(['docker','run','--rm','--network','container:'+name,'-v',str(staged)+':/candidate:ro','--entrypoint','goose','astracode-migrations:integration','-dir','/candidate','postgres','host=127.0.0.1 user=postgres dbname='+database+' sslmode=disable','up'])
        for database in ('learning_persistence_test','learning_db'):
            run(['docker','run','--rm','--network','container:'+name,'-v',str(staged)+':/candidate:ro','--entrypoint','goose','astracode-migrations:integration','-dir','/candidate','postgres','host=127.0.0.1 user=postgres dbname='+database+' sslmode=disable','up'])
    setup = "\nCREATE ROLE learning_fixture LOGIN PASSWORD 'disposable_learning_fixture';\nREVOKE CREATE ON SCHEMA public FROM PUBLIC;\nGRANT USAGE ON SCHEMA public TO learning_fixture;\nGRANT SELECT,INSERT,UPDATE,DELETE ON public.learning_roadmaps,public.learning_progress,public.learning_solved_items TO learning_fixture;\nGRANT SELECT ON public.goose_db_version TO learning_fixture;\nCOMMENT ON DATABASE learning_persistence_test IS 'AstraCode disposable Learning candidate " + hashlib.sha256(candidate).hexdigest() + "';\n"
    run(['docker', 'exec', '-i', name, 'psql', '-X', '-v', 'ON_ERROR_STOP=1', '-U', 'postgres', '-d', 'learning_persistence_test'], input=setup, stdout=subprocess.DEVNULL)
    process_setup = ("CREATE ROLE learning_process_fixture LOGIN PASSWORD 'disposable_learning_process';"
        "REVOKE CREATE ON SCHEMA public FROM PUBLIC;"
        "GRANT USAGE ON SCHEMA public TO learning_process_fixture;"
        "GRANT SELECT,INSERT,UPDATE,DELETE ON public.learning_roadmaps,public.learning_progress,public.learning_solved_items TO learning_process_fixture;"
        "GRANT SELECT ON public.goose_db_version TO learning_process_fixture;"
        "COMMENT ON DATABASE learning_db IS 'AstraCode disposable Learning process candidate "+hashlib.sha256(candidate).hexdigest()+"';")
    run(['docker','exec','-i',name,'psql','-X','-v','ON_ERROR_STOP=1','-U','postgres','-d','learning_db'],input=process_setup,stdout=subprocess.DEVNULL)
    run(['docker','run','-d','--name',cache_name,'-p','127.0.0.1::6379','redis:7.2-alpine','redis-server','--save','','--appendonly','no'],stdout=subprocess.DEVNULL)
    for _ in range(60):
        ready=subprocess.run(['docker','exec',cache_name,'redis-cli','ping'],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
        if ready.returncode==0:break
        time.sleep(0.25)
    else:raise RuntimeError('fixture cache unavailable')
    cache_binding=subprocess.check_output(['docker','port',cache_name,'6379/tcp'],text=True).strip()
    binding = subprocess.check_output(['docker', 'port', name, '5432/tcp'], text=True).strip()
    env = os.environ.copy()
    env.update(GOTOOLCHAIN='go1.25.8', GOWORK='off', ASTRACODE_LEARNING_TEST_PGPORT=binding.rsplit(':', 1)[1], ASTRACODE_LEARNING_PROCESS_PGPORT=binding.rsplit(':',1)[1], ASTRACODE_LEARNING_PROCESS_REDIS_PORT=cache_binding.rsplit(':',1)[1])
    flags = []
    if sys.argv[1:] == ['--credit']:
        run(['docker', 'exec', name, 'createdb', '-U', 'postgres', 'learning_credit_test'])
        schema = candidate.decode().split('-- +goose Down')[0]
        schema += (root / 'openspec/changes/add-learning-roadmaps/contracts/completion-storage.sql').read_text()
        schema += (root / 'pkg/outbox/postgres/testdata/schema.sql').read_text()
        schema += """
        CREATE ROLE credit_fixture LOGIN;
        COMMENT ON DATABASE learning_credit_test IS 'disposable credit integration';
        GRANT SELECT,INSERT,UPDATE ON ALL TABLES IN SCHEMA public TO credit_fixture;
        REVOKE UPDATE ON learning_node_completions,learning_node_identities,learning_practice_event_receipts FROM credit_fixture;
        REVOKE INSERT ON learning_node_identities FROM credit_fixture;
        GRANT INSERT(roadmap_id,node_id),UPDATE(retired) ON learning_node_identities TO credit_fixture;
        """
        run(['docker','exec','-i',name,'psql','-X','-v','ON_ERROR_STOP=1','-U','postgres','-d','learning_credit_test'], input=schema)
        env['LEARNING_CREDIT_FIXTURE_PORT'] = env['ASTRACODE_LEARNING_TEST_PGPORT']
        flags = ['-tags', 'learning_outbox']
    run(['go', 'test', '-race', '-count=1', '-v', *flags, './...'], cwd=root / 'services/learning', env=env)
finally:
    subprocess.run(['docker', 'rm', '-fv', name, cache_name], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
