package mail

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/application/usecase/email"
	"go-judge-system/services/notification/internal/domain/entity"
)

type premiumFixture struct {
	changeOnCommit                 bool
	p                              entity.PremiumMail
	address                        string
	current, muted, lost, consumed bool
	outcome                        entity.Outcome
	fence                          entity.Fence
}

func (x *premiumFixture) Now() time.Time { return time.Now().UTC() }
func (x *premiumFixture) Pending(context.Context) (entity.PremiumMail, bool, error) {
	return x.p, !x.consumed, nil
}
func (x *premiumFixture) ResolveCurrent(_ context.Context, id uuid.UUID) (entity.EmailRecipient, error) {
	return entity.EmailRecipient{Address: x.address, Eligible: id == x.p.RecipientID}, nil
}
func (x *premiumFixture) CheckPremium(_ context.Context, recipient, term uuid.UUID, notice string, end time.Time) (bool, error) {
	return x.current && recipient == x.p.RecipientID && term == x.p.TermID && notice == x.p.Notice && end.Equal(x.p.ExpiresAt), nil
}
func (x *premiumFixture) Admit(_ context.Context, p entity.PremiumMail, f entity.Fence, eligible bool) (bool, error) {
	if x.consumed || p != x.p || f.DeliveryID != p.InboxID || f.Generation != 1 {
		return false, errors.New("invalid admission")
	}
	x.consumed = true
	if x.changeOnCommit {
		x.current = false
	}
	x.fence = f
	if x.lost {
		return false, errors.New("lost commit response")
	}
	return !x.muted && eligible, nil
}
func (x *premiumFixture) Finish(_ context.Context, f entity.Fence, o entity.Outcome) error {
	if x.fence != f || x.outcome != "" {
		return errors.New("invalid outcome")
	}
	x.outcome = o
	return nil
}
func newPremiumFixture(notice string) *premiumFixture {
	end := time.Now().UTC().Add(time.Hour)
	if notice == "expired" {
		end = end.Add(-2 * time.Hour)
	}
	return &premiumFixture{current: true, address: "recipient@example.invalid", p: entity.PremiumMail{InboxID: uuid.New(), RecipientID: uuid.New(), TermID: uuid.New(), Notice: notice, ExpiresAt: end}}
}
func TestSyntheticPremiumSMTP(t *testing.T) {
	helper := filepath.Join(t.TempDir(), "smtp-attempt")
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "build", "-o", helper, "./cmd/smtp-attempt")
	cmd.Dir = filepath.Join("..", "..", "..", "..")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	for notice, text := range map[string]string{"granted": "is active", "extended": "is active", "expiring": "expires soon", "expired": "has expired"} {
		t.Run(notice, func(t *testing.T) {
			x := newPremiumFixture(notice)
			port, _, sink := smtpTestRelay(t, "250 accepted", "221 bye", "")
			smtp, err := NewSMTP(smtpTestConfig(helper, port))
			if err != nil {
				t.Fatal(err)
			}
			worker := email.SyntheticPremium{Store: x, Recipients: x, Authority: x, Transport: smtp, Clock: x, Owner: uuid.New()}
			sent, err := worker.Once(ctx)
			if !sent || err != nil || x.outcome != entity.RelayAccepted {
				t.Fatal("expected relay acceptance", err)
			}
			report := smtpRelayReport(t, sink)
			if !strings.Contains(report.body, text) || strings.Contains(report.body, x.p.TermID.String()) || strings.Count(strings.Join(report.commands, "\n"), "DATA") != 1 {
				t.Fatal("unexpected relay content or repeated DATA")
			}
			worker.Owner = uuid.New()
			if sent, err = worker.Once(ctx); sent || err != nil {
				t.Fatal("restart replay")
			}
		})
	}
}

type noMail struct{}

func (noMail) SendBounded(context.Context, entity.Fence, outbound.TransientMessage) (outbound.MailOutcome, error) {
	panic("disallowed send")
}
func TestPremiumMailSuppression(t *testing.T) {
	for _, scenario := range []string{"muted", "changed-after-admission", "superseded", "external", "lost", "late"} {
		t.Run(scenario, func(t *testing.T) {
			x := newPremiumFixture("expiring")
			switch scenario {
			case "changed-after-admission":
				x.changeOnCommit = true
			case "muted":
				x.muted = true
			case "superseded":
				x.current = false
			case "external":
				x.address = "recipient@example.org"
			case "lost":
				x.lost = true
			case "late":
				x.p.ExpiresAt = x.Now()
			}
			worker := email.SyntheticPremium{Store: x, Recipients: x, Authority: x, Transport: noMail{}, Clock: x, Owner: uuid.New()}
			if sent, err := worker.Once(t.Context()); sent || (err != nil) != x.lost || !x.consumed {
				t.Fatal("unsafe suppression")
			}
			worker.Owner = uuid.New()
			if sent, err := worker.Once(t.Context()); sent || err != nil {
				t.Fatal("unexpected retry")
			}
		})
	}
}
