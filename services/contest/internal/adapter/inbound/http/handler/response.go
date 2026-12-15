package handler

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"go-judge-system/pkg/response"
	"go-judge-system/services/contest/internal/application"
)

type healthResponse struct {
	Status        string `json:"status"`
	SchemaVersion int    `json:"schema_version"`
}

func Health(focus bool) gin.HandlerFunc {
	version := 2
	if focus {
		version = 3
	}
	return func(c *gin.Context) {
		c.JSON(http.StatusOK, healthResponse{Status: "ok", SchemaVersion: version})
	}
}

type ContestResponse struct {
	TabSwitchRule    bool         `json:"tab_switch_rule,omitempty"`
	ID               string       `json:"contest_id"`
	Title            string       `json:"title"`
	StartsAt         string       `json:"starts_at"`
	EndsAt           string       `json:"ends_at"`
	ScheduleRevision string       `json:"schedule_revision"`
	State            string       `json:"state"`
	ProblemIDs       []string     `json:"problem_ids"`
	Capabilities     capabilities `json:"capabilities"`
}

type capabilities struct {
	Registration bool `json:"registration"`
	Submission   bool `json:"submission"`
	Reminders    bool `json:"reminders"`
}

func ContestView(v application.ContestView, admin, protected bool) ContestResponse {
	ids := []string{}
	for _, id := range v.VisibleProblemIDs(admin) {
		ids = append(ids, strconv.FormatInt(id, 10))
	}
	return ContestResponse{
		TabSwitchRule:    v.Metadata.TabSwitchRule,
		ID:               v.ID,
		Title:            v.Metadata.Title,
		StartsAt:         v.Schedule.StartsAt.UTC().Format(time.RFC3339Nano),
		EndsAt:           v.Schedule.EndsAt.UTC().Format(time.RFC3339Nano),
		ScheduleRevision: strconv.FormatInt(v.Schedule.Revision, 10),
		State:            v.State(),
		ProblemIDs:       ids,
		Capabilities: capabilities{
			Submission: protected && v.SubmissionAvailable, Registration: protected && v.RegistrationOpen(),
		},
	}
}

func WriteError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, application.ErrForbidden):
		response.Error(c, response.CodeForbidden, "contest action forbidden")
	case errors.Is(err, application.ErrInvalid):
		response.Error(c, response.CodeParamInvalid, "invalid contest request")
	case errors.Is(err, application.ErrConflict):
		response.Error(c, response.CodeConflict, "contest state conflict")
	case errors.Is(err, application.ErrNotFound):
		response.Error(c, response.CodeNotFound, "contest not found")
	default:
		response.Error(c, response.CodeServiceUnavailable, "contest dependency unavailable")
	}
}
