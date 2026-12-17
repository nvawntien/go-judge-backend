-- CANDIDATE ONLY: not in services/auth/migrations; not promoted or executed.
-- Requires independent owning schema/grant/catalog/startup-version review first.
-- +goose Up
CREATE INDEX auth_users_digest_eligible ON users(id)
 WHERE is_active IS TRUE AND is_suspended IS FALSE AND role IN ('moderator','admin');
CREATE TABLE auth_moderator_snapshots (
 request_id uuid PRIMARY KEY,
 snapshot_id uuid NOT NULL UNIQUE,
 caller text NOT NULL CHECK(length(caller) BETWEEN 1 AND 256),
 due_at timestamptz NOT NULL,
 page_size integer NOT NULL CHECK(page_size BETWEEN 1 AND 100),
 signing_key_id text NOT NULL CHECK(signing_key_id ~ '^[0-9a-f]{64}$'),
 observed_at timestamptz NOT NULL,
 expires_at timestamptz NOT NULL,
 member_ids uuid[] NOT NULL,
 recipient_count integer NOT NULL CHECK(recipient_count BETWEEN 0 AND 100*page_size),
 population_erased_at timestamptz,
 CHECK((due_at AT TIME ZONE 'Asia/Ho_Chi_Minh')::time=time '09:00'),
 CHECK(expires_at=due_at+interval '15 minutes'),
 CHECK(due_at<=observed_at AND observed_at<expires_at),
 CHECK(cardinality(member_ids)<=100*page_size),
 CHECK((population_erased_at IS NULL AND cardinality(member_ids)=recipient_count)
 OR (population_erased_at IS NOT NULL AND population_erased_at>=expires_at AND cardinality(member_ids)=0)),
 CHECK(array_position(member_ids,NULL) IS NULL)
);
CREATE INDEX auth_moderator_snapshots_capacity ON auth_moderator_snapshots(caller,due_at);
REVOKE ALL ON auth_moderator_snapshots FROM PUBLIC;
-- +goose StatementBegin
CREATE FUNCTION auth_directory_population_valid() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 -- Only the table-owning security-definer maintenance function may erase an
 -- expired population. No session GUC, runtime role or caller assertion grants it.
 IF TG_OP='UPDATE' AND OLD.population_erased_at IS NULL
 AND OLD.expires_at<=clock_timestamp() AND NEW.population_erased_at>=OLD.expires_at
 AND NEW.population_erased_at<=clock_timestamp() AND cardinality(NEW.member_ids)=0
 AND (to_jsonb(NEW)-'member_ids'-'population_erased_at')=(to_jsonb(OLD)-'member_ids'-'population_erased_at')
 AND EXISTS(SELECT FROM pg_class c JOIN pg_roles r ON r.oid=c.relowner WHERE c.oid=TG_RELID AND r.rolname=current_user)
 THEN RETURN NEW; END IF;
 IF TG_OP<>'INSERT' OR NEW.population_erased_at IS NOT NULL THEN RAISE EXCEPTION 'directory evidence immutable' USING ERRCODE='23514'; END IF;
 IF cardinality(NEW.member_ids)>0 AND (array_ndims(NEW.member_ids) IS DISTINCT FROM 1
 OR NEW.member_ids IS DISTINCT FROM ARRAY(SELECT DISTINCT id FROM unnest(NEW.member_ids) id ORDER BY id)
 OR '00000000-0000-0000-0000-000000000000'::uuid=ANY(NEW.member_ids)) THEN
  RAISE EXCEPTION 'invalid directory population' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER auth_directory_immutable BEFORE INSERT OR UPDATE OR DELETE ON auth_moderator_snapshots
 FOR EACH ROW EXECUTE FUNCTION auth_directory_population_valid();
-- +goose StatementBegin
CREATE FUNCTION auth_directory_minimize_expired(p_limit integer) RETURNS integer
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,public AS $$
DECLARE affected integer;
BEGIN
 IF p_limit<1 OR p_limit>1000 OR p_limit IS NULL THEN RAISE EXCEPTION 'invalid maintenance bound' USING ERRCODE='22023'; END IF;
 WITH expired AS (SELECT request_id FROM public.auth_moderator_snapshots
  WHERE expires_at<=clock_timestamp() AND population_erased_at IS NULL
  ORDER BY expires_at,request_id FOR UPDATE SKIP LOCKED LIMIT p_limit)
 UPDATE public.auth_moderator_snapshots s SET member_ids=ARRAY[]::uuid[],population_erased_at=clock_timestamp()
 FROM expired e WHERE s.request_id=e.request_id;
 GET DIAGNOSTICS affected=ROW_COUNT; RETURN affected;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION auth_directory_minimize_expired(integer) FROM PUBLIC;
-- Only a separately approved maintenance identity may receive EXECUTE; runtime
-- receives no membership or function access. Header tombstones remain immutable,
-- count toward the retained cap, and are never deleted/reused. No job activated.
-- +goose Down
DROP TABLE auth_moderator_snapshots;
DROP FUNCTION auth_directory_minimize_expired(integer);
DROP FUNCTION auth_directory_population_valid();
DROP INDEX auth_users_digest_eligible;
