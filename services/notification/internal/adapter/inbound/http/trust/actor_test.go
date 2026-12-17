package trust_test

import (
	"context"
	"go-judge-system/services/notification/internal/adapter/inbound/http/trust"
	"go-judge-system/services/notification/internal/testkit"
	"testing"
)

type verifier struct{}

func (verifier) Verify(context.Context) (trust.VerifiedIdentity, error) {
	return trust.VerifiedIdentity{Actor: testkit.Actor()}, nil
}
func TestIngressEvidenceRequired(t *testing.T) {
	if _, e := trust.Actor(context.Background(), nil); e == nil {
		t.Fatal("ordinary caller context accepted")
	}
	a, e := trust.Actor(context.Background(), verifier{})
	if e != nil || !a.TrustedIngress {
		t.Fatal("reviewed verifier boundary")
	}
}
