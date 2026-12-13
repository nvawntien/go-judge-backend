package kafka

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/IBM/sarama"
	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
)

const JudgedTopic = "astracode.submission.events"

type Persistence interface {
	FindAdmission(context.Context, string, int64) (*domain.Admission, error)
	RejectEvent(context.Context, string, int32, int64, string, string) error
}

type Consumer struct {
	store   Persistence
	results *application.Results
}

func NewConsumer(store Persistence, results *application.Results) *Consumer {
	return &Consumer{store, results}
}
func (c *Consumer) Setup(sarama.ConsumerGroupSession) error   { return nil }
func (c *Consumer) Cleanup(sarama.ConsumerGroupSession) error { return nil }
func (c *Consumer) ConsumeClaim(session sarama.ConsumerGroupSession, claim sarama.ConsumerGroupClaim) error {
	for {
		select {
		case <-session.Context().Done():
			return nil
		case message, ok := <-claim.Messages():
			if !ok {
				return nil
			}
			if err := c.Handle(session.Context(), message); err != nil {
				return err
			}
			if session.Context().Err() != nil {
				return nil
			}
			session.MarkMessage(message, "")
		}
	}
}

type envelope struct {
	Specversion   string          `json:"specversion"`
	ID            string          `json:"id"`
	Source        string          `json:"source"`
	Type          string          `json:"type"`
	Subject       string          `json:"subject"`
	Time          string          `json:"time"`
	ContentType   string          `json:"datacontenttype"`
	CorrelationID *string         `json:"correlationid"`
	Base64        json.RawMessage `json:"data_base64"`
	Data          struct {
		UserID          string  `json:"user_id"`
		SubmissionID    int64   `json:"submission_id"`
		ProblemID       int64   `json:"problem_id"`
		AttemptID       string  `json:"attempt_id"`
		AttemptRevision string  `json:"attempt_revision"`
		SubmittedAt     string  `json:"submitted_at"`
		CompletedAt     string  `json:"completed_at"`
		ContestID       *string `json:"contest_id"`
		AdmittedAt      *string `json:"admitted_at"`
		Verdict         string  `json:"verdict"`
		Track           string  `json:"track"`
	} `json:"data"`
}

func (c *Consumer) Handle(ctx context.Context, message *sarama.ConsumerMessage) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	reject := func(category string) error {
		digest := sha256.Sum256(message.Value)
		return c.store.RejectEvent(ctx, message.Topic, message.Partition, message.Offset, hex.EncodeToString(digest[:]), category)
	}
	var e envelope
	if message.Topic != JudgedTopic || len(message.Value) > 65536 || json.Unmarshal(message.Value, &e) != nil {
		return reject("invalid_contract")
	}
	d := e.Data
	var top map[string]json.RawMessage
	_ = json.Unmarshal(message.Value, &top)
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(top["data"], &fields)
	if _, present := top["correlationid"]; present && e.CorrelationID == nil {
		return reject("invalid_contract")
	}
	if _, present := fields["contest_id"]; present && d.ContestID == nil {
		return reject("invalid_contract")
	}
	if _, present := fields["admitted_at"]; present && d.AdmittedAt == nil {
		return reject("invalid_contract")
	}
	revision, err := strconv.ParseInt(d.AttemptRevision, 10, 64)
	if err != nil || revision <= 0 || strconv.FormatInt(revision, 10) != d.AttemptRevision || e.Specversion != "1.0" || e.Type != "astracode.submission.judged.v1" || e.Source != "astracode/submission-service" || e.ContentType != "application/json" || len(e.Base64) != 0 || !domain.IsCanonicalUUID(e.ID) || !domain.IsCanonicalUUID(d.UserID) || !domain.IsCanonicalUUID(d.AttemptID) || d.SubmissionID <= 0 || d.ProblemID <= 0 || e.Subject != strconv.FormatInt(d.SubmissionID, 10) || string(message.Key) != e.Subject || !utcTime(e.Time) || !utcTime(d.SubmittedAt) || !utcTime(d.CompletedAt) {
		return reject("invalid_contract")
	}
	if e.CorrelationID != nil && !domain.IsCanonicalUUID(*e.CorrelationID) {
		return reject("invalid_contract")
	}
	switch d.Verdict {
	case "accepted", "wrong_answer", "time_limit_exceeded", "memory_limit_exceeded", "output_limit_exceeded", "runtime_error", "compilation_error", "system_error":
	default:
		return reject("invalid_contract")
	}
	if d.ContestID == nil && d.AdmittedAt == nil {
		if d.Track != "dsa" && d.Track != "beyond-leetcode" {
			return reject("invalid_contract")
		}
		return nil
	}
	if d.ContestID == nil || d.AdmittedAt == nil || !domain.IsCanonicalUUID(*d.ContestID) || !utcTime(*d.AdmittedAt) || d.Track != "dsa" {
		return reject("invalid_contract")
	}
	admission, err := c.store.FindAdmission(ctx, *d.ContestID, d.SubmissionID)
	if err != nil {
		return err
	}
	if admission == nil {
		return reject("missing_admission")
	}
	admittedAt, _ := time.Parse(time.RFC3339Nano, *d.AdmittedAt)
	canonical, _ := json.Marshal(e)
	fingerprint := sha256.Sum256(canonical)
	fact := domain.JudgedFact{Fingerprint: hex.EncodeToString(fingerprint[:]), ID: e.ID, Binding: admission.Binding, Submission: domain.StandingSubmission{SubmissionID: d.SubmissionID, ProblemID: d.ProblemID, UserID: d.UserID, AttemptID: d.AttemptID, AttemptRevision: revision, AdmittedAt: admittedAt, Verdict: d.Verdict}}
	err = c.results.Apply(ctx, fact)
	if errors.Is(err, application.ErrConflict) || errors.Is(err, application.ErrInvalid) {
		return reject("binding_conflict")
	}
	return err
}
func utcTime(raw string) bool {
	at, err := time.Parse(time.RFC3339Nano, raw)
	return err == nil && !at.IsZero() && strings.HasSuffix(raw, "Z")
}
