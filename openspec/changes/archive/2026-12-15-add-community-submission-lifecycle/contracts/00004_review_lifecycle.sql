-- UNPROMOTED STORAGE CANDIDATE ONLY: reserves no Goose version.
-- problem_db; LCQ-D03/D05/D07/D08/D09 dormant authority, PR114:7592075248.
-- Partial immutable storage foundation. No reviews, admission, command ledger,
-- backfill, public pointers, writer cutover or digest coverage is established.
-- Apply only in a separately authorized owning fixture. Runtime must be a
-- non-owner without DDL, trigger bypass, replication-role or TRUNCATE rights.
-- +goose Up
CREATE TABLE public.quizzes (
    id uuid PRIMARY KEY CHECK (id <> '00000000-0000-0000-0000-000000000000'),
    author_id uuid NOT NULL CHECK (author_id <> '00000000-0000-0000-0000-000000000000'),
    track text NOT NULL CHECK (track = 'dsa'),
    deleted_at timestamptz,
    UNIQUE (id, author_id, track)
);

CREATE TABLE public.review_contents (
    id uuid PRIMARY KEY CHECK (id <> '00000000-0000-0000-0000-000000000000'),
    kind text NOT NULL CHECK (kind IN ('problem', 'quiz')),
    problem_id bigint UNIQUE REFERENCES public.problems(id),
    quiz_id uuid UNIQUE,
    author_id uuid NOT NULL CHECK (author_id <> '00000000-0000-0000-0000-000000000000'),
    track text NOT NULL CHECK (track = 'dsa'),
    CHECK ((kind = 'problem' AND problem_id IS NOT NULL AND problem_id > 0 AND quiz_id IS NULL)
        OR (kind = 'quiz' AND problem_id IS NULL AND quiz_id IS NOT NULL)),
    FOREIGN KEY (quiz_id, author_id, track) REFERENCES public.quizzes(id, author_id, track),
    UNIQUE (id, kind),
    UNIQUE (id, problem_id)
);

-- Problem identity is legacy varchar. Reject malformed/mismatched identity;
-- never silently normalize ownership or infer review history during backfill.
-- Complete participation of legacy writers remains a separate cutover gate.
-- +goose StatementBegin
CREATE FUNCTION public.validate_review_content_owner() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF NEW.kind = 'problem' AND NOT EXISTS (
        SELECT 1 FROM public.problems p WHERE p.id = NEW.problem_id
        AND p.author_id = NEW.author_id::text AND p.track = NEW.track
    ) THEN
        RAISE EXCEPTION 'review content owning identity mismatch';
    END IF;
    RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER review_content_owner BEFORE INSERT ON public.review_contents
FOR EACH ROW EXECUTE FUNCTION public.validate_review_content_owner();

CREATE TABLE public.content_revisions (
    id uuid PRIMARY KEY CHECK (id <> '00000000-0000-0000-0000-000000000000'),
    content_id uuid NOT NULL,
    kind text NOT NULL,
    revision_number bigint NOT NULL CHECK (revision_number > 0),
    FOREIGN KEY (content_id, kind) REFERENCES public.review_contents(id, kind),
    UNIQUE (content_id, revision_number),
    UNIQUE (content_id, id),
    UNIQUE (id, kind)
);

-- Exact Unicode White_Space set used by Go strings.TrimSpace. Direct SQL
-- writes must already be canonical; only the application normalizes input.
-- +goose StatementBegin
CREATE FUNCTION public.review_trim_text(value text) RETURNS text
LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE SET search_path = pg_catalog AS $$
    SELECT btrim(value, U&'\0009\000A\000B\000C\000D\0020\0085\00A0\1680\2000\2001\2002\2003\2004\2005\2006\2007\2008\2009\200A\2028\2029\202F\205F\3000')
$$;
-- +goose StatementEnd
CREATE TABLE public.quiz_revisions (
    revision_id uuid PRIMARY KEY,
    kind text NOT NULL DEFAULT 'quiz' CHECK (kind = 'quiz'),
    validator_revision text NOT NULL CHECK (validator_revision = 'quiz-v1'),
    question text NOT NULL CHECK (octet_length(question) BETWEEN 1 AND 16384 AND question !~ '^[[:space:]]*$'),
    options text[] NOT NULL,
    correct_option integer NOT NULL CHECK (correct_option BETWEEN 1 AND 4),
    explanation text NOT NULL CHECK (octet_length(explanation) BETWEEN 1 AND 65536 AND explanation !~ '^[[:space:]]*$'),
    FOREIGN KEY (revision_id, kind) REFERENCES public.content_revisions(id, kind),
    CHECK (question = public.review_trim_text(question) AND explanation = public.review_trim_text(explanation)),
    CHECK (options[1] = public.review_trim_text(options[1]) AND options[2] = public.review_trim_text(options[2])
       AND options[3] = public.review_trim_text(options[3]) AND options[4] = public.review_trim_text(options[4])),
    CHECK (array_ndims(options) = 1 AND array_lower(options, 1) = 1 AND cardinality(options) = 4),
    CHECK (options[1] IS NOT NULL AND options[2] IS NOT NULL AND options[3] IS NOT NULL AND options[4] IS NOT NULL),
    CHECK (octet_length(options[1]) BETWEEN 1 AND 4096 AND octet_length(options[2]) BETWEEN 1 AND 4096
       AND octet_length(options[3]) BETWEEN 1 AND 4096 AND octet_length(options[4]) BETWEEN 1 AND 4096),
    CHECK (options[1] !~ '^[[:space:]]*$' AND options[2] !~ '^[[:space:]]*$'
       AND options[3] !~ '^[[:space:]]*$' AND options[4] !~ '^[[:space:]]*$'),
    CHECK (options[1] <> options[2] AND options[1] <> options[3] AND options[1] <> options[4]
       AND options[2] <> options[3] AND options[2] <> options[4] AND options[3] <> options[4])
);

CREATE TABLE public.problem_testcase_revisions (
    id uuid PRIMARY KEY CHECK (id <> '00000000-0000-0000-0000-000000000000'),
    problem_id bigint NOT NULL REFERENCES public.problems(id),
    object_key text NOT NULL CHECK (length(object_key) > 0),
    checksum text NOT NULL CHECK (checksum ~ '^[0-9a-f]{64}$'),
    test_count bigint NOT NULL CHECK (test_count > 0),
    policy_version text NOT NULL CHECK (length(policy_version) > 0),
    UNIQUE (problem_id, id),
    UNIQUE (object_key)
);

CREATE TABLE public.reference_solution_revisions (
    id uuid PRIMARY KEY CHECK (id <> '00000000-0000-0000-0000-000000000000'),
    content_id uuid NOT NULL,
    problem_id bigint NOT NULL,
    language text NOT NULL CHECK (length(language) > 0),
    source text NOT NULL CHECK (length(source) > 0),
    source_sha256 text NOT NULL CHECK (source_sha256 ~ '^[0-9a-f]{64}$'),
    policy_version text NOT NULL CHECK (length(policy_version) > 0),
    FOREIGN KEY (content_id, problem_id) REFERENCES public.review_contents(id, problem_id),
    UNIQUE (content_id, id),
    UNIQUE (problem_id, id)
);

CREATE TABLE public.problem_review_revisions (
    revision_id uuid PRIMARY KEY,
    content_id uuid NOT NULL,
    problem_id bigint NOT NULL,
    kind text NOT NULL DEFAULT 'problem' CHECK (kind = 'problem'),
    statement text NOT NULL CHECK (length(statement) > 0),
    metadata jsonb NOT NULL CHECK (jsonb_typeof(metadata) = 'object'),
    dataset_id uuid NOT NULL,
    reference_solution_revision_id uuid NOT NULL,
    FOREIGN KEY (content_id, revision_id) REFERENCES public.content_revisions(content_id, id),
    FOREIGN KEY (revision_id, kind) REFERENCES public.content_revisions(id, kind),
    FOREIGN KEY (content_id, problem_id) REFERENCES public.review_contents(id, problem_id),
    FOREIGN KEY (problem_id, dataset_id) REFERENCES public.problem_testcase_revisions(problem_id, id),
    FOREIGN KEY (content_id, reference_solution_revision_id) REFERENCES public.reference_solution_revisions(content_id, id)
);

-- Guard all immutable storage against UPDATE/DELETE and statement TRUNCATE.
-- No SECURITY DEFINER and no caller-controlled search path/clock are used.
-- +goose StatementBegin
CREATE FUNCTION public.deny_review_revision_mutation() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    RAISE EXCEPTION 'review revision identity and payload are immutable';
END $$;
-- +goose StatementEnd
-- +goose StatementBegin
DO $$
DECLARE target text;
BEGIN
    FOREACH target IN ARRAY ARRAY['review_contents', 'content_revisions', 'quiz_revisions',
        'problem_testcase_revisions', 'reference_solution_revisions', 'problem_review_revisions']
    LOOP
        EXECUTE format('CREATE TRIGGER review_revision_immutable BEFORE UPDATE OR DELETE ON public.%I FOR EACH ROW EXECUTE FUNCTION public.deny_review_revision_mutation()', target);
        EXECUTE format('CREATE TRIGGER review_revision_no_truncate BEFORE TRUNCATE ON public.%I FOR EACH STATEMENT EXECUTE FUNCTION public.deny_review_revision_mutation()', target);
    END LOOP;
END $$;
-- +goose StatementEnd

-- Quiz deletion is a retained soft-delete; identity/author/track cannot change.
-- +goose StatementBegin
CREATE FUNCTION public.guard_quiz_identity() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    IF TG_OP IN ('DELETE', 'TRUNCATE') THEN
        RAISE EXCEPTION 'quiz identity is retained';
    END IF;
    IF (NEW.id, NEW.author_id, NEW.track) IS DISTINCT FROM (OLD.id, OLD.author_id, OLD.track)
       OR OLD.deleted_at IS NOT NULL THEN
        RAISE EXCEPTION 'quiz identity is immutable';
    END IF;
    RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER quiz_identity_immutable BEFORE UPDATE OR DELETE ON public.quizzes
FOR EACH ROW EXECUTE FUNCTION public.guard_quiz_identity();
CREATE TRIGGER quiz_identity_no_truncate BEFORE TRUNCATE ON public.quizzes
FOR EACH STATEMENT EXECUTE FUNCTION public.guard_quiz_identity();

-- No Down: retained immutable revisions require an explicit reviewed recovery
-- plan; this dormant candidate is neither installed nor an allocated migration.
