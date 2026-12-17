package container

import (
	"database/sql"
	"errors"

	"go-judge-system/services/problem/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/application/usecase/contestreservation"
)

// ConfigureContestStatements binds existing owning persistence and real private
// authorities before Run. The native bootstrap must verify the owning schema
// version and authenticated workload clients before calling this method.
// It never creates credentials, connections, schemas, or replacement authorities.
func (a *App) ConfigureContestStatements(primary *sql.DB, authority outbound.ContestStatementAuthority, accounts outbound.CurrentStatementAccount) error {
	if a == nil || a.Router == nil || primary == nil || authority == nil || accounts == nil {
		return errors.New("contest statements require owning primary, authenticated Contest authority and current Auth account resolver")
	}
	return a.Router.ConfigureContestStatement(contestreservation.NewStatement(postgres.NewContestReservationRepository(primary), authority, accounts))
}
