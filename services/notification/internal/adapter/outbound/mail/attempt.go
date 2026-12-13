package mail

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/mail"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/mailtransport"
	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/domain/entity"
)

const maxRequestBytes = 1 << 20

type attemptRequest struct {
	Config        Config
	Fence         entity.Fence
	Message       outbound.TransientMessage
	Deadline      time.Time
	SupervisorPID int
}
type attemptResult struct {
	Outcome entity.Outcome
	Failed  bool
}

// RunAttempt is the dedicated helper's only entry point. Invalid or expired input
// produces no network work and no diagnostic containing credentials or addresses.
func RunAttempt(ctx context.Context, input io.Reader, output io.Writer) int {
	raw, err := io.ReadAll(io.LimitReader(input, maxRequestBytes+1))
	if err != nil || len(raw) > maxRequestBytes {
		return 1
	}
	var request attemptRequest
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil || decoder.Decode(new(any)) != io.EOF || request.Config.validate() != nil || !bareMailbox(request.Message.To) || strings.ContainsAny(request.Message.Subject, "\r\n\x00") || request.Fence.DeliveryID == uuid.Nil || request.Fence.AttemptID == uuid.Nil || request.Fence.OwnerID == uuid.Nil || request.Fence.Generation <= 0 {
		return 1
	}
	// Pair the kernel parent-death signal with identity validation before I/O.
	// An orphaned or incorrectly launched helper cannot use its stdin credentials.
	if request.SupervisorPID <= 1 || os.Getppid() != request.SupervisorPID {
		return 1
	}
	now := time.Now()
	if ctx.Err() != nil || !now.Before(request.Deadline) || request.Deadline.After(now.Add(30*time.Second)) {
		return 1
	}
	operation, cancel := context.WithDeadline(ctx, request.Deadline)
	defer cancel()
	from := (&mail.Address{Name: request.Config.FromName, Address: request.Config.From}).String()
	message := []byte(fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s", from, request.Message.To, mime.QEncoding.Encode("utf-8", request.Message.Subject), request.Message.Body))
	result := mailtransport.Send(operation, request.Config.transport(), mailtransport.Envelope{From: request.Config.From, To: request.Message.To}, message)
	outcome := entity.Indeterminate
	switch result.Outcome {
	case mailtransport.Accepted:
		outcome = entity.RelayAccepted
	case mailtransport.TransientNotAccepted:
		outcome = entity.TransientNotAccepted
	case mailtransport.PermanentNotAccepted:
		outcome = entity.PermanentNotAccepted
	}
	if json.NewEncoder(output).Encode(attemptResult{Outcome: outcome, Failed: result.Err != nil || result.QuitErr != nil}) != nil {
		return 1
	}
	return 0
}
