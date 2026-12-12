package realtime

import (
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/response"
	"go-judge-system/services/notification/internal/adapter/inbound/http/trust"
	usecase "go-judge-system/services/notification/internal/application/usecase/realtime"
	"go-judge-system/services/notification/internal/domain"
)

type TicketHandler struct {
	tickets    *usecase.TicketService
	ingressFor func(*http.Request) trust.IngressVerifier
}

// NewTicketHandler serves the REST r1 ticket operation with the request-scoped
// ingress verifier provided by trusted composition.
func NewTicketHandler(tickets *usecase.TicketService, ingressFor func(*http.Request) trust.IngressVerifier) *TicketHandler {
	return &TicketHandler{tickets: tickets, ingressFor: ingressFor}
}

type ticketData struct {
	Ticket    string    `json:"ticket"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (h *TicketHandler) Handle(c *gin.Context) {
	r := c.Request
	c.Header("Cache-Control", "no-store")
	// Keep the existing REST r1 Content-Type without a charset parameter.
	c.Header("Content-Type", "application/json")
	if r.URL.RawQuery != "" || !emptyBody(r) {
		response.Error(c, response.CodeBadRequest, "invalid request")
		return
	}

	if h.ingressFor == nil {
		ticketFailure(c, domain.ErrUnauthenticated)
		return
	}
	verifier := h.ingressFor(r)
	if verifier == nil {
		ticketFailure(c, domain.ErrUnauthenticated)
		return
	}
	// Preserve the shared verifier's authorization and dependency errors for REST r1.
	identity, err := verifier.Verify(r.Context())
	if err != nil {
		ticketFailure(c, err)
		return
	}
	if h.tickets == nil {
		ticketFailure(c, domain.ErrUnavailable)
		return
	}
	ticket, err := h.tickets.Issue(r.Context(), identity.Actor)
	if err != nil {
		ticketFailure(c, err)
		return
	}
	response.Success(c, response.CodeSuccess, &ticketData{Ticket: ticket.Value, ExpiresAt: ticket.ExpiresAt})
}

func ticketFailure(c *gin.Context, err error) {
	code, message := realtimeErrorCode(err)
	response.Error(c, code, message)
}

func realtimeErrorCode(err error) (int, string) {
	switch {
	case errors.Is(err, domain.ErrUnauthenticated):
		return response.CodeUnauthorized, "authentication required"
	case errors.Is(err, domain.ErrForbidden):
		return response.CodeForbidden, "forbidden"
	case errors.Is(err, domain.ErrUnavailable):
		return response.CodeServiceUnavailable, "temporarily unavailable"
	default:
		return response.CodeInternalServer, "internal error"
	}
}

func emptyBody(r *http.Request) bool {
	if r.ContentLength > 0 {
		return false
	}
	if r.Body == nil {
		return true
	}

	// An unknown-length request can still carry a body. One byte is enough to reject it.
	var first [1]byte
	_, err := io.ReadFull(r.Body, first[:])
	return err == io.EOF
}
