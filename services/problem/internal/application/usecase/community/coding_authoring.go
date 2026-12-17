package community

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain"
	d "go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

type CodingRequest struct {
	ProblemID                   int64
	CommandID, Language, Source string
}

type Candidate struct {
	Submission                                          CodingSubmissionInput
	Review                                              Review
	Request                                             CodingRequest
	AttemptID, ObjectKey, DatasetSHA256, SnapshotSHA256 string
	Version, Count                                      int
}

type CodingDrafts interface {
	ResolveDraft(context.Context, string, int64) (string, error)
	Find(context.Context, string, CodingSubmissionInput) (d.Outcome, bool, error)
	Preview(context.Context, Candidate) (Candidate, error)
	Freeze(context.Context, Actor, Candidate, AdmissionEvidence) (d.Outcome, error)
}

type PackageDigest interface {
	PackageSHA256(context.Context, string) (string, error)
}

type CodingAuthoring struct {
	Drafts   CodingDrafts
	Packages PackageDigest
	Accounts outbound.ReviewAccountAuthority
	Solves   outbound.ReviewSolveAuthority
	Now      func() time.Time
}

func (c Candidate) Get(_ context.Context, id string) (Review, error) {
	if c.Review.Binding.ReviewID != id {
		return Review{}, d.ErrConflict
	}
	return c.Review, nil
}

func (u CodingAuthoring) Submit(ctx context.Context, actor Actor, r CodingRequest) (d.Outcome, error) {
	var empty d.Outcome
	if err := actor.validate(); err != nil {
		return empty, err
	}
	if r.ProblemID < 1 || !validID(r.CommandID) || len(r.Source) > 256*1024 || strings.TrimSpace(r.Source) == "" || !utf8.ValidString(r.Source) || strings.ContainsRune(r.Source, 0) {
		return empty, d.ErrInvalid
	}
	switch r.Language {
	case "GO", "CPP", "JAVA", "PYTHON":
	default:
		return empty, d.ErrInvalid
	}
	if u.Drafts == nil || u.Packages == nil || u.Now == nil {
		return empty, d.ErrUnavailable
	}
	content, err := u.Drafts.ResolveDraft(ctx, actor.ID, r.ProblemID)
	if err != nil {
		return empty, err
	}
	// Stable internal identities include the exact source, never a raw source
	// field in the receipt. A conflicting replay has a different revision.
	sum := sha256.Sum256([]byte(r.Source))
	key := fmt.Sprintf("%s:%s:%s:%s", content, r.CommandID, r.Language, hex.EncodeToString(sum[:]))
	id := func(kind string) string {
		return uuid.NewSHA1(uuid.NameSpaceOID, []byte("coding-v1:"+kind+":"+key)).String()
	}
	in := CodingSubmissionInput{CommandID: r.CommandID, RequestID: id("request"), AdmissionID: id("admission"), ReviewID: id("review"), ContentID: content, RevisionID: id("revision")}
	if prior, ok, err := u.Drafts.Find(ctx, actor.ID, in); err != nil || ok {
		return prior, err
	}
	b := d.FrozenBinding{Kind: d.Problem, ReviewID: in.ReviewID, ContentID: content, RevisionID: in.RevisionID, ReferenceSolutionRevisionID: id("solution")}
	c, err := u.Drafts.Preview(ctx, Candidate{Submission: in, Request: r, AttemptID: id("attempt"), Review: Review{AuthorID: actor.ID, Binding: b}})
	if err != nil {
		return empty, err
	}
	if c.Review.AuthorID != actor.ID || c.Review.Track != contenttrack.DSA && !actor.Role.AtLeast(rbac.RoleModerator) || contenttrack.TrackAccess(c.Review.Track, actor.Role, actor.PremiumUntil, u.Now()) != contenttrack.Full {
		return empty, domain.ErrPermissionDenied
	}
	c.DatasetSHA256, err = u.Packages.PackageSHA256(ctx, c.ObjectKey)
	if err != nil {
		return empty, d.ErrUnavailable
	}
	authorities := NewEligibilityAuthorities(c, u.Accounts, u.Solves, 5*time.Second, u.Now)
	evidence, err := authorities.ObserveAdmission(ctx, actor, in.RequestID, in.ReviewID, "community-eligibility-v1")
	if err != nil {
		return empty, err
	}
	out, err := u.Drafts.Freeze(ctx, actor, c, evidence)
	if err != nil {
		return empty, err
	}
	if ctx.Err() != nil || out.ID != in.ReviewID {
		return empty, d.ErrCommitUncertain
	}
	return out, nil
}
