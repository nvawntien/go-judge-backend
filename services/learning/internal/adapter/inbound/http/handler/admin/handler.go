package admin

import (
	"go-judge-system/services/learning/internal/application/port/inbound"
	"reflect"
	"time"
)

// Handler groups named Learning admin handlers over the inbound application port.
type Handler struct {
	svc inbound.LearningUseCase
	now func() time.Time
}

func NewHandler(svc inbound.LearningUseCase, now func() time.Time) *Handler {
	if svc == nil || now == nil || (reflect.ValueOf(svc).Kind() == reflect.Ptr && reflect.ValueOf(svc).IsNil()) {
		panic("learning HTTP requires service and clock")
	}
	return &Handler{svc: svc, now: now}
}
