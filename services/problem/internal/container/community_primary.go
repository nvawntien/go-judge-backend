package container

import (
	"context"
	"go-judge-system/pkg/schema"
	"go-judge-system/services/problem/internal/application/usecase/community"
	"time"

	sharedoutbox "go-judge-system/pkg/outbox"
	sharedpostgres "go-judge-system/pkg/outbox/postgres"
	"go-judge-system/services/problem/internal/adapter/inbound/http/handler/review"
	producer "go-judge-system/services/problem/internal/adapter/outbound/outbox"
	"go-judge-system/services/problem/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
	"gorm.io/gorm"
)

// ProvidePrimaryCommunityModerationHandler binds canonical reads, command
// recovery and transactional publication to the owning Problem primary. It
// installs no schema, route or relay; central registration requires the owning
// lifecycle schema, grants and publication implementation to be ready.
func ProvidePrimaryCommunityModerationHandler(db *gorm.DB) (*review.ModerationHandler, error) {
	if db == nil {
		return nil, reviewlifecycle.ErrUnavailable
	}
	primary, err := db.DB()
	if err != nil || primary == nil {
		return nil, reviewlifecycle.ErrUnavailable
	}
	unit, err := postgres.NewReviewUnitOfWork(primary)
	if err != nil {
		return nil, reviewlifecycle.ErrUnavailable
	}
	publications, err := postgres.NewReviewPublicationWriter(primary)
	if err != nil {
		return nil, reviewlifecycle.ErrUnavailable
	}
	if schema.ProblemRuntimeVersion() == 14 {
		refs, err := postgres.NewCodingCompletions(primary)
		if err != nil {
			return nil, err
		}
		svc := community.NewReferenceModeration(postgres.NewCommunityReviewLookup(primary), unit, publications, time.Now, refs)
		return review.NewModerationHandler(svc), nil
	}
	return ProvideCommunityModerationHandler(postgres.NewCommunityReviewLookup(primary), unit, publications)
}

// CommunityProducer composes the existing owning moderation transaction and
// registry-scoped relay. Construction performs no DDL or network publication.
// Activation still requires the official lifecycle schema, restricted grants,
// authenticated transport and the accepted contributor/precheck authorities.
type CommunityProducer struct {
	Handler *review.ModerationHandler
	relay   *sharedoutbox.Runner
}

// ProvidePrimaryCommunityProducer binds both sides of durable publication to
// the same owning primary. The caller supplies the shared supervised sender;
// this provider neither creates another transport nor downgrades broker trust.
func ProvidePrimaryCommunityProducer(db *gorm.DB, sender sharedoutbox.Sender, owner string) (*CommunityProducer, error) {
	handler, err := ProvidePrimaryCommunityModerationHandler(db)
	if err != nil {
		return nil, err
	}
	primary, err := db.DB()
	if err != nil {
		return nil, reviewlifecycle.ErrUnavailable
	}
	registry, err := producer.Registry()
	if err != nil {
		return nil, err
	}
	store, err := sharedpostgres.New(primary, registry)
	if err != nil {
		return nil, err
	}
	relay, err := sharedoutbox.NewRunner(store, sender, sharedoutbox.WallClock{}, sharedoutbox.DefaultPolicy(), owner)
	if err != nil {
		return nil, err
	}
	return &CommunityProducer{Handler: handler, relay: relay}, nil
}

func (p *CommunityProducer) Run(ctx context.Context) error {
	if p == nil || p.relay == nil {
		return sharedoutbox.ErrInvalid
	}
	return p.relay.Run(ctx)
}

// RegisterCommunityProducer is an explicit central-composition opt-in, called
// once before Run. Default startup remains closed until owning dependencies
// have been accepted and provisioned. Routes retain the existing auth middleware.
func (a *App) RegisterCommunityProducer(p *CommunityProducer) error {
	if a == nil || a.Router == nil || p == nil || p.relay == nil || p.Handler == nil || a.communityProducer != nil {
		return sharedoutbox.ErrInvalid
	}
	if err := a.Router.RegisterCommunityModerationRoutes(p.Handler); err != nil {
		return err
	}
	a.communityProducer = p
	return nil
}
