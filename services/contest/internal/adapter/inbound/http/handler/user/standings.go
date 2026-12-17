package user

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"go-judge-system/pkg/response"
	"go-judge-system/services/contest/internal/adapter/inbound/http/handler"
	"go-judge-system/services/contest/internal/domain"
)

type standingsResponse struct {
	TabSwitchRule     bool          `json:"tab_switch_rule,omitempty"`
	ContestID         string        `json:"contest_id"`
	ScheduleRevision  string        `json:"schedule_revision"`
	StandingsRevision string        `json:"standings_revision"`
	Finalized         bool          `json:"finalized"`
	Rows              []standingRow `json:"rows"`
}

type standingRow struct {
	Rank           int               `json:"rank"`
	UserID         string            `json:"user_id"`
	Solved         int               `json:"solved"`
	PenaltyMinutes int64             `json:"penalty_minutes"`
	Problems       []problemStanding `json:"problems"`
}

type problemStanding struct {
	ProblemID      string `json:"problem_id"`
	Solved         bool   `json:"solved"`
	WrongAttempts  int    `json:"wrong_attempts"`
	Pending        int    `json:"pending"`
	PenaltyMinutes int64  `json:"penalty_minutes"`
}

func (h *Handler) GetStandings(c *gin.Context) {
	ctx := c.Request.Context()
	view, err := h.queries.Detail(ctx, c.Param("contest_id"), false)
	if err != nil {
		handler.WriteError(c, err)
		return
	}
	state, err := h.results.Read(ctx, view.ID)
	if err != nil {
		handler.WriteError(c, err)
		return
	}
	rows := make([]standingRow, 0, len(state.Rows))
	for _, row := range state.Rows {
		rows = append(rows, mapStanding(row))
	}
	response.Success(c, response.CodeRetrieved, standingsResponse{
		TabSwitchRule:     view.Metadata.TabSwitchRule && view.State() == "running" && !state.Finalized,
		ContestID:         view.ID,
		ScheduleRevision:  strconv.FormatInt(view.Schedule.Revision, 10),
		StandingsRevision: strconv.FormatInt(state.Revision, 10),
		Finalized:         state.Finalized,
		Rows:              rows,
	})
}

func mapStanding(row domain.Standing) standingRow {
	problems := make([]problemStanding, 0, len(row.Problems))
	for _, problem := range row.Problems {
		problems = append(problems, problemStanding{
			ProblemID:      strconv.FormatInt(problem.ProblemID, 10),
			Solved:         problem.Solved,
			WrongAttempts:  problem.WrongAttempts,
			Pending:        problem.Pending,
			PenaltyMinutes: problem.PenaltyMinutes,
		})
	}
	return standingRow{
		Rank: row.Rank, UserID: row.UserID, Solved: row.Solved,
		PenaltyMinutes: row.PenaltyMinutes, Problems: problems,
	}
}
