package outbound

import (
	"github.com/google/uuid"
	"go-judge-system/services/learning/internal/domain"
	"time"
)

type DesignTx interface {
	CreditTx
	Counts(string) (int, int, error)
	Challenges(string, bool, uuid.UUID) ([]domain.Challenge, error)
	Challenge(uuid.UUID) (domain.Challenge, error)
	SaveChallenge(domain.Challenge) error
	Answers(string, bool, uuid.UUID) ([]domain.Answer, error)
	Answer(uuid.UUID) (domain.Answer, error)
	Submit(domain.Answer) error
	Award(domain.Answer, int, time.Time) error
}
