//go:build wireinject

package runtime

import (
	"github.com/google/wire"
	inbound "go-judge-system/services/contest/internal/adapter/inbound/http"
	"go-judge-system/services/contest/internal/adapter/outbound/postgres"
	"go-judge-system/services/contest/internal/application"
)

func initializeServices(store *postgres.Store, newID application.NewID, deps Dependencies) inbound.Services {
	wire.Build(
		wire.FieldsOf(new(Dependencies), "Problem", "Submissions", "RatingVisibility"),
		wire.Bind(new(application.Store), new(*postgres.Store)),
		wire.Bind(new(application.ReadStore), new(*postgres.Store)),
		wire.Bind(new(application.RatingReadStore), new(*postgres.Store)),
		application.NewCore, application.NewResults, application.NewQueries, application.NewRatingQueries, application.NewManagement,
		wire.Struct(new(inbound.Services), "Core", "Results", "Queries", "RatingQueries", "Management"),
	)
	return inbound.Services{}
}
