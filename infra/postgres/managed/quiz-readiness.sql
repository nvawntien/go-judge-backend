-- Run separately in each owning database through its protected operator
-- connection. No user rows, credential values or identifiers are returned.
\set ON_ERROR_STOP on
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
SET LOCAL search_path = pg_catalog;
SET LOCAL statement_timeout = '5s';
SET LOCAL lock_timeout = '500ms';
SELECT current_database() = :'owner' || '_db'
 AND astra_control.target_id() = :'expected_system_id'
 AND NOT pg_is_in_recovery()
 AND NOT EXISTS (SELECT FROM astra_control.migration_fence)
 AND astra_control.history() = (
   SELECT jsonb_agg(jsonb_build_array(i,true) ORDER BY i)
   FROM generate_series(0, CASE :'owner' WHEN 'auth' THEN 3 WHEN 'problem' THEN 8
     WHEN 'submission' THEN 1 WHEN 'notification' THEN 5 END) i)
 AND has_table_privilege(:'owner'||'_service','public.goose_db_version','SELECT')
 AND NOT has_table_privilege(:'owner'||'_service','public.goose_db_version','INSERT,UPDATE,DELETE')
 AND NOT has_schema_privilege(:'owner'||'_service','public','CREATE') AS ready \gset
\if :ready
\else
  \echo 'Quiz database identity, primary, fence, history or runtime gate failed'
  SELECT 1/0;
\endif
DO $$
DECLARE
    login name;
    expected text[];
    actual text[];
    relation regclass;
BEGIN
    IF current_database() IN ('auth_db','submission_db') THEN
        FOR login, relation, expected IN
            SELECT role_name, table_name::regclass, columns FROM (VALUES
              ('auth_db','auth_review_account_service','public.users',ARRAY['id','is_active','is_suspended']),
              ('submission_db','submission_review_solve_service','public.submissions',ARRAY['problem_id','status','user_id'])
            ) AS required(db,role_name,table_name,columns) WHERE db=current_database()
        LOOP
            IF NOT EXISTS (SELECT FROM pg_roles r WHERE r.rolname=login AND r.rolcanlogin
                AND NOT (r.rolsuper OR r.rolinherit OR r.rolreplication OR r.rolcreatedb OR r.rolcreaterole OR r.rolbypassrls)
                AND NOT EXISTS (SELECT FROM pg_auth_members WHERE member=r.oid OR roleid=r.oid)
                AND has_database_privilege(r.oid,current_database(),'CONNECT')
                AND has_schema_privilege(r.oid,'public','USAGE')
                AND NOT has_schema_privilege(r.oid,'public','CREATE')
                AND has_table_privilege(r.oid,'public.goose_db_version','SELECT')) THEN
                RAISE EXCEPTION 'private authority login unavailable or unsafe';
            END IF;
            SELECT array_agg(attname::text ORDER BY attname::text COLLATE "C") INTO actual
              FROM pg_attribute WHERE attrelid=relation AND attnum>0 AND NOT attisdropped
              AND has_column_privilege(login,relation,attnum,'SELECT');
            IF actual IS DISTINCT FROM expected OR
               has_any_column_privilege(login,relation,'INSERT,UPDATE,REFERENCES,SELECT WITH GRANT OPTION') OR
               has_table_privilege(login,relation,'DELETE,TRUNCATE,TRIGGER') THEN
                RAISE EXCEPTION 'private authority column privileges differ';
            END IF;
        END LOOP;
    ELSIF current_database()='problem_db' THEN
        IF NOT has_table_privilege('problem_service','public.review_decisions','INSERT')
           OR NOT has_table_privilege('problem_service','public.outbox_facts','INSERT')
           OR NOT has_column_privilege('problem_service','public.outbox_publications','state','UPDATE')
           OR has_any_column_privilege('problem_service','public.review_decisions','UPDATE') THEN
            RAISE EXCEPTION 'Problem decision or relay grants differ';
        END IF;
        IF EXISTS (SELECT FROM public.problems p WHERE NOT EXISTS (
            SELECT FROM public.review_contents c WHERE c.kind='problem' AND c.problem_id=p.id
            AND c.author_id::text=p.author_id AND c.track=p.track))
           OR EXISTS (SELECT FROM public.quizzes q WHERE NOT EXISTS (
            SELECT FROM public.review_contents c WHERE c.kind='quiz' AND c.quiz_id=q.id
            AND c.author_id=q.author_id AND c.track=q.track)) THEN
            RAISE EXCEPTION 'Problem census needs owning reconciliation';
        END IF;
    ELSIF current_database()='notification_db' THEN
        IF NOT has_function_privilege('notification_service','public.notification_lock_position(text,integer,bigint)','EXECUTE')
           OR NOT has_table_privilege('notification_service','public.inbox_items','INSERT')
           OR NOT has_column_privilege('notification_service','public.inbox_items','read_at','UPDATE')
           OR NOT has_column_privilege('notification_service','public.notification_email_candidate_state','decision','UPDATE')
           OR NOT has_column_privilege('notification_service','public.attempt_evidence','report_pending','UPDATE')
           OR has_any_column_privilege('notification_service','public.notification_position_guards','SELECT,INSERT,UPDATE,REFERENCES') THEN
            RAISE EXCEPTION 'Notification runtime requires schema-five grant reconciliation';
        END IF;
    ELSE
        RAISE EXCEPTION 'unexpected Quiz database';
    END IF;
END $$;
ROLLBACK;
\echo 'Quiz owning database prerequisites passed'
