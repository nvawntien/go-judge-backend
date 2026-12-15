package grpc

import (
	"context"
	"github.com/google/uuid"
	pb "go-judge-system/pkg/pb/auth/v1"
	"go-judge-system/services/notification/internal/domain"
	"time"
)

type Premium struct{ Client pb.PremiumAuthorityClient }

func (p Premium) CheckPremium(ctx context.Context, user, term uuid.UUID, kind string, end time.Time) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	r, e := p.Client.Check(ctx, &pb.PremiumCheck{UserId: user.String(), TermId: term.String(), Notice: kind, ExpiresUnixMicros: end.UnixMicro()})
	if e != nil || r == nil {
		return false, domain.ErrUnavailable
	}
	return r.Allowed, nil
}
