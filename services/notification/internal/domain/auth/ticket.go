package auth

import (
	"context"
	"crypto/subtle"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/domain"
	"time"
)

type TicketClaims struct {
	Issuer     string `json:"iss"`
	Subject    string `json:"sub"`
	Audience   string `json:"aud"`
	IssuedAt   int64  `json:"iat"`
	ExpiresAt  int64  `json:"exp"`
	Purpose    string `json:"purpose"`
	Role       Role   `json:"role"`
	SessionIAT int64  `json:"session_iat"`
	SessionEXP int64  `json:"session_exp"`
}

func (c TicketClaims) GetExpirationTime() (*jwt.NumericDate, error) {
	if c.ExpiresAt == 0 {
		return nil, nil
	}
	return jwt.NewNumericDate(time.Unix(c.ExpiresAt, 0)), nil
}
func (c TicketClaims) GetIssuedAt() (*jwt.NumericDate, error) {
	if c.IssuedAt == 0 {
		return nil, nil
	}
	return jwt.NewNumericDate(time.Unix(c.IssuedAt, 0)), nil
}
func (c TicketClaims) GetNotBefore() (*jwt.NumericDate, error) { return nil, nil }
func (c TicketClaims) GetIssuer() (string, error)              { return c.Issuer, nil }
func (c TicketClaims) GetSubject() (string, error)             { return c.Subject, nil }
func (c TicketClaims) GetAudience() (jwt.ClaimStrings, error) {
	return jwt.ClaimStrings{c.Audience}, nil
}

type Tickets struct {
	key           []byte
	issuer, keyID string
}

func NewTickets(key []byte, issuer, keyID string) (*Tickets, error) {
	if len(key) < 32 || issuer != "astracode/notification-service" || keyID == "" {
		return nil, domain.ErrUnapproved
	}
	return &Tickets{append([]byte(nil), key...), issuer, keyID}, nil
}
func (t *Tickets) Issue(ctx context.Context, a Actor, now time.Time, r Revocations) (string, error) {
	if err := a.Check(ctx, now, r); err != nil {
		return "", err
	}
	exp := now.Add(time.Minute).Unix()
	if a.SessionEXP < exp {
		exp = a.SessionEXP
	}
	c := TicketClaims{Issuer: t.issuer, Subject: a.UserID.String(), Audience: "notification-stream", IssuedAt: now.Unix(), ExpiresAt: exp, Purpose: "notification_stream", Role: a.Role, SessionIAT: a.SessionIAT, SessionEXP: a.SessionEXP}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, c)
	tok.Header["kid"] = t.keyID
	return tok.SignedString(t.key)
}
func (t *Tickets) Parse(ctx context.Context, raw string, now time.Time, r Revocations) (Actor, error) {
	if len(raw) > 4096 {
		return Actor{}, domain.ErrUnauthenticated
	}
	c := new(TicketClaims)
	_, err := jwt.ParseWithClaims(raw, c, func(tok *jwt.Token) (any, error) {
		kid, _ := tok.Header["kid"].(string)
		if subtle.ConstantTimeCompare([]byte(kid), []byte(t.keyID)) != 1 {
			return nil, domain.ErrUnauthenticated
		}
		return t.key, nil
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(t.issuer), jwt.WithAudience("notification-stream"), jwt.WithExpirationRequired(), jwt.WithIssuedAt(), jwt.WithTimeFunc(func() time.Time { return now }))
	if err != nil || c.Purpose != "notification_stream" || c.IssuedAt == 0 || c.ExpiresAt == 0 || c.SessionIAT > c.IssuedAt || c.IssuedAt >= c.ExpiresAt || c.ExpiresAt > c.SessionEXP || c.ExpiresAt > c.IssuedAt+60 {
		return Actor{}, domain.ErrUnauthenticated
	}
	id, err := uuid.Parse(c.Subject)
	if err != nil || id.String() != c.Subject {
		return Actor{}, domain.ErrUnauthenticated
	}
	a := Actor{id, c.Role, c.SessionIAT, c.SessionEXP, true}
	if err := a.Check(ctx, now, r); err != nil {
		return Actor{}, err
	}
	return a, nil
}

// CheckOutput is reused by the future stream adapter after each pause, snapshot and heartbeat.
func CheckOutput(ctx context.Context, a Actor, admittedAt, now time.Time, r Revocations) error {
	if now.Before(admittedAt) || !now.Before(admittedAt.Add(5*time.Minute)) {
		return domain.ErrDeadline
	}
	return a.Check(ctx, now, r)
}
