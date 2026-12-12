// Package directory implements background-only Auth moderator discovery.
package directory

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"go-judge-system/services/auth/internal/application/port/outbound"
	d "go-judge-system/services/auth/internal/domain/directory"
)

type ListDigestRecipients struct {
	store   outbound.ModeratorDirectoryStore
	now     func() time.Time
	key     []byte
	keyID   string
	slots   chan struct{}
	observe func(string) // Fixed result labels only; no IDs, addresses, tokens or raw errors.
}

func NewListDigestRecipients(store outbound.ModeratorDirectoryStore, now func() time.Time, key []byte, concurrent int, observe func(string)) (*ListDigestRecipients, error) {
	if store == nil || now == nil || len(key) < 32 || concurrent < 1 || concurrent > 16 {
		return nil, d.ErrInvalid
	}
	id := sha256.Sum256(key)
	return &ListDigestRecipients{store: store, now: now, key: append([]byte(nil), key...), keyID: hex.EncodeToString(id[:]), slots: make(chan struct{}, concurrent), observe: observe}, nil
}

func (u *ListDigestRecipients) Execute(ctx context.Context, caller string, req d.Request) (page d.Page, err error) {
	if u.observe != nil {
		defer func() {
			label := "ok"
			if err != nil {
				label = "unavailable"
				switch {
				case errors.Is(err, d.ErrInvalid):
					label = "invalid"
				case errors.Is(err, d.ErrBinding):
					label = "binding"
				case errors.Is(err, d.ErrCapacity):
					label = "capacity"
				case errors.Is(err, context.Canceled):
					label = "canceled"
				case errors.Is(err, context.DeadlineExceeded):
					label = "deadline"
				}
			}
			u.observe(label)
		}()
	}
	if err = ctx.Err(); err != nil {
		return
	}
	id, parseErr := uuid.Parse(req.RequestID)
	if parseErr != nil || id == uuid.Nil || id.String() != req.RequestID || caller == "" || len(caller) > 256 || !utf8.ValidString(caller) || len(req.PageToken) > 4096 || !utf8.ValidString(req.PageToken) || req.PageSize > 100 {
		return page, d.ErrInvalid
	}
	size := int(req.PageSize)
	if size == 0 {
		size = 100
	}
	local := req.DueAt.In(time.FixedZone("Asia/Ho_Chi_Minh", 7*3600))
	if local.Hour() != 9 || local.Minute() != 0 || local.Second() != 0 || local.Nanosecond() != 0 {
		return page, d.ErrInvalid
	}
	now := u.now()
	expires := req.DueAt.Add(15 * time.Minute)
	if now.Before(req.DueAt) || !now.Before(expires) {
		return page, d.ErrBinding
	}
	binding := d.Binding{Caller: caller, RequestID: id, DueAt: req.DueAt.UTC(), PageSize: size, SigningKeyID: u.keyID}
	offset := 0
	if (req.SnapshotID == nil) != (req.PageToken == "") {
		return page, d.ErrInvalid
	}
	var snapshotID uuid.UUID
	if req.SnapshotID != nil {
		snapshotID, parseErr = uuid.Parse(*req.SnapshotID)
		if parseErr != nil || snapshotID == uuid.Nil || snapshotID.String() != *req.SnapshotID {
			return page, d.ErrInvalid
		}
		parts := strings.Split(req.PageToken, ".")
		if len(parts) != 2 {
			return page, d.ErrBinding
		}
		offset, parseErr = strconv.Atoi(parts[0])
		if parseErr != nil || offset <= 0 || offset >= d.MaxRecipients || offset%size != 0 || !hmac.Equal([]byte(req.PageToken), []byte(u.token(binding, snapshotID, offset))) {
			return page, d.ErrBinding
		}
	}
	select {
	case u.slots <- struct{}{}:
		defer func() { <-u.slots }()
	default:
		return page, d.ErrCapacity
	}
	budget := min(2*time.Second, expires.Sub(now))
	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	snapshot, storeErr := u.store.Snapshot(ctx, binding, req.SnapshotID == nil)
	if storeErr != nil {
		if ctx.Err() != nil {
			return page, ctx.Err()
		}
		for _, safe := range []error{d.ErrBinding, d.ErrCapacity} {
			if errors.Is(storeErr, safe) {
				return page, safe
			}
		}
		return page, d.ErrUnavailable // Never retain a raw persistence cause.
	}
	if ctx.Err() != nil {
		return page, ctx.Err()
	}
	if len(snapshot.Members) > d.PopulationLimit(size) {
		return page, d.ErrCapacity
	}
	if !u.now().Before(expires) || snapshot.ID == uuid.Nil || snapshot.Binding.Caller != binding.Caller || snapshot.Binding.RequestID != binding.RequestID || snapshot.Binding.PageSize != binding.PageSize || snapshot.Binding.SigningKeyID != binding.SigningKeyID || !snapshot.Binding.DueAt.Equal(binding.DueAt) || snapshot.ObservedAt.Before(binding.DueAt) || !snapshot.ObservedAt.Before(expires) || !snapshot.ExpiresAt.Equal(expires) || (req.SnapshotID != nil && snapshot.ID != snapshotID) {
		return page, d.ErrBinding
	}
	for i, id := range snapshot.Members {
		if id == uuid.Nil || (i > 0 && strings.Compare(snapshot.Members[i-1].String(), id.String()) >= 0) {
			return page, d.ErrUnavailable
		}
	}
	if offset > 0 && offset >= len(snapshot.Members) {
		return page, d.ErrBinding
	}
	end := min(offset+size, len(snapshot.Members))
	page = d.Page{SnapshotID: snapshot.ID, ObservedAt: snapshot.ObservedAt, ExpiresAt: snapshot.ExpiresAt, UserIDs: make([]string, 0, end-offset)}
	for _, id := range snapshot.Members[offset:end] {
		page.UserIDs = append(page.UserIDs, id.String())
	}
	if end < len(snapshot.Members) {
		page.NextPageToken = u.token(binding, snapshot.ID, end)
	}
	return page, nil
}

func (u *ListDigestRecipients) token(b d.Binding, snapshot uuid.UUID, offset int) string {
	mac := hmac.New(sha256.New, u.key)
	fmt.Fprintf(mac, "%s|%s|%d|%s|%d|%d", b.Caller, b.RequestID, b.DueAt.Unix(), snapshot, b.PageSize, offset)
	return strconv.Itoa(offset) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
