\set ON_ERROR_STOP on

CREATE FUNCTION require_fixture(condition boolean, test_name text) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    IF condition IS DISTINCT FROM true THEN
        RAISE EXCEPTION 'contest fixture failed: %', test_name;
    END IF;
END;
$$;

BEGIN;
INSERT INTO contests VALUES ('00000000-0000-4000-8000-000000000001', 1, '{}');
INSERT INTO contest_schedules VALUES (
    '00000000-0000-4000-8000-000000000001', 1,
    '{"Revision":1,"StartsAt":"2030-01-01T12:00:00.123456789Z"}'
);
INSERT INTO contest_registrations VALUES (
    '00000000-0000-4000-8000-000000000001', '00000000-0000-4000-8000-000000000002',
    '00000000-0000-4000-8000-000000000003', '{}'
);
INSERT INTO contest_reminders (contest_id, revision, user_id, reminder_id, fact_id, body) VALUES (
    '00000000-0000-4000-8000-000000000001', 1, '00000000-0000-4000-8000-000000000002',
    '00000000-0000-4000-8000-000000000004', '00000000-0000-4000-8000-000000000005', '{}'
);
INSERT INTO contest_reminder_slots VALUES
    ('00000000-0000-4000-8000-000000000004', 'email', '{}'),
    ('00000000-0000-4000-8000-000000000004', 'in_app', '{}');
COMMIT;

SELECT require_fixture(
    (SELECT count(*) = 2 FROM contest_reminder_slots),
    'independent channel keys'
);

DO $$
BEGIN
    BEGIN
        INSERT INTO contest_reminders (contest_id, revision, user_id, reminder_id, fact_id, body) VALUES (
            '00000000-0000-4000-8000-000000000001', 1, '00000000-0000-4000-8000-000000000002',
            '00000000-0000-4000-8000-000000000014', '00000000-0000-4000-8000-000000000015', '{}'
        );
        RAISE EXCEPTION 'duplicate logical reminder admitted';
    EXCEPTION WHEN unique_violation THEN
        NULL;
    END;

    BEGIN
        UPDATE contest_schedules SET body = '{}';
        RAISE EXCEPTION 'schedule evidence changed';
    EXCEPTION WHEN SQLSTATE '55000' THEN
        PERFORM require_fixture(SQLERRM = 'contest evidence is immutable', 'sanitized storage guard');
    END;
END;
$$;

BEGIN;
INSERT INTO contest_reminder_attempts VALUES (
    '00000000-0000-4000-8000-000000000006', '00000000-0000-4000-8000-000000000001',
    '00000000-0000-4000-8000-000000000004', 'email', '{"WorkerFence":"test-fence"}'
);
INSERT INTO contest_reminder_decisions VALUES (
    '00000000-0000-4000-8000-000000000006', 1, '{"Class":"deferred_no_grant"}'
);
ROLLBACK;

SELECT require_fixture(
    (SELECT count(*) = 0 FROM contest_reminder_attempts)
    AND (SELECT count(*) = 0 FROM contest_reminder_decisions),
    'atomic rollback erases uncommitted attempt and decision'
);

BEGIN;
INSERT INTO contest_reminder_attempts VALUES
    ('00000000-0000-4000-8000-000000000006', '00000000-0000-4000-8000-000000000001',
     '00000000-0000-4000-8000-000000000004', 'email', '{"WorkerFence":"test-fence"}'),
    ('00000000-0000-4000-8000-000000000007', '00000000-0000-4000-8000-000000000001',
     '00000000-0000-4000-8000-000000000099', 'in_app', '{}');
INSERT INTO contest_reminder_decisions VALUES (
    '00000000-0000-4000-8000-000000000006', 1, '{"Class":"deferred_no_grant"}'
);
INSERT INTO contest_reminder_decisions VALUES
    ('00000000-0000-4000-8000-000000000006', 2,
     '{"Class":"granted","Grant":{"NotAfter":"2030-01-01T12:00:00.123456789Z"}}'),
    ('00000000-0000-4000-8000-000000000007', 1, '{"Class":"closed_no_grant"}');
DO $$
BEGIN
    BEGIN
        INSERT INTO contest_reminder_attempts VALUES (
            '00000000-0000-4000-8000-000000000008', '00000000-0000-4000-8000-000000000001',
            '00000000-0000-4000-8000-000000000004', 'email', '{}'
        );
        INSERT INTO contest_reminder_decisions VALUES (
            '00000000-0000-4000-8000-000000000008', 1, '{"Class":"granted"}'
        );
        RAISE EXCEPTION 'competing outstanding grant admitted';
    EXCEPTION WHEN check_violation THEN
        PERFORM require_fixture(SQLERRM = 'contest grant already outstanding', 'same-channel grant exclusion');
    END;
END;
$$;
INSERT INTO contest_reminder_attempts VALUES (
    '00000000-0000-4000-8000-000000000009', '00000000-0000-4000-8000-000000000001',
    '00000000-0000-4000-8000-000000000004', 'in_app', '{}'
);
INSERT INTO contest_reminder_decisions VALUES (
    '00000000-0000-4000-8000-000000000009', 1, '{"Class":"granted"}'
);
INSERT INTO contest_reminder_outcomes VALUES
    ('00000000-0000-4000-8000-000000000006', 1, '{"Report":{"Kind":"relay_accepted"}}');
INSERT INTO contest_schedules VALUES (
    '00000000-0000-4000-8000-000000000001', 2,
    '{"Revision":2,"StartsAt":"2030-01-01T13:00:00Z"}'
);
UPDATE contests SET current_revision = 2;
COMMIT;

SELECT require_fixture(
    (SELECT body ->> 'StartsAt' = '2030-01-01T12:00:00.123456789Z'
       FROM contest_schedules WHERE revision = 1)
    AND (SELECT body #>> '{Grant,NotAfter}' = '2030-01-01T12:00:00.123456789Z'
           FROM contest_reminder_decisions WHERE revision = 2),
    'revision and grant timestamps retain original precision after reschedule'
);
SELECT require_fixture(
    (SELECT d.revision = 2 AND o.revision = 1 AND o.body #>> '{Report,Kind}' = 'relay_accepted'
       FROM contest_reminder_decisions d JOIN contest_reminder_outcomes o USING (attempt_id)
      WHERE d.revision = 2)
    AND (SELECT body ->> 'Class' = 'closed_no_grant'
           FROM contest_reminder_decisions WHERE attempt_id = '00000000-0000-4000-8000-000000000007'),
    'independently revisioned outcome and seal evidence can be read back after commit'
);

DO $$
BEGIN
    BEGIN
        UPDATE contest_reminder_attempts SET binding = '{}';
        RAISE EXCEPTION 'attempt binding changed';
    EXCEPTION WHEN SQLSTATE '55000' THEN
        NULL;
    END;
    BEGIN
        UPDATE contest_reminder_decisions SET body = '{}' WHERE revision = 2;
        RAISE EXCEPTION 'grant changed';
    EXCEPTION WHEN SQLSTATE '55000' THEN
        NULL;
    END;
    BEGIN
        DELETE FROM contest_reminder_decisions WHERE body ->> 'Class' = 'closed_no_grant';
        RAISE EXCEPTION 'seal disappeared';
    EXCEPTION WHEN SQLSTATE '55000' THEN
        NULL;
    END;
    BEGIN
        INSERT INTO contest_reminder_decisions VALUES (
            '00000000-0000-4000-8000-000000000007', 2, '{"Class":"deferred_no_grant"}'
        );
        RAISE EXCEPTION 'sealed attempt accepted new evidence';
    EXCEPTION WHEN check_violation THEN
        PERFORM require_fixture(SQLERRM = 'invalid contest decision revision', 'terminal seal append guard');
    END;
    BEGIN
        UPDATE contest_reminder_outcomes SET body = '{}';
        RAISE EXCEPTION 'outcome changed';
    EXCEPTION WHEN SQLSTATE '55000' THEN
        NULL;
    END;
END;
$$;
