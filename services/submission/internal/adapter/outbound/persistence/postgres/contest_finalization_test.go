package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	op "go-judge-system/services/submission/internal/domain/contestoperation"
	"gorm.io/gorm"
)

func TestContestFinalizationPreflightFailsBeforeIO(t *testing.T) {
	request := op.FinalizationRequest{RequestID: uuid.NewString(), ContestID: uuid.NewString()}
	repo := NewContestFinalizationRepository(nil)
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	tests := []struct {
		name    string
		ctx     context.Context
		request op.FinalizationRequest
		want    error
	}{
		{"cancelled", cancelled, request, context.Canceled},
		{"invalid", context.Background(), op.FinalizationRequest{}, op.ErrInvalid},
		{"missing primary", context.Background(), request, op.ErrUnavailable},
		{"enclosing transaction", context.WithValue(context.Background(), txKey{}, &gorm.DB{}), request, op.ErrUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := repo.FinalizationSnapshot(tt.ctx, tt.request)
			if !errors.Is(err, tt.want) {
				t.Fatalf("error = %v, want %v", err, tt.want)
			}
			if result.RequestID != "" || result.ContestID != "" || result.Complete || result.SnapshotID != "" || !result.Cutoff.IsZero() || len(result.Operations) != 0 {
				t.Fatal("failed operation exposed evidence")
			}
		})
	}
}
