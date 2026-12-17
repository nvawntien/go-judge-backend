BEGIN;
SELECT pg_advisory_xact_lock(17421, 1);
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
ALTER SCHEMA public OWNER TO :"owner";
GRANT USAGE ON SCHEMA public TO :"runtime";

-- Only the protected control connection can change an operation marker. A lost
-- advisory-lock session leaves a committed marker intact across a DB restart.
CREATE SCHEMA IF NOT EXISTS astra_control;
REVOKE ALL ON SCHEMA astra_control FROM PUBLIC;
CREATE TABLE IF NOT EXISTS astra_control.migration_fence (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    operation uuid NOT NULL,
    writer name NOT NULL,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
REVOKE ALL ON astra_control.migration_fence FROM PUBLIC;
COMMIT;

-- The bootstrap operator supplies the one protected fencer login by granting
-- membership in astra_fencer. Application and migration Pods never receive it.
BEGIN;
ALTER TABLE astra_control.migration_fence
    ADD COLUMN IF NOT EXISTS deadline timestamptz,
    ADD COLUMN IF NOT EXISTS lease_until timestamptz,
    ADD COLUMN IF NOT EXISTS claimed boolean NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS lock_pid integer,
    ADD COLUMN IF NOT EXISTS lock_start timestamptz;

CREATE OR REPLACE FUNCTION astra_control.prepare(attempt uuid, expires timestamptz, password text)
RETURNS name LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog AS $$
DECLARE
    service text := split_part(current_database(), '_', 1);
    writer name := service || '_m_' || replace(attempt::text, '-', '');
BEGIN
    IF service NOT IN ('auth','problem','submission','notification','contest','learning','discussion','analytics') OR current_database() <> service || '_db'
       OR expires <= clock_timestamp() OR expires > clock_timestamp() + interval '10 minutes'
       OR password IS NULL OR password !~ '^SCRAM-SHA-256[$]4096:[A-Za-z0-9+/]{22}==[$][A-Za-z0-9+/]{43}=:[A-Za-z0-9+/]{43}=$' THEN
        RAISE EXCEPTION 'invalid target, deadline or writer credential';
    END IF;
    IF NOT EXISTS (
        SELECT FROM pg_locks WHERE pid=pg_backend_pid() AND locktype='advisory' AND granted
          AND mode='ExclusiveLock' AND classid=17421 AND objid=1 AND objsubid=2
          AND database=(SELECT oid FROM pg_database WHERE datname=current_database())
    ) THEN RAISE EXCEPTION 'protected preflight session lock required'; END IF;
    INSERT INTO astra_control.migration_fence(operation, writer, deadline, lease_until, lock_pid, lock_start)
        SELECT attempt,writer,expires,least(expires,clock_timestamp()+interval '15 seconds'),pid,backend_start FROM pg_stat_activity WHERE pid=pg_backend_pid();
    EXECUTE format('CREATE ROLE %I LOGIN NOINHERIT NOCREATEDB NOCREATEROLE NOSUPERUSER PASSWORD %L VALID UNTIL %L',
                   writer,password,expires);
    EXECUTE format('GRANT %I TO %I', service || '_owner',writer);
    EXECUTE format('ALTER ROLE %I SET lock_timeout = %L',writer,'3s');
    EXECUTE format('ALTER ROLE %I SET statement_timeout = %L',writer,'60s');
    EXECUTE format('GRANT CONNECT ON DATABASE %I TO %I',current_database(),writer);
    EXECUTE format('GRANT USAGE ON SCHEMA astra_control TO %I',writer);
    EXECUTE format('GRANT EXECUTE ON FUNCTION astra_control.claim(uuid) TO %I',writer);
    RETURN writer;
END $$;

CREATE OR REPLACE FUNCTION astra_control.claim(attempt uuid)
RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog AS $$
BEGIN
    UPDATE astra_control.migration_fence SET claimed = true
        WHERE singleton AND operation = attempt AND writer = session_user
          AND NOT claimed AND deadline > clock_timestamp();
    IF NOT FOUND THEN RAISE EXCEPTION 'missing, expired or already consumed writer fence'; END IF;
    PERFORM astra_control.assert_holder(session_user);
END $$;

REVOKE ALL ON ALL FUNCTIONS IN SCHEMA astra_control FROM PUBLIC;
GRANT USAGE ON SCHEMA astra_control TO astra_fencer;
GRANT SELECT ON astra_control.migration_fence TO astra_fencer;
GRANT EXECUTE ON FUNCTION astra_control.prepare(uuid,timestamptz,text) TO astra_fencer;
COMMIT;

BEGIN;
-- Queue a deferred check in the same transaction as reviewed DDL. A Goose
-- transaction may stay open after its final DDL statement has finished.
CREATE TABLE IF NOT EXISTS astra_control.commit_checks (writer name NOT NULL);
CREATE OR REPLACE FUNCTION astra_control.assert_holder(login name) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog AS $$
BEGIN
    IF NOT EXISTS (
        SELECT FROM astra_control.migration_fence f JOIN pg_locks l ON l.pid=f.lock_pid
        JOIN pg_stat_activity a ON a.pid=l.pid AND a.backend_start=f.lock_start
        WHERE f.writer=login AND f.claimed AND least(f.deadline,f.lease_until)>clock_timestamp() AND f.lease_until IS NOT NULL
          AND l.database=(SELECT oid FROM pg_database WHERE datname=current_database())
          AND l.locktype='advisory' AND l.granted AND l.mode='ExclusiveLock'
          AND l.classid=17421 AND l.objid=1 AND l.objsubid=2
    ) THEN RAISE EXCEPTION 'writer fence lost'; END IF;
END $$;

CREATE OR REPLACE FUNCTION astra_control.check_ddl()
RETURNS event_trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog AS $$
BEGIN
    IF session_user !~ '^(auth|problem|submission|notification|contest|learning|discussion|analytics)_m_[0-9a-f]{32}$' THEN RETURN; END IF;
    PERFORM astra_control.assert_holder(session_user);
    IF tg_event = 'ddl_command_end' THEN
        INSERT INTO astra_control.commit_checks VALUES (session_user);
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_event_trigger WHERE evtname='astra_ddl_start') THEN
        CREATE EVENT TRIGGER astra_ddl_start ON ddl_command_start EXECUTE FUNCTION astra_control.check_ddl();
        CREATE EVENT TRIGGER astra_ddl_end ON ddl_command_end EXECUTE FUNCTION astra_control.check_ddl();
    END IF;
END $$;
CREATE OR REPLACE FUNCTION astra_control.check_commit()
RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog AS $$
BEGIN
    PERFORM astra_control.assert_holder(NEW.writer);
    DELETE FROM astra_control.commit_checks WHERE writer=NEW.writer;
    RETURN NULL;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_trigger WHERE tgrelid='astra_control.commit_checks'::regclass AND tgname='writer_at_commit') THEN
        CREATE CONSTRAINT TRIGGER writer_at_commit AFTER INSERT ON astra_control.commit_checks
        DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION astra_control.check_commit();
    END IF;
END $$;

CREATE OR REPLACE FUNCTION astra_control.seal(attempt uuid) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog AS $$
DECLARE
    login name;
BEGIN
    SELECT writer INTO STRICT login FROM astra_control.migration_fence WHERE operation=attempt FOR UPDATE;
    UPDATE astra_control.migration_fence SET deadline=clock_timestamp() WHERE operation=attempt;
    EXECUTE format('ALTER ROLE %I NOLOGIN',login);
    EXECUTE format('REVOKE %I FROM %I',split_part(current_database(),'_',1) || '_owner',login);
    PERFORM pg_terminate_backend(pid) FROM pg_stat_activity WHERE usename=login;
END $$;

CREATE OR REPLACE FUNCTION astra_control.finish(attempt uuid) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog AS $$
DECLARE
    login name;
BEGIN
    SELECT writer INTO STRICT login FROM astra_control.migration_fence WHERE operation=attempt FOR UPDATE;
    IF EXISTS (SELECT FROM pg_roles WHERE rolname=login AND rolcanlogin)
      OR EXISTS (SELECT FROM pg_stat_activity WHERE usename=login)
      OR pg_has_role(login,split_part(current_database(),'_',1) || '_owner','MEMBER')
    THEN RAISE EXCEPTION 'writer has not been fenced'; END IF;
    EXECUTE format('REVOKE EXECUTE ON FUNCTION astra_control.claim(uuid) FROM %I',login);
    EXECUTE format('REVOKE USAGE ON SCHEMA astra_control FROM %I',login);
    EXECUTE format('REVOKE CONNECT ON DATABASE %I FROM %I',current_database(),login);
    EXECUTE format('DROP ROLE %I',login);
    DELETE FROM astra_control.migration_fence WHERE operation=attempt;
END $$;
REVOKE ALL ON ALL FUNCTIONS IN SCHEMA astra_control FROM PUBLIC;
GRANT EXECUTE ON FUNCTION astra_control.seal(uuid),astra_control.finish(uuid) TO astra_fencer;

-- The dedicated drain login can read only aggregate retained-work counts.
\if :{?is_submission}
CREATE OR REPLACE FUNCTION astra_control.retained_work() RETURNS jsonb
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,astra_control,pg_temp AS $$
DECLARE attempts bigint; outbox bigint;
BEGIN
  IF to_regclass('public.submission_attempts') IS NULL OR to_regclass('public.outbox_messages') IS NULL THEN
    RAISE EXCEPTION 'submission schema is not available';
  END IF;
  SELECT count(*) INTO attempts FROM public.submission_attempts WHERE status IN ('PENDING','JUDGING');
  SELECT count(*) INTO outbox FROM public.outbox_messages WHERE status <> 'PUBLISHED';
  RETURN jsonb_build_object('attempts',attempts,'outbox',outbox);
END;
$$;
REVOKE ALL ON FUNCTION astra_control.retained_work() FROM PUBLIC;
\endif

COMMIT;

-- The protected verifier invokes this only after checking the complete release
-- history and schema. Grant by object so ledger ownership and writes stay private.
CREATE OR REPLACE FUNCTION astra_control.allow_runtime() RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog AS $$
DECLARE
    runtime name := split_part(current_database(),'_',1) || '_runtime';
    rel record;
    columns text;
BEGIN
    IF runtime='notification_runtime' THEN
        -- Exact Notification grants match the reviewed owning fixture, not generic CRUD.
        REVOKE ALL ON ALL TABLES IN SCHEMA public FROM notification_runtime;
        -- Keep reads explicit: reconciliation must not admit private guards or
        -- newly introduced tables, even transiently in this transaction.
        GRANT SELECT ON public.goose_db_version,public.event_receipts,public.effect_receipts,
          public.recipient_state,public.inbox_items,public.channel_deliveries,public.reminder_fact_aliases,
          public.delivery_attempts,public.attempt_evidence,public.digest_batches,public.digest_recipients,
          public.transport_dispositions TO notification_runtime;
        FOR rel IN SELECT oid,oid::regclass AS obj,relowner FROM pg_class
                   WHERE oid IN (to_regclass('public.notification_effect_target_guards'),
                                 to_regclass('public.notification_position_guards'))
        LOOP
            EXECUTE format('REVOKE ALL ON TABLE %s FROM notification_runtime, PUBLIC',rel.obj);
            SELECT string_agg(quote_ident(attname),',') INTO columns FROM pg_attribute
                WHERE attrelid=rel.oid AND attnum>0 AND NOT attisdropped;
            EXECUTE format('REVOKE ALL (%s) ON TABLE %s FROM notification_runtime, PUBLIC',columns,rel.obj);
            -- Other ACL holders or inherited/predefined-role authority cannot
            -- be repaired by revoking the runtime's direct table grant.
            IF rel.relowner <> 'notification_owner'::regrole OR EXISTS (
                SELECT FROM aclexplode((SELECT relacl FROM pg_class WHERE oid=rel.oid)) a
                WHERE a.grantee<>rel.relowner
            ) OR EXISTS (
                SELECT FROM pg_attribute c CROSS JOIN LATERAL aclexplode(c.attacl) a
                WHERE c.attrelid=rel.oid AND a.grantee<>rel.relowner
            ) OR EXISTS (
                SELECT FROM pg_roles r WHERE
                  (r.rolname='notification_runtime' OR pg_has_role('notification_runtime',r.oid,'MEMBER')
                   OR r.rolname='notification_service' OR
                     (to_regrole('notification_service') IS NOT NULL AND
                      pg_has_role(to_regrole('notification_service'),r.oid,'MEMBER')))
                  AND (has_table_privilege(r.oid,rel.oid,'SELECT,INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER')
                       OR has_any_column_privilege(r.oid,rel.oid,'SELECT,INSERT,UPDATE,REFERENCES'))
            ) THEN
                RAISE EXCEPTION 'Notification guard is not owner-private';
            END IF;
        END LOOP;
        IF to_regclass('public.notification_effect_target_guards') IS NOT NULL THEN
            REVOKE ALL ON FUNCTION public.notification_serialize_effect_targets(),
              public.notification_recheck_effect_target() FROM notification_runtime, PUBLIC;
        END IF;
        GRANT INSERT ON public.event_receipts,public.effect_receipts,public.recipient_state,public.inbox_items,
          public.channel_deliveries,public.reminder_fact_aliases,public.delivery_attempts,public.attempt_evidence,
          public.digest_batches,public.digest_recipients,public.transport_dispositions TO notification_runtime;
        GRANT UPDATE(version) ON public.recipient_state TO notification_runtime;
        IF EXISTS (SELECT FROM pg_attribute WHERE attrelid='public.recipient_state'::regclass AND attname='followers_enabled' AND NOT attisdropped) THEN
            GRANT UPDATE(followers_enabled,discussions_enabled,publications_enabled) ON public.recipient_state TO notification_runtime;
        END IF;
        IF EXISTS (SELECT FROM pg_attribute WHERE attrelid='public.recipient_state'::regclass AND attname='premium_enabled' AND NOT attisdropped) THEN
            GRANT UPDATE(premium_enabled) ON public.recipient_state TO notification_runtime;
        END IF;
        GRANT UPDATE(read_at) ON public.inbox_items TO notification_runtime;
        GRANT UPDATE ON public.channel_deliveries,public.delivery_attempts,public.digest_batches,public.digest_recipients TO notification_runtime;
        GRANT UPDATE(category) ON public.transport_dispositions TO notification_runtime;
        IF to_regclass('public.notification_position_guards') IS NOT NULL THEN
         GRANT SELECT ON public.event_conflict_incidents,public.event_conflict_recoveries,
           public.digest_run_state,public.digest_requests,public.digest_rpc_operations,
           public.digest_directory_members,public.digest_effect_attempts TO notification_runtime;
         REVOKE ALL ON FUNCTION public.notification_lock_position(text,integer,bigint) FROM notification_runtime, PUBLIC;
         GRANT EXECUTE ON FUNCTION public.notification_lock_position(text,integer,bigint) TO notification_runtime;
         GRANT INSERT ON public.event_conflict_incidents,public.digest_run_state,public.digest_requests,
           public.digest_rpc_operations,public.digest_directory_members,public.digest_effect_attempts TO notification_runtime;
         GRANT UPDATE(first_seen_at) ON public.event_conflict_incidents TO notification_runtime;
         GRANT UPDATE(generation,run_id) ON public.digest_run_state TO notification_runtime;
         GRANT UPDATE(snapshot_id,observed_at,observed_at_submicro,expires_at,frozen_at,problem_count,quiz_count,directory_sealed)
           ON public.digest_requests TO notification_runtime;
         GRANT UPDATE(calls,window_started_at,window_calls) ON public.digest_rpc_operations TO notification_runtime;
        END IF;
        IF to_regclass('public.notification_email_candidate_state') IS NOT NULL THEN
            GRANT SELECT ON public.notification_email_candidate_state TO notification_runtime;
            GRANT INSERT(attempt_id), UPDATE(decision,outcome)
                ON public.notification_email_candidate_state TO notification_runtime;
            GRANT UPDATE(outcome_revision,contest_committed_at,report_pending,report_next_at)
                ON public.attempt_evidence TO notification_runtime;
        END IF;
        IF to_regclass('public.notification_inapp_admissions') IS NOT NULL THEN
            GRANT SELECT ON public.notification_inapp_admissions TO notification_runtime;
            IF to_regrole('notification_admission_service') IS NOT NULL THEN
                GRANT CONNECT ON DATABASE notification_db TO notification_admission_service;
                GRANT USAGE ON SCHEMA public TO notification_admission_service;
                GRANT EXECUTE ON FUNCTION public.notification_admit_inapp(
                    uuid,uuid,uuid,bigint,bigint,uuid,timestamptz,timestamptz,uuid,uuid,bigint,uuid,
                    timestamptz,smallint,uuid,bytea,timestamptz,timestamptz,timestamptz,timestamptz,bigint)
                    TO notification_admission_service;
            END IF;
        END IF;
        -- Only the position-lock entry point may be executable by runtime.
        FOR rel IN SELECT oid,proowner,proacl FROM pg_proc WHERE oid IN (
            to_regprocedure('public.notification_serialize_effect_targets()'),
            to_regprocedure('public.notification_recheck_effect_target()'),
            to_regprocedure('public.notification_lock_position(text,integer,bigint)'))
        LOOP
            IF rel.proowner <> 'notification_owner'::regrole OR EXISTS (
                SELECT FROM aclexplode(coalesce(rel.proacl,acldefault('f',rel.proowner))) a
                WHERE a.grantee<>rel.proowner AND NOT (
                    rel.oid=coalesce(to_regprocedure('public.notification_lock_position(text,integer,bigint)'),0)
                    AND a.grantee='notification_runtime'::regrole AND NOT a.is_grantable)
            ) THEN
                RAISE EXCEPTION 'Notification guard function privileges exceed scope';
            END IF;
        END LOOP;
        RETURN;
    END IF;
    IF runtime='analytics_runtime' THEN
        REVOKE ALL ON ALL TABLES IN SCHEMA public FROM analytics_runtime;
        GRANT SELECT ON public.goose_db_version TO analytics_runtime;
        GRANT SELECT,INSERT ON public.analytics_receipts,public.analytics_activity TO analytics_runtime;
        RETURN;
    END IF;
    IF runtime='discussion_runtime' THEN
        REVOKE ALL ON ALL TABLES IN SCHEMA public FROM discussion_runtime;
        GRANT SELECT ON public.goose_db_version TO discussion_runtime;
        GRANT SELECT,INSERT ON public.discussion_posts,public.discussion_reviews,public.discussion_receipts,
            public.discussion_comments,public.discussion_reports,public.discussion_likes,
            public.outbox_registry_versions,public.outbox_streams,public.outbox_facts,public.outbox_publications TO discussion_runtime;
        GRANT DELETE ON public.discussion_likes TO discussion_runtime;
        GRANT UPDATE(reviewer_id,decision,decision_id,decided_at,category,feedback,hidden_at,hidden_by) ON public.discussion_reviews TO discussion_runtime;
        GRANT UPDATE(removed_at,removed_by) ON public.discussion_comments TO discussion_runtime;
        GRANT UPDATE(fingerprint) ON public.outbox_registry_versions TO discussion_runtime;
        GRANT UPDATE(next_sequence) ON public.outbox_streams TO discussion_runtime;
        GRANT UPDATE(state,generation,token,owner,expires_at,next_attempt_at,dispatch_generation,
            outcome_generation,dispatch_count,retry_steps,failed_send_count,uncertain_count,
            disposition,reason,partition,broker_offset,published_at) ON public.outbox_publications TO discussion_runtime;
        RETURN;
    END IF;
    IF runtime='learning_runtime' THEN
        REVOKE ALL ON ALL TABLES IN SCHEMA public FROM learning_runtime;
        GRANT SELECT ON public.goose_db_version,public.learning_roadmaps,public.learning_progress,
            public.learning_solved_items,public.learning_node_identities,public.learning_node_completions,
            public.learning_practice_event_receipts,public.outbox_registry_versions,public.outbox_streams,
            public.outbox_facts,public.outbox_publications,public.outbox_recovery_actions TO learning_runtime;
        IF to_regclass('public.learning_activity_receipts') IS NOT NULL THEN
            GRANT SELECT,INSERT ON public.learning_activity_receipts,public.learning_active_days,
                public.learning_first_awards TO learning_runtime;
            GRANT UPDATE(owner,event_id) ON public.learning_first_awards TO learning_runtime;
        END IF;
        IF to_regclass('public.design_challenges') IS NOT NULL THEN
            GRANT SELECT,INSERT,UPDATE(brief,status,reviewer_id,reason) ON public.design_challenges TO learning_runtime;
            GRANT SELECT,INSERT,UPDATE(reviewer_id,grade,score,graded_at) ON public.design_answers TO learning_runtime;
        END IF;
        GRANT INSERT,UPDATE ON public.learning_roadmaps,public.learning_progress TO learning_runtime;
        GRANT INSERT ON public.learning_solved_items TO learning_runtime;
        GRANT INSERT ON public.learning_node_completions,public.learning_practice_event_receipts,
            public.outbox_registry_versions,public.outbox_streams,public.outbox_facts,public.outbox_publications TO learning_runtime;
        GRANT INSERT(roadmap_id,node_id),UPDATE(retired) ON public.learning_node_identities TO learning_runtime;
        GRANT UPDATE(fingerprint) ON public.outbox_registry_versions TO learning_runtime;
        GRANT UPDATE(next_sequence) ON public.outbox_streams TO learning_runtime;
        GRANT UPDATE(state,generation,token,owner,expires_at,next_attempt_at,dispatch_generation,
            outcome_generation,dispatch_count,retry_steps,failed_send_count,uncertain_count,
            disposition,reason,partition,broker_offset,published_at) ON public.outbox_publications TO learning_runtime;
        RETURN;
    END IF;
    IF runtime='contest_runtime' THEN
        REVOKE ALL ON ALL TABLES IN SCHEMA public FROM contest_runtime;
        GRANT SELECT ON ALL TABLES IN SCHEMA public TO contest_runtime;
        IF to_regclass('public.contest_tab_switches') IS NOT NULL THEN
            GRANT INSERT ON public.contest_tab_switches TO contest_runtime;
        END IF;
        GRANT INSERT ON public.contests, public.contest_schedules, public.contest_registrations,
            public.contest_reminders, public.contest_reminder_slots, public.contest_reminder_attempts,
            public.contest_reminder_decisions, public.contest_reminder_outcomes,
            public.contest_reminder_publications, public.contest_admissions, public.contest_metadata,
            public.contest_submission_projections, public.contest_judged_receipts,
            public.contest_result_corrections, public.contest_admission_reconciliations,
            public.contest_result_states, public.contest_rejected_events, public.contest_user_ratings,
            public.contest_rating_applications, public.contest_rating_history,
            public.outbox_registry_versions, public.outbox_streams, public.outbox_facts,
            public.outbox_publications TO contest_runtime;
        GRANT UPDATE ON public.contests, public.contest_reminder_slots, public.contest_metadata,
            public.contest_submission_projections, public.contest_result_states,
            public.contest_user_ratings TO contest_runtime;
        GRANT UPDATE(fingerprint) ON public.outbox_registry_versions TO contest_runtime;
        GRANT UPDATE(next_sequence) ON public.outbox_streams TO contest_runtime;
        GRANT UPDATE(state,generation,token,owner,expires_at,next_attempt_at,dispatch_generation,
            outcome_generation,dispatch_count,retry_steps,failed_send_count,uncertain_count,
            disposition,reason,partition,broker_offset,published_at) ON public.outbox_publications TO contest_runtime;
        RETURN;
    END IF;
    -- Problem lifecycle runtime grants for the authoritative version-8 prefix.
    IF runtime='problem_runtime' AND to_regclass('public.review_publication_facts') IS NOT NULL THEN
        REVOKE ALL ON ALL TABLES IN SCHEMA public FROM problem_runtime;
        GRANT SELECT ON ALL TABLES IN SCHEMA public TO problem_runtime;
        IF to_regclass('public.quiz_practice_facts') IS NOT NULL THEN
            GRANT INSERT ON public.quiz_evaluation_attempt_keys, public.quiz_evaluation_attempts,
                public.quiz_practice_facts TO problem_runtime;
            -- PostgreSQL requires a column UPDATE privilege for SELECT FOR UPDATE.
            -- Existing immutable triggers reject actual changes to either attempt table.
            GRANT UPDATE(attempt_id) ON public.quiz_evaluation_attempts,public.quiz_evaluation_attempt_keys TO problem_runtime;
            GRANT UPDATE(last_position) ON public.quiz_practice_cursor TO problem_runtime;
        END IF;
        IF to_regclass('public.problem_contest_reservations') IS NOT NULL THEN
            GRANT INSERT ON public.problem_contest_reservation_operation_keys,
                public.problem_contest_reservations, public.problem_contest_reservation_operations,
                public.problem_contest_reservation_claims TO problem_runtime;
            GRANT UPDATE(operation_id) ON public.problem_contest_reservation_operation_keys TO problem_runtime;
            GRANT UPDATE(revision,current_operation_id) ON public.problem_contest_reservations TO problem_runtime;
        END IF;
        GRANT INSERT,UPDATE,DELETE ON public.problems,public.tags,public.problem_tags,public.test_cases TO problem_runtime;
        GRANT USAGE,SELECT ON SEQUENCE public.problems_id_seq,public.tags_id_seq,public.test_cases_id_seq TO problem_runtime;
        GRANT INSERT ON public.quizzes,public.review_contents,public.content_revisions,public.quiz_revisions,
          public.review_author_admission_locks,public.content_reviews,public.review_admissions,
          public.review_prechecks,public.review_decisions,public.review_reservations,public.review_commands,
          public.review_publication_facts,public.outbox_registry_versions,public.outbox_streams,
          public.outbox_facts,public.outbox_publications TO problem_runtime;
        IF to_regclass('public.review_reference_dispatches') IS NOT NULL THEN
            -- Schema 14. The existing SELECT grant covers these append-only tables.
            GRANT INSERT ON public.problem_testcase_revisions,public.reference_solution_revisions,
                public.problem_review_revisions,public.review_reference_dispatches,
                public.review_reference_claims TO problem_runtime;
        END IF;
        GRANT UPDATE(is_hidden) ON public.quizzes TO problem_runtime;
        GRANT UPDATE(draft_revision_id,public_revision_id,current_review_id) ON public.review_contents TO problem_runtime;
        GRANT UPDATE(state,successful_precheck_id,claimed_by,claimed_at) ON public.content_reviews TO problem_runtime;
        GRANT DELETE ON public.review_reservations TO problem_runtime;
        -- PostgreSQL row locks need an UPDATE privilege. Immutable triggers
        -- reject actual writes to these author, journal and registry bindings.
        GRANT UPDATE(author_id) ON public.review_author_admission_locks TO problem_runtime;
        GRANT UPDATE(review_id) ON public.review_publication_facts TO problem_runtime;
        GRANT UPDATE(fingerprint) ON public.outbox_registry_versions TO problem_runtime;
        GRANT UPDATE(next_sequence) ON public.outbox_streams TO problem_runtime;
        GRANT UPDATE(state,generation,token,owner,expires_at,next_attempt_at,dispatch_generation,
          outcome_generation,dispatch_count,retry_steps,failed_send_count,uncertain_count,
          disposition,reason,partition,broker_offset,published_at) ON public.outbox_publications TO problem_runtime;
        IF to_regclass('public.review_digest_requests') IS NOT NULL THEN
            GRANT INSERT(request_id,caller,purpose,due_seconds,due_nanos,expires_seconds,expires_nanos)
                ON public.review_digest_requests TO problem_runtime;
            GRANT UPDATE(state,snapshot_id,statement_seconds,statement_nanos,observed_seconds,observed_nanos,
                         problem_count,quiz_count,mvcc_snapshot)
                ON public.review_digest_requests TO problem_runtime;
        END IF;
        RETURN;
    END IF;
    IF runtime='auth_runtime' THEN
        IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname='auth_email_recipient_service') THEN
            GRANT CONNECT ON DATABASE auth_db TO auth_email_recipient_service;
            GRANT USAGE ON SCHEMA public TO auth_email_recipient_service;
            GRANT SELECT ON public.goose_db_version TO auth_email_recipient_service;
            GRANT SELECT (id,email,is_active,is_suspended) ON public.users TO auth_email_recipient_service;
        END IF;
        IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname='auth_review_account_service') THEN
            GRANT CONNECT ON DATABASE auth_db TO auth_review_account_service;
            GRANT USAGE ON SCHEMA public TO auth_review_account_service;
            GRANT SELECT ON public.goose_db_version TO auth_review_account_service;
            GRANT SELECT (id,is_active,is_suspended) ON public.users TO auth_review_account_service;
        END IF;
    ELSIF runtime='submission_runtime' THEN
        IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname='submission_review_solve_service') THEN
            GRANT CONNECT ON DATABASE submission_db TO submission_review_solve_service;
            GRANT USAGE ON SCHEMA public TO submission_review_solve_service;
            GRANT SELECT ON public.goose_db_version TO submission_review_solve_service;
            GRANT SELECT (problem_id,user_id,status) ON public.submissions TO submission_review_solve_service;
        END IF;
    END IF;
    FOR rel IN SELECT oid::regclass AS obj, relkind, relname FROM pg_class
               WHERE relnamespace='public'::regnamespace AND relkind IN ('r','S')
    LOOP
        IF rel.relname='goose_db_version' THEN
            EXECUTE format('GRANT SELECT ON %s TO %I',rel.obj,runtime);
        ELSIF runtime='submission_runtime' AND rel.relname='submission_practice_facts' THEN
            GRANT SELECT,INSERT ON public.submission_practice_facts TO submission_runtime;
        ELSIF runtime='submission_runtime' AND rel.relname='submission_practice_cursor' THEN
            GRANT SELECT,UPDATE(last_position) ON public.submission_practice_cursor TO submission_runtime;
        ELSIF rel.relname='goose_db_version_id_seq' THEN
            CONTINUE;
        ELSIF runtime='auth_runtime' AND rel.relname='premium_terms' THEN
            REVOKE ALL ON public.premium_terms FROM auth_runtime, PUBLIC;
            GRANT SELECT,INSERT,UPDATE(term_id,expires_at,reminded,expired) ON public.premium_terms TO auth_runtime;
        ELSIF runtime='auth_runtime' AND rel.relname IN (
            'user_follows','outbox_registry_versions','outbox_streams','outbox_facts',
            'outbox_publications','outbox_recovery_actions'
        ) THEN
            EXECUTE format('REVOKE ALL ON %s FROM auth_runtime, PUBLIC',rel.obj);
            IF rel.relname='user_follows' THEN
                GRANT SELECT,INSERT,DELETE ON public.user_follows TO auth_runtime;
            ELSIF rel.relname<>'outbox_recovery_actions' THEN
                EXECUTE format('GRANT SELECT,INSERT ON %s TO auth_runtime',rel.obj);
                IF rel.relname='outbox_registry_versions' THEN
                    GRANT UPDATE(fingerprint) ON public.outbox_registry_versions TO auth_runtime;
                ELSIF rel.relname='outbox_streams' THEN
                    GRANT UPDATE(next_sequence) ON public.outbox_streams TO auth_runtime;
                ELSIF rel.relname='outbox_publications' THEN
                    GRANT UPDATE(state,generation,token,owner,expires_at,next_attempt_at,dispatch_generation,
                        outcome_generation,dispatch_count,retry_steps,failed_send_count,uncertain_count,
                        disposition,reason,partition,broker_offset,published_at) ON public.outbox_publications TO auth_runtime;
                END IF;
            END IF;
        ELSIF runtime='auth_runtime' AND rel.relname IN (
            'auth_account_state_coverage','auth_account_state_heads','auth_account_state_facts','auth_rating_account_snapshots'
        ) THEN
            -- Only the owning trigger writes history. The optional reader may
            -- freeze evidence but cannot revise it or mutate account state.
            EXECUTE format('REVOKE ALL ON %s FROM auth_runtime, PUBLIC',rel.obj);
            IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname='auth_rating_reader') THEN
                GRANT CONNECT ON DATABASE auth_db TO auth_rating_reader;
                GRANT USAGE ON SCHEMA public TO auth_rating_reader;
                GRANT SELECT ON public.goose_db_version TO auth_rating_reader;
                GRANT SELECT (id,is_active,is_suspended) ON public.users TO auth_rating_reader;
                EXECUTE format('REVOKE ALL ON %s FROM auth_rating_reader',rel.obj);
                IF rel.relname <> 'auth_account_state_heads' THEN
                    EXECUTE format('GRANT SELECT ON %s TO auth_rating_reader',rel.obj);
                END IF;
                IF rel.relname='auth_rating_account_snapshots' THEN
                    GRANT INSERT ON public.auth_rating_account_snapshots TO auth_rating_reader;
                END IF;
            END IF;
        ELSIF runtime='auth_runtime' AND rel.relname='auth_moderator_snapshots' THEN
            REVOKE ALL ON public.auth_moderator_snapshots FROM auth_runtime, PUBLIC;
            REVOKE ALL (request_id,snapshot_id,caller,due_at,page_size,signing_key_id,observed_at,expires_at,
                        member_ids,recipient_count,population_erased_at) ON public.auth_moderator_snapshots FROM auth_runtime, PUBLIC;
            REVOKE ALL ON FUNCTION public.auth_directory_minimize_expired(integer) FROM auth_runtime, PUBLIC;
            IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname='auth_directory_service') THEN
                GRANT CONNECT ON DATABASE auth_db TO auth_directory_service;
                GRANT USAGE ON SCHEMA public TO auth_directory_service;
                GRANT SELECT (id,role,is_active,is_suspended) ON public.users TO auth_directory_service;
                GRANT SELECT ON public.goose_db_version TO auth_directory_service;
                GRANT SELECT,INSERT ON public.auth_moderator_snapshots TO auth_directory_service;
                REVOKE ALL ON FUNCTION public.auth_directory_minimize_expired(integer) FROM auth_directory_service;
            END IF;
        ELSIF rel.relkind='S' THEN
            EXECUTE format('GRANT USAGE,SELECT ON SEQUENCE %s TO %I',rel.obj,runtime);
        ELSE
            EXECUTE format('GRANT SELECT,INSERT,UPDATE,DELETE ON %s TO %I',rel.obj,runtime);
        END IF;
    END LOOP;
END $$;
REVOKE ALL ON FUNCTION astra_control.allow_runtime() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION astra_control.allow_runtime() TO astra_fencer;

CREATE OR REPLACE FUNCTION astra_control.history() RETURNS jsonb
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog AS $$
DECLARE
    history jsonb;
BEGIN
    IF to_regclass('public.goose_db_version') IS NULL THEN RETURN '[]'; END IF;
    SELECT jsonb_agg(jsonb_build_array(version_id,is_applied) ORDER BY id)
        INTO history FROM public.goose_db_version;
    RETURN history;
END $$;
CREATE OR REPLACE FUNCTION astra_control.target_id() RETURNS text
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog AS $$
    SELECT system_identifier::text FROM pg_control_system()
$$;
REVOKE ALL ON FUNCTION astra_control.history(),astra_control.target_id() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION astra_control.history(),astra_control.target_id() TO astra_fencer;

CREATE OR REPLACE FUNCTION astra_control.renew(attempt uuid, valid_until timestamptz) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog AS $$
BEGIN
    UPDATE astra_control.migration_fence SET lease_until=least(deadline,valid_until)
      WHERE operation=attempt AND lock_pid=pg_backend_pid()
        AND lease_until>clock_timestamp() AND deadline>clock_timestamp()
        AND valid_until>clock_timestamp() AND valid_until<=clock_timestamp()+interval '30 seconds';
    IF NOT FOUND THEN RAISE EXCEPTION 'writer lease expired or session changed'; END IF;
END $$;
REVOKE ALL ON FUNCTION astra_control.renew(uuid,timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION astra_control.renew(uuid,timestamptz) TO astra_fencer;

-- Keep the file identities for the verified prefix and for an interrupted
-- attempt outside the service-owned schema. Only the fenced coordinator
-- records hashes, after validating them against the approved OCI artifact.
CREATE TABLE IF NOT EXISTS astra_control.migration_files (
    filename text PRIMARY KEY,
    sha256 text NOT NULL CHECK (sha256 ~ '^[a-f0-9]{64}$'),
    operation uuid NOT NULL
);
REVOKE ALL ON astra_control.migration_files FROM PUBLIC;
GRANT SELECT ON astra_control.migration_files TO astra_fencer;
CREATE OR REPLACE FUNCTION astra_control.record_file(attempt uuid, file_name text, file_hash text)
RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
    IF NOT EXISTS (SELECT FROM astra_control.migration_fence WHERE operation=attempt
                   AND lock_pid=pg_backend_pid() AND deadline>clock_timestamp())
       OR file_name !~ '^[0-9]{5}_[a-z0-9_]+[.]sql$' THEN
        RAISE EXCEPTION 'current migration fence required';
    END IF;
    INSERT INTO astra_control.migration_files VALUES (file_name,file_hash,attempt)
    ON CONFLICT (filename) DO NOTHING;
    IF NOT EXISTS (SELECT FROM astra_control.migration_files WHERE filename=file_name AND sha256=file_hash) THEN
        RAISE EXCEPTION 'previous migration file differs';
    END IF;
END $$;
REVOKE ALL ON FUNCTION astra_control.record_file(uuid,text,text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION astra_control.record_file(uuid,text,text) TO astra_fencer;


-- Only the claimed Submission writer may enroll its mapping transaction in
-- the same deferred check that protects Goose DDL.
\if :{?is_submission}
BEGIN;
-- Aggregate checks only. Both v1 and v2 pin the Submission verdict contract.
CREATE OR REPLACE FUNCTION astra_control.practice_status() RETURNS text
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
    IF current_database()<>'submission_db' THEN RAISE EXCEPTION 'wrong owner'; END IF;
    IF EXISTS (SELECT FROM public.outbox_registry_versions
         WHERE (version,fingerprint) NOT IN (('submission-contest-judged.v1','61094dfbb666fa8788e7972af25e020f5b4f45fe35ad6c90888376dab97383c4'),('submission-judged.v2','bae1cd1fe96b8bf2d37352e430964b3a27d68dc3200c877f95c6745761d20772')))
       OR EXISTS (SELECT FROM public.outbox_streams s
         WHERE producer<>'submission' OR kind<>'submission' OR aggregate_key !~ '^[1-9][0-9]*$'
         OR NOT EXISTS (SELECT FROM public.outbox_registry_versions r
             WHERE r.version=s.mapping_version AND r.fingerprint=s.mapping_fingerprint))
    THEN RETURN 'invalid'; END IF;
    IF EXISTS (SELECT FROM public.submissions WHERE status IN ('PENDING','JUDGING'))
       OR EXISTS (SELECT FROM public.submission_attempts WHERE status IN ('PENDING','JUDGING'))
       OR EXISTS (SELECT FROM public.outbox_messages WHERE status<>'PUBLISHED')
       OR EXISTS (SELECT FROM public.outbox_publications WHERE state<>'PUBLISHED')
    THEN
        IF EXISTS (SELECT FROM public.outbox_streams WHERE mapping_version='submission-contest-judged.v1')
           OR EXISTS (SELECT FROM public.outbox_publications p JOIN public.outbox_facts f ON f.id=p.fact_id
                      WHERE p.state<>'PUBLISHED' AND f.mapping_version<>'submission-judged.v2')
        THEN RETURN 'legacy_busy'; END IF;
        RETURN 'busy';
    END IF;
    IF EXISTS (SELECT FROM public.outbox_streams WHERE mapping_version='submission-contest-judged.v1')
    THEN RETURN 'legacy'; END IF;
    RETURN 'ready';
END $$;
REVOKE ALL ON FUNCTION astra_control.practice_status() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION astra_control.practice_status() TO astra_fencer;
CREATE OR REPLACE FUNCTION astra_control.guard_practice_upgrade() RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
    IF current_database()<>'submission_db' OR session_user !~ '^submission_m_[0-9a-f]{32}$'
       OR pg_is_in_recovery() OR NOT EXISTS (SELECT FROM pg_stat_ssl WHERE pid=pg_backend_pid() AND ssl)
    THEN RAISE EXCEPTION 'invalid practice writer'; END IF;
    PERFORM astra_control.assert_holder(session_user);
    INSERT INTO astra_control.commit_checks VALUES(session_user);
END $$;
REVOKE ALL ON FUNCTION astra_control.guard_practice_upgrade() FROM PUBLIC;
GRANT USAGE ON SCHEMA astra_control TO submission_owner;
GRANT EXECUTE ON FUNCTION astra_control.guard_practice_upgrade() TO submission_owner;
COMMIT;
\endif
