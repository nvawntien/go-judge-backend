package postgres

import (
	"context"
	"database/sql"
	"errors"

	"go-judge-system/pkg/schema"
)

var errCommunityRuntimeSchema = errors.New("Problem community schema or runtime grants unavailable")

// VerifyCommunityRuntimeSchema is called by the owning executable before it
// registers contributor, moderation or relay paths.
func VerifyCommunityRuntimeSchema(ctx context.Context, db *sql.DB) error {
	version := schema.ProblemRuntimeVersion()
	if db == nil || schema.VerifyVersion(ctx, db, "problem_db", version) != nil {
		return errCommunityRuntimeSchema
	}
	var valid bool
	if err := db.QueryRowContext(ctx, communityRuntimeCatalogSQL).Scan(&valid); err != nil || !valid {
		return errCommunityRuntimeSchema
	}
	if version == 14 {
		if err := db.QueryRowContext(ctx, referenceRuntimeCatalogSQL).Scan(&valid); err != nil || !valid {
			return errCommunityRuntimeSchema
		}
	}
	return nil
}

// Managed catalog/prefix fingerprints are checked by release before the runtime
// grant is issued. Check effective role privileges and required trigger state
// again here so role inheritance and trigger drift fail closed at app startup.
const communityRuntimeCatalogSQL = `
WITH required_trigger(tab, trigger_name) AS (VALUES
 ('review_contents','review_content_identity'), ('content_reviews','review_cycle_guard'),
 ('content_reviews','review_cycle_integrity'), ('review_reservations','review_reservation_guard'),
 ('review_publication_facts','review_fact_immutable'), ('review_publication_facts','review_fact_no_truncate'),
 ('outbox_registry_versions','review_outbox_registry_immutable'),
 ('outbox_registry_versions','review_outbox_registry_no_truncate')
), required_insert(tab) AS (VALUES
 ('quizzes'), ('review_contents'), ('content_revisions'), ('quiz_revisions'),
 ('review_author_admission_locks'), ('content_reviews'), ('review_admissions'),
 ('review_prechecks'), ('review_decisions'), ('review_reservations'), ('review_commands'),
 ('review_publication_facts'), ('outbox_registry_versions'), ('outbox_streams'), ('outbox_facts'), ('outbox_publications')
), required_update(tab, col) AS (VALUES
 ('quizzes','is_hidden'), ('review_contents','draft_revision_id'), ('review_contents','current_review_id'),
 ('review_contents','public_revision_id'),
 ('content_reviews','state'), ('content_reviews','successful_precheck_id'), ('content_reviews','claimed_by'),
 ('content_reviews','claimed_at'), ('review_author_admission_locks','author_id'),
 ('review_publication_facts','review_id'), ('outbox_registry_versions','fingerprint'),
 ('outbox_streams','next_sequence'), ('outbox_publications','state'), ('outbox_publications','generation'),
 ('outbox_publications','token'), ('outbox_publications','owner'), ('outbox_publications','expires_at'),
 ('outbox_publications','next_attempt_at'), ('outbox_publications','dispatch_generation'),
 ('outbox_publications','outcome_generation'), ('outbox_publications','dispatch_count'),
 ('outbox_publications','retry_steps'), ('outbox_publications','failed_send_count'), ('outbox_publications','uncertain_count'),
 ('outbox_publications','disposition'), ('outbox_publications','reason'), ('outbox_publications','partition'),
 ('outbox_publications','broker_offset'), ('outbox_publications','published_at')
)
SELECT NOT r.rolsuper AND NOT r.rolcreaterole AND NOT r.rolcreatedb AND NOT r.rolreplication AND NOT r.rolbypassrls
 AND current_user=session_user AND NOT has_schema_privilege(current_user,'public','CREATE')
 AND NOT has_database_privilege(current_user,current_database(),'CREATE')
 AND NOT EXISTS(SELECT FROM pg_roles p WHERE pg_has_role(current_user,p.oid,'MEMBER')
   AND (p.rolsuper OR p.rolcreaterole OR p.rolcreatedb OR p.rolreplication OR p.rolbypassrls OR left(p.rolname,3)='pg_'))
 AND NOT EXISTS(SELECT FROM pg_class c WHERE c.relnamespace='public'::regnamespace AND
   (pg_has_role(current_user,c.relowner,'MEMBER') OR
    (c.relkind IN ('r','p') AND has_table_privilege(current_user,c.oid,'TRUNCATE,TRIGGER'))))
 AND NOT EXISTS(SELECT FROM required_trigger x WHERE NOT EXISTS(
   SELECT FROM pg_trigger t WHERE t.tgrelid=to_regclass('public.'||x.tab)
    AND t.tgname=x.trigger_name AND t.tgenabled IN ('O','A')))
 AND NOT EXISTS(SELECT FROM required_insert x WHERE NOT
   has_table_privilege(current_user,'public.'||x.tab,'SELECT') OR NOT has_table_privilege(current_user,'public.'||x.tab,'INSERT'))
 AND NOT EXISTS(SELECT FROM required_update x WHERE NOT has_column_privilege(current_user,'public.'||x.tab,x.col,'UPDATE'))
 AND has_table_privilege(current_user,'public.review_reservations','DELETE')
 AND NOT has_table_privilege(current_user,'public.goose_db_version','INSERT,UPDATE,DELETE')
 AND NOT has_table_privilege(current_user,'public.review_legacy_publications','INSERT,UPDATE,DELETE')
 AND NOT has_any_column_privilege(current_user,'public.review_legacy_publications','INSERT,UPDATE')
 AND NOT has_any_column_privilege(current_user,'public.quiz_revisions','UPDATE')
 AND NOT has_any_column_privilege(current_user,'public.outbox_facts','UPDATE')
 AND NOT has_column_privilege(current_user,'public.outbox_publications','payload','UPDATE')
FROM pg_roles r WHERE r.rolname=current_user`

// A reference worker must never start with mutable evidence or a disabled publication guard.
const referenceRuntimeCatalogSQL = `
WITH evidence(tab, immutable, no_truncate) AS (VALUES
 ('problem_testcase_revisions','review_revision_immutable','review_revision_no_truncate'),
 ('reference_solution_revisions','review_revision_immutable','review_revision_no_truncate'),
 ('problem_review_revisions','review_revision_immutable','review_revision_no_truncate'),
 ('review_reference_dispatches','reference_dispatch_immutable','reference_dispatch_no_truncate'),
 ('review_reference_claims','reference_claim_immutable','reference_claim_no_truncate')
)
SELECT NOT EXISTS (
 SELECT FROM evidence e WHERE
   NOT has_table_privilege(current_user,'public.'||e.tab,'SELECT')
   OR NOT has_table_privilege(current_user,'public.'||e.tab,'INSERT')
   OR has_any_column_privilege(current_user,'public.'||e.tab,'UPDATE')
   OR has_table_privilege(current_user,'public.'||e.tab,'DELETE,TRUNCATE,TRIGGER')
   OR 2 <> (SELECT count(*) FROM pg_trigger t WHERE t.tgrelid=to_regclass('public.'||e.tab)
             AND t.tgname IN (e.immutable,e.no_truncate) AND t.tgenabled IN ('O','A'))
) AND EXISTS (SELECT FROM pg_trigger WHERE tgrelid='public.problems'::regclass
              AND tgname='coding_publication_guard' AND tgenabled IN ('O','A'))`
