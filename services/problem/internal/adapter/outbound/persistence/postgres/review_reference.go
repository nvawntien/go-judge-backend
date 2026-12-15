package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"go-judge-system/pkg/judge"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/application/usecase/community"
	d "go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// Pin the execution policy at admission. Neither claim nor replay consults
// mutable problem limits or the active public testcase version.
func dispatchReference(ctx context.Context, tx *sql.Tx, command string, current community.Review, submitted time.Time) error {
	f := current.Binding
	b := judge.ReferenceBinding{Policy: judge.ReferencePolicy, CommandID: command, AuthorID: current.AuthorID, ContentID: f.ContentID, ReviewID: f.ReviewID, RevisionID: f.RevisionID, DatasetID: f.DatasetID, SolutionID: f.ReferenceSolutionRevisionID, DeadlineUnixMillis: submitted.Add(30 * time.Second).UnixMilli()}
	var limit float64
	var memory int
	var source string
	err := tx.QueryRowContext(ctx, `SELECT p.id,p.time_limit,p.memory_limit,pr.metadata->>'reference_attempt_id',pr.metadata->>'dataset_version',
 ds.checksum,ds.test_count,sol.source_sha256,sol.language,sol.source
 FROM public.problem_review_revisions pr
 JOIN public.problems p ON p.id=pr.problem_id
 JOIN public.problem_testcase_revisions ds ON ds.id=pr.dataset_id AND ds.problem_id=p.id
 JOIN public.reference_solution_revisions sol ON sol.id=pr.reference_solution_revision_id AND sol.content_id=pr.content_id AND sol.problem_id=p.id
 WHERE pr.revision_id=$1 AND pr.content_id=$2 AND ds.id=$3 AND sol.id=$4 AND ds.policy_version=$5 AND sol.policy_version=$5`,
		b.RevisionID, b.ContentID, b.DatasetID, b.SolutionID, b.Policy).Scan(&b.ProblemID, &limit, &memory, &b.AttemptID, &b.Version, &b.DatasetSHA256, &b.TestCount, &b.SourceSHA256, &b.Language, &source)
	if errors.Is(err, sql.ErrNoRows) {
		return d.ErrInvalid
	}
	if err != nil {
		return reviewUnitError(ctx, err)
	}
	b.Language = strings.ToUpper(b.Language)
	b.TimeLimitMS = judge.ProblemTimeLimitMS(limit)
	b.MemoryLimitKB = judge.ProblemMemoryLimitKB(memory)
	digest, err := b.Digest()
	if err != nil || !b.MatchesSource(source) {
		return d.ErrInvalid
	}
	raw, err := json.Marshal(b)
	if err != nil {
		return d.ErrInvalid
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO public.review_reference_dispatches(attempt_id,review_id,binding,digest,deadline)
 VALUES($1,$2,$3,$4,$5)`, b.AttemptID, b.ReviewID, string(raw), digest, time.UnixMilli(b.DeadlineUnixMillis))
	if err != nil {
		return reviewUnitError(ctx, err)
	}
	return nil
}

// The insert is the permanent execution fence. An uncertain commit cannot
// return a claim and the owner never reclaims an existing attempt.
func (s *CodingCompletions) ClaimReference(ctx context.Context) (*outbound.FrozenReference, error) {
	ctx, cancel := context.WithTimeout(ctx, reviewUnitBudget)
	defer cancel()
	tx, err := s.unit.primary.BeginTx(ctx, nil)
	if err != nil {
		return nil, d.ErrUnavailable
	}
	defer tx.Rollback()
	var out outbound.FrozenReference
	var raw []byte
	var source, dataset string
	err = tx.QueryRowContext(ctx, `SELECT j.binding,j.digest,sol.source,ds.object_key,sol.source_sha256,ds.checksum
 FROM public.review_reference_dispatches j
 JOIN public.content_reviews r ON r.id=j.review_id AND r.state='precheck' AND r.kind='problem'
 JOIN public.review_contents c ON c.id=r.content_id AND c.draft_revision_id=r.revision_id AND c.current_review_id=r.id
 JOIN public.problems p ON p.id=c.problem_id AND p.author_id=c.author_id::text AND p.track=c.track AND p.is_hidden AND p.deleted_at IS NULL
 JOIN public.review_reservations held ON held.review_id=r.id AND held.author_id=c.author_id
 JOIN public.reference_solution_revisions sol ON sol.id=r.reference_solution_revision_id AND sol.content_id=c.id AND sol.problem_id=p.id
 JOIN public.problem_testcase_revisions ds ON ds.id=r.dataset_id AND ds.problem_id=p.id
 WHERE j.deadline>clock_timestamp() AND NOT EXISTS (SELECT FROM public.review_reference_claims k WHERE k.attempt_id=j.attempt_id)
 AND r.revision_id::text=j.binding->>'RevisionID' AND c.id::text=j.binding->>'ContentID'
 AND c.author_id::text=j.binding->>'AuthorID' AND sol.id::text=j.binding->>'SolutionID'
 AND ds.id::text=j.binding->>'DatasetID' AND p.id::text=j.binding->>'ProblemID'
 ORDER BY j.deadline,j.attempt_id LIMIT 1 FOR UPDATE OF r SKIP LOCKED FOR SHARE OF c,p SKIP LOCKED`).Scan(&raw, &out.Digest, &out.Source, &out.ObjectKey, &source, &dataset)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil || json.Unmarshal(raw, &out.Binding) != nil {
		return nil, d.ErrUnavailable
	}
	b := out.Binding
	digest, err := b.Digest()
	if err != nil || digest != out.Digest || !b.MatchesSource(out.Source) || source != b.SourceSHA256 || dataset != b.DatasetSHA256 {
		return nil, d.ErrUnavailable
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO public.review_reference_claims(attempt_id)
 SELECT attempt_id FROM public.review_reference_dispatches WHERE attempt_id=$1 AND deadline>clock_timestamp() ON CONFLICT DO NOTHING`, b.AttemptID)
	if err != nil {
		return nil, d.ErrUnavailable
	}
	n, err := result.RowsAffected()
	if err != nil {
		return nil, d.ErrUnavailable
	}
	if n != 1 {
		return nil, nil
	}
	if tx.Commit() != nil {
		return nil, d.ErrCommitUncertain
	}
	return &out, nil
}

// ClaimedReference reads the original primary receipt including terminal
// reviews. A sealed operation can still be confirmed after its deadline.
func (s *CodingCompletions) ClaimedReference(ctx context.Context, id string) (judge.ReferenceBinding, *community.CodingReceipt, error) {
	var b judge.ReferenceBinding
	var digest string
	var raw, receipt []byte
	err := s.unit.primary.QueryRowContext(ctx, `SELECT j.binding,j.digest,p.authority_receipt
 FROM public.review_reference_dispatches j
 JOIN public.review_reference_claims c USING(attempt_id)
 LEFT JOIN public.review_prechecks p ON p.review_id=j.review_id AND p.attempt_id=j.attempt_id
 WHERE j.attempt_id=$1`, id).Scan(&raw, &digest, &receipt)
	if errors.Is(err, sql.ErrNoRows) {
		return b, nil, d.ErrConflict
	}
	if err != nil || json.Unmarshal(raw, &b) != nil {
		return b, nil, d.ErrUnavailable
	}
	sum, err := b.Digest()
	if err != nil || sum != digest || b.AttemptID != id {
		return b, nil, d.ErrUnavailable
	}
	if receipt == nil {
		return b, nil, nil
	}
	var out community.CodingReceipt
	if json.Unmarshal(receipt, &out) != nil {
		return b, nil, d.ErrUnavailable
	}
	return b, &out, nil
}

func (s *CodingCompletions) VerifyPassedReference(ctx context.Context, b d.FrozenBinding) error {
	if b.Kind != d.Problem || b.Validate() != nil {
		return d.ErrInvalid
	}
	var valid bool
	err := s.unit.primary.QueryRowContext(ctx, `SELECT EXISTS(SELECT FROM public.content_reviews r
 JOIN public.review_prechecks p ON p.id=r.successful_precheck_id AND p.review_id=r.id AND p.revision_id=r.revision_id AND p.content_id=r.content_id
 JOIN public.review_reference_dispatches j ON j.review_id=r.id AND j.attempt_id=p.attempt_id
 JOIN public.review_reference_claims k ON k.attempt_id=j.attempt_id
 WHERE r.id=$1 AND r.content_id=$2 AND r.revision_id=$3 AND r.kind='problem'
 AND r.dataset_id=$4 AND p.dataset_id=$4 AND r.reference_solution_revision_id=$5 AND p.reference_solution_revision_id=$5
 AND p.outcome='passed' AND p.completed_at BETWEEN k.claimed_at AND r.pending_at AND p.completed_at<j.deadline)`,
		b.ReviewID, b.ContentID, b.RevisionID, b.DatasetID, b.ReferenceSolutionRevisionID).Scan(&valid)
	if err != nil {
		return reviewUnitError(ctx, err)
	}
	if !valid {
		return d.ErrConflict
	}
	return nil
}
