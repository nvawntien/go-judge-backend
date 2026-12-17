package learning

import (
	"context"
	"errors"
	"reflect"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/learning/internal/application/dto"
	"go-judge-system/services/learning/internal/application/port/inbound"
	"go-judge-system/services/learning/internal/application/port/outbound"
	"go-judge-system/services/learning/internal/domain"
)

type studio struct {
	repo outbound.LearningRepository
	now  func() time.Time
}

func NewStudio(repo outbound.LearningRepository, now func() time.Time) inbound.Studio {
	return &studio{repo, now}
}
func (s *studio) transact(ctx context.Context, a domain.Actor, fn func(outbound.DesignTx) error) error {
	return s.repo.Transact(ctx, func(base outbound.LearningTx) error {
		tx, ok := base.(outbound.DesignTx)
		if !ok || !a.SignedIn() || domain.LearningAccess(domain.SystemDesign, a, s.now()) != contenttrack.Full {
			return domain.ErrForbidden
		}
		return fn(tx)
	})
}
func canPropose(a domain.Actor, solved, pending int) bool {
	return a.Staff() || solved >= 5 && pending < 3
}
func (s *studio) Browse(ctx context.Context, a domain.Actor, view, after string) (dto.Studio, error) {
	var cursor uuid.UUID
	if after != "" {
		id, err := uuid.Parse(after)
		if err != nil || id.String() != after {
			return dto.Studio{}, domain.ErrInvalid
		}
		cursor = id
	}
	result := dto.Studio{Staff: a.Staff(), Challenges: []domain.Challenge{}, Answers: []domain.Answer{}}
	err := s.transact(ctx, a, func(tx outbound.DesignTx) error {
		solved, pending, err := tx.Counts(a.UserID)
		if err != nil {
			return err
		}
		result.CanPropose = canPropose(a, solved, pending)
		switch view {
		case "", "challenges":
			rows, err := tx.Challenges(a.UserID, a.Staff(), cursor)
			if err != nil {
				return err
			}
			if len(rows) > 20 {
				rows = rows[:20]
				result.Next = rows[19].ID.String()
			}
			for i := range rows {
				rows[i].Own = rows[i].Author == a.UserID
				if !a.Staff() && a.UserID != rows[i].Author {
					rows[i].Reference = ""
				}
			}
			result.Challenges = rows
		case "answers":
			rows, err := tx.Answers(a.UserID, a.Staff(), cursor)
			if err != nil {
				return err
			}
			if len(rows) > 10 {
				rows = rows[:10]
				result.Next = rows[9].ID.String()
			}
			result.Answers = rows
		default:
			return domain.ErrInvalid
		}
		return nil
	})
	if err != nil {
		return dto.Studio{}, err
	}
	return result, nil
}
func (s *studio) Execute(ctx context.Context, a domain.Actor, c dto.DesignCommand) error {
	if c.ID == uuid.Nil {
		return domain.ErrInvalid
	}
	return s.transact(ctx, a, func(tx outbound.DesignTx) error {
		switch c.Action {
		case "propose":
			if c.Brief == nil || !c.Brief.Valid() {
				return domain.ErrInvalid
			}
			prior, err := tx.Challenge(c.ID)
			if err == nil {
				if prior.Author == a.UserID && reflect.DeepEqual(prior.Brief, *c.Brief) {
					return nil
				}
				return domain.ErrConflict
			}
			if !errors.Is(err, domain.ErrNotFound) {
				return err
			}
			solved, pending, err := tx.Counts(a.UserID)
			if err != nil {
				return err
			}
			if !canPropose(a, solved, pending) {
				return domain.ErrForbidden
			}
			return tx.SaveChallenge(domain.Challenge{ID: c.ID, Author: a.UserID, Status: "pending", Brief: *c.Brief})
		case "approve", "reject":
			if !a.Staff() {
				return domain.ErrForbidden
			}
			p, err := tx.Challenge(c.ID)
			if err != nil {
				return err
			}
			if p.Author == a.UserID {
				return domain.ErrForbidden
			}
			if p.Status != "pending" {
				if p.Reviewer == a.UserID && (c.Action == "approve" && p.Status == "published" && reflect.DeepEqual(p.Rubric, c.Rubric) || c.Action == "reject" && p.Status == "rejected" && p.Reason == c.Reason) {
					return nil
				}
				return domain.ErrConflict
			}
			p.Reviewer = a.UserID
			if c.Action == "approve" {
				if !domain.ValidRubric(c.Rubric) {
					return domain.ErrInvalid
				}
				p.Rubric = c.Rubric
				p.Status = "published"
			} else {
				if !domain.Text(c.Reason, 5, 1000) {
					return domain.ErrInvalid
				}
				p.Status = "rejected"
				p.Reason = c.Reason
			}
			return tx.SaveChallenge(p)
		case "submit":
			if a.Staff() {
				return domain.ErrForbidden
			}
			if c.Drawing == nil || !c.Drawing.Valid() || c.ChallengeID == uuid.Nil {
				return domain.ErrInvalid
			}
			p, err := tx.Challenge(c.ChallengeID)
			if err != nil {
				return err
			}
			if p.Status != "published" || p.Author == a.UserID {
				return domain.ErrForbidden
			}
			old, err := tx.Answer(c.ID)
			if err == nil {
				if old.Author == a.UserID && old.ChallengeID == p.ID && reflect.DeepEqual(old.Drawing, *c.Drawing) {
					return nil
				}
				return domain.ErrConflict
			}
			if !errors.Is(err, domain.ErrNotFound) {
				return err
			}
			return tx.Submit(domain.Answer{ID: c.ID, Author: a.UserID, ChallengeID: p.ID, Drawing: *c.Drawing})
		case "grade":
			if !a.Staff() {
				return domain.ErrForbidden
			}
			if c.Grade == nil {
				return domain.ErrInvalid
			}
			total, err := c.Grade.Total()
			if err != nil {
				return err
			}
			answer, err := tx.Answer(c.ID)
			if err != nil {
				return err
			}
			if answer.Author == a.UserID {
				return domain.ErrForbidden
			}
			if answer.Grade != nil {
				if answer.Reviewer == a.UserID && reflect.DeepEqual(answer.Grade, c.Grade) {
					return nil
				}
				return domain.ErrConflict
			}
			answer.Grade = c.Grade
			answer.Reviewer = a.UserID
			old, err := tx.Solved(answer.Author)
			if err != nil {
				return err
			}
			if err = tx.Award(answer, total, s.now().UTC()); err != nil {
				return err
			}
			item := domain.Item{Kind: domain.Design, ID: answer.ChallengeID.String()}
			if err = tx.MarkSolved(answer.Author, item); err != nil {
				return err
			}
			return practiceTransitions(tx, dto.Evidence{UserID: answer.Author}, old)
		default:
			return domain.ErrInvalid
		}
	})
}
