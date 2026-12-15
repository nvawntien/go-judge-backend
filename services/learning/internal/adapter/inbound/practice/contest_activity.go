package practice

import (
	"bytes"
	"context"
	"crypto/sha256"
	"time"
)

// Sparse attempt revisions can commit out of order. Never use a prior live
// message as a lower bound for the next one.
func (v Verified) contestActivity(ctx context.Context, live *Fact, payload []byte) error {
	if v.Activity == nil || v.Contest == nil {
		return ErrInvalid
	}
	var after int64
	limit := 100
	if live != nil {
		if live.AttemptRevision <= 0 {
			return ErrInvalid
		}
		after = live.AttemptRevision - 1
		limit = 1
	}
	for {
		bounded, cancel := context.WithTimeout(ctx, 5*time.Second)
		rows, err := v.Contest(bounded, after, limit)
		cancel()
		if err != nil {
			return err
		}
		if len(rows) > limit || live != nil && len(rows) != 1 {
			return ErrInvalid
		}
		if len(rows) == 0 {
			return ctx.Err()
		}
		for _, r := range rows {
			f, err := Decode(SubmissionTopic, []byte(r.Key), r.Value)
			digest := sha256.Sum256(r.Value)
			if err != nil || f.Contest == nil || r.Position <= after || f.AttemptRevision != r.Position || f.EventID != r.EventID || f.AttemptID != r.AttemptID || !bytes.Equal(r.Digest, digest[:]) || live != nil && (f.AttemptRevision != live.AttemptRevision || !bytes.Equal(payload, r.Value)) {
				return ErrInvalid
			}
			bounded, cancel := context.WithTimeout(ctx, 5*time.Second)
			err = v.Activity.RecordContest(bounded, evidence(f, r.Value), f.Contest.ID, f.Contest.AdmittedAt, f.CompletedAt, f.Success)
			cancel()
			if err != nil {
				return err
			}
			after = r.Position
		}
		if live != nil {
			return ctx.Err()
		}
	}
}
