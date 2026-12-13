-- Fixture-only synthetic ties for actual cutoff/revision query semantics.
INSERT INTO public.auth_account_state_facts (user_id,revision,effective_at,present,active,suspended)
SELECT '99999999-9999-4999-8999-999999999992'::uuid,2,started_at,true,true,true
FROM public.auth_account_state_coverage
UNION ALL
SELECT '99999999-9999-4999-8999-999999999992'::uuid,3,started_at,true,true,false
FROM public.auth_account_state_coverage;
UPDATE public.auth_account_state_heads SET revision=3
WHERE user_id='99999999-9999-4999-8999-999999999992';
-- Combined public fixture writer is NOT allowed to alter/read journal internals.
REVOKE ALL ON public.auth_account_state_heads,public.auth_account_state_facts,
public.auth_account_state_coverage,public.auth_rating_account_snapshots FROM membership_fixture;
-- Dedicated observer role; fixed credentials are ONLY for this disposable test DB.
CREATE ROLE auth_history_fixture LOGIN PASSWORD 'history_fixture';
ALTER ROLE auth_history_fixture SET statement_timeout = '750ms';
ALTER ROLE auth_history_fixture SET idle_in_transaction_session_timeout = '750ms';
GRANT CONNECT ON DATABASE auth_membership_test TO auth_history_fixture;
GRANT USAGE ON SCHEMA public TO auth_history_fixture;
GRANT SELECT ON public.auth_account_state_facts,public.auth_account_state_coverage,
public.auth_rating_account_snapshots TO auth_history_fixture;
GRANT INSERT ON public.auth_rating_account_snapshots TO auth_history_fixture;
