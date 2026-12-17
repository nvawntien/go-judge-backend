package membership

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/response"
	"go-judge-system/services/auth/internal/application/dto"
	"go-judge-system/services/auth/internal/application/port/outbound"
	"go-judge-system/services/auth/internal/domain"
	"go-judge-system/services/auth/internal/domain/entity"
)

var membershipClock = time.Date(2026, 12, 11, 10, 20, 30, 123456789, time.UTC)

type membershipSessions struct {
	cutoff int64
	err    error
}

func (s *membershipSessions) GetLogoutAllIAT(context.Context, string) (int64, error) {
	return s.cutoff, s.err
}
func (s *membershipSessions) SetLogoutAllIAT(_ context.Context, _ string, iat int64) error {
	s.cutoff = iat
	return nil
}

// Every transaction works on copies. Even failures injected after a staged write
// discard both tables, so a test cannot mistake pointer mutation for a commit.
type membershipRepoFake struct {
	users                                map[string]*entity.User
	audits                               map[string]*entity.MembershipAudit
	reads, locks, writes, appends, finds int
	fail                                 string
}

type membershipWriterFake struct {
	repo   *membershipRepoFake
	users  map[string]*entity.User
	audits map[string]*entity.MembershipAudit
}

func copyMembershipTime(v *time.Time) *time.Time {
	if v == nil {
		return nil
	}
	c := *v
	return &c
}
func copyMembershipUser(v *entity.User) *entity.User {
	c := *v
	c.PremiumUntil = copyMembershipTime(v.PremiumUntil)
	return &c
}
func copyMembershipAudit(v *entity.MembershipAudit) *entity.MembershipAudit {
	c := *v
	c.PreviousPremiumUntil = copyMembershipTime(v.PreviousPremiumUntil)
	c.PremiumUntil = copyMembershipTime(v.PremiumUntil)
	return &c
}
func auditKey(actor, request string) string { return actor + "/" + request }
func (r *membershipRepoFake) GetUser(_ context.Context, id string) (*entity.User, error) {
	r.reads++
	if r.fail == "read" {
		return nil, errors.New("synthetic storage failure")
	}
	if u := r.users[id]; u != nil {
		return copyMembershipUser(u), nil
	}
	return nil, domain.ErrUserNotFound
}
func (r *membershipRepoFake) WithLockedUser(ctx context.Context, id string, fn func(*entity.User, outbound.MembershipWriter) error) error {
	r.locks++
	if r.fail == "lock" {
		return errors.New("synthetic transaction failure")
	}
	user := r.users[id]
	if user == nil {
		return domain.ErrUserNotFound
	}
	tx := &membershipWriterFake{repo: r, users: make(map[string]*entity.User), audits: make(map[string]*entity.MembershipAudit)}
	for k, v := range r.users {
		tx.users[k] = copyMembershipUser(v)
	}
	for k, v := range r.audits {
		tx.audits[k] = copyMembershipAudit(v)
	}
	if err := fn(copyMembershipUser(user), tx); err != nil {
		return err
	}
	if r.fail == "commit" {
		return errors.New("synthetic commit failure")
	}
	r.users, r.audits = tx.users, tx.audits
	return nil
}
func (w *membershipWriterFake) FindAudit(_ context.Context, actor, request string) (*entity.MembershipAudit, error) {
	w.repo.finds++
	if w.repo.fail == "find" {
		return nil, errors.New("synthetic lookup failure")
	}
	if a := w.audits[auditKey(actor, request)]; a != nil {
		return copyMembershipAudit(a), nil
	}
	return nil, nil
}
func (w *membershipWriterFake) SetPremium(_ context.Context, user *entity.User) error {
	w.repo.writes++
	w.users[user.ID] = copyMembershipUser(user)
	if w.repo.fail == "write" {
		return errors.New("synthetic write failure")
	}
	return nil
}
func (w *membershipWriterFake) AppendAudit(_ context.Context, audit *entity.MembershipAudit) error {
	w.repo.appends++
	key := auditKey(audit.ActorID, audit.RequestID)
	if w.audits[key] != nil {
		return errors.New("duplicate synthetic audit")
	}
	w.audits[key] = copyMembershipAudit(audit)
	if w.repo.fail == "audit" {
		return errors.New("synthetic audit failure")
	}
	return nil
}

type membershipTokenCall struct {
	kind, id, username string
	role               rbac.Role
	expiry             []time.Time
}
type membershipJWTFake struct {
	calls []membershipTokenCall
	fail  string
}

func (j *membershipJWTFake) issue(kind, id, username string, role rbac.Role, expiry []time.Time) (string, int, error) {
	j.calls = append(j.calls, membershipTokenCall{kind, id, username, role, append([]time.Time(nil), expiry...)})
	if j.fail == kind {
		return "", 0, errors.New("synthetic issuance failure")
	}
	if kind == "access" {
		return "synthetic-access", 900, nil
	}
	return "synthetic-refresh", 3600, nil
}
func (j *membershipJWTFake) GenerateAccessToken(_ context.Context, id, username string, role rbac.Role, premiumUntil time.Time, _ ...int64) (string, int, error) {
	return j.issue("access", id, username, role, []time.Time{premiumUntil})
}
func (j *membershipJWTFake) GenerateRefreshToken(_ context.Context, id, username string, role rbac.Role, premiumUntil time.Time, _ ...int64) (string, int, error) {
	return j.issue("refresh", id, username, role, []time.Time{premiumUntil})
}
func (*membershipJWTFake) VerifyAccessToken(context.Context, string) (string, string, rbac.Role, error) {
	panic("unexpected token verification")
}
func (*membershipJWTFake) VerifyRefreshToken(context.Context, string) (string, string, rbac.Role, int64, error) {
	panic("unexpected token verification")
}

var _ outbound.MembershipRepository = (*membershipRepoFake)(nil)
var _ outbound.MembershipWriter = (*membershipWriterFake)(nil)
var _ outbound.JWTProvider = (*membershipJWTFake)(nil)

func membershipFixture() (*service, *membershipRepoFake, *membershipJWTFake, auth.Claims, auth.Claims) {
	user := &entity.User{ID: uuid.NewString(), Username: "synthetic-member", Role: rbac.RoleUser, IsActive: true}
	member := auth.Claims{UserID: user.ID, Role: rbac.RoleUser, TokenIssuedAt: membershipClock.Unix()}
	admin := auth.Claims{UserID: uuid.NewString(), Role: rbac.RoleAdmin}
	repo := &membershipRepoFake{users: map[string]*entity.User{user.ID: user}, audits: make(map[string]*entity.MembershipAudit)}
	jwt := &membershipJWTFake{}
	s := NewService(repo, jwt, &membershipSessions{}).(*service)
	s.now = func() time.Time { return membershipClock }
	return s, repo, jwt, member, admin
}
func requireMembershipError(t *testing.T, err error, code int) {
	t.Helper()
	var app *response.AppError
	if !errors.As(err, &app) || app.Code != code {
		t.Fatalf("error = %v, want application code %d", err, code)
	}
}
func requireMembershipExpiry(t *testing.T, got *time.Time, want time.Time) {
	t.Helper()
	if got == nil || !got.Equal(want) {
		t.Fatalf("expiry = %v, want %v", got, want)
	}
}
func requireMembershipTokens(t *testing.T, jwt *membershipJWTFake, member auth.Claims, want time.Time) {
	t.Helper()
	if len(jwt.calls) != 2 {
		t.Fatalf("token calls = %d, want 2", len(jwt.calls))
	}
	for i, c := range jwt.calls {
		kind := []string{"access", "refresh"}[i]
		if c.kind != kind || c.id != member.UserID || c.username != "synthetic-member" || c.role != member.Role || len(c.expiry) != 1 || !c.expiry[0].Equal(want) {
			t.Fatalf("token call = %+v, want %s with current expiry %v", c, kind, want)
		}
	}
}

func TestMembershipAuthorizationPrecedesStorage(t *testing.T) {
	for _, op := range []string{"self", "checkout", "admin read", "grant", "revoke"} {
		for _, actor := range []struct {
			name, id string
			role     rbac.Role
			code     int
		}{
			{"guest", "", "", response.CodeUnauthorized},
			{"malformed identity", "bad-id", rbac.RoleAdmin, response.CodeUnauthorized},
			{"unknown role", uuid.NewString(), rbac.Role("unsupported"), response.CodeForbidden},
			{"missing role", uuid.NewString(), "", response.CodeForbidden},
			{"user", uuid.NewString(), rbac.RoleUser, response.CodeForbidden},
			{"moderator", uuid.NewString(), rbac.RoleModerator, response.CodeForbidden},
		} {
			if (op == "self" || op == "checkout") && (actor.name == "user" || actor.name == "moderator") {
				continue
			}
			t.Run(op+"/"+actor.name, func(t *testing.T) {
				s, r, j, m, _ := membershipFixture()
				claims := auth.Claims{UserID: actor.id, Role: actor.role}
				var err error
				switch op {
				case "self":
					_, err = s.GetSelf(context.Background(), claims)
				case "checkout":
					_, err = s.Checkout(context.Background(), claims, dto.CheckoutRequest{})
				case "admin read":
					_, err = s.GetAdmin(context.Background(), claims, "invalid-target")
				case "grant":
					_, err = s.Grant(context.Background(), claims, m.UserID, dto.MembershipRequest{})
				case "revoke":
					_, err = s.Revoke(context.Background(), claims, m.UserID, dto.MembershipRequest{})
				}
				requireMembershipError(t, err, actor.code)
				if r.reads+r.locks+r.writes+r.appends+r.finds != 0 || len(j.calls) != 0 {
					t.Fatal("unauthorized caller reached storage or token issuance")
				}
			})
		}
	}
}

func TestMembershipInvalidRequestsHaveNoSideEffects(t *testing.T) {
	for _, op := range []string{"grant", "revoke", "checkout", "admin read"} {
		for _, bad := range []string{"", "not-a-uuid"} {
			t.Run(op+"/"+bad, func(t *testing.T) {
				s, r, j, m, a := membershipFixture()
				var err error
				switch op {
				case "grant":
					_, err = s.Grant(context.Background(), a, m.UserID, dto.MembershipRequest{RequestID: bad})
				case "revoke":
					_, err = s.Revoke(context.Background(), a, m.UserID, dto.MembershipRequest{RequestID: bad})
				case "checkout":
					_, err = s.Checkout(context.Background(), m, dto.CheckoutRequest{RequestID: bad, Confirm: true})
				case "admin read":
					_, err = s.GetAdmin(context.Background(), a, bad)
				}
				requireMembershipError(t, err, response.CodeBadRequest)
				if r.reads+r.locks+r.writes+r.appends != 0 || len(j.calls) != 0 {
					t.Fatal("invalid request caused side effects")
				}
			})
		}
	}
	for _, op := range []string{"grant", "revoke"} {
		t.Run(op+"/invalid target", func(t *testing.T) {
			s, r, _, _, a := membershipFixture()
			req := dto.MembershipRequest{RequestID: uuid.NewString()}
			var err error
			if op == "grant" {
				_, err = s.Grant(context.Background(), a, "invalid", req)
			} else {
				_, err = s.Revoke(context.Background(), a, "invalid", req)
			}
			requireMembershipError(t, err, response.CodeBadRequest)
			if r.locks+r.writes+r.appends != 0 {
				t.Fatal("invalid target reached transaction")
			}
		})
	}
	t.Run("unconfirmed checkout", func(t *testing.T) {
		s, r, j, m, _ := membershipFixture()
		_, err := s.Checkout(context.Background(), m, dto.CheckoutRequest{RequestID: uuid.NewString()})
		requireMembershipError(t, err, response.CodeBadRequest)
		if r.locks+r.writes+r.appends != 0 || len(j.calls) != 0 {
			t.Fatal("unconfirmed checkout caused side effects")
		}
	})
}

func TestMembershipGrantAndCheckoutRenewAndAuditOnce(t *testing.T) {
	for _, op := range []string{"grant", "checkout"} {
		for _, state := range []string{"absent", "expired", "exact", "future"} {
			t.Run(op+"/"+state, func(t *testing.T) {
				s, r, j, m, a := membershipFixture()
				user := r.users[m.UserID]
				base := membershipClock.UTC().Truncate(time.Second)
				switch state {
				case "expired":
					v := membershipClock.Add(-time.Hour)
					user.PremiumUntil = &v
				case "exact":
					v := membershipClock
					user.PremiumUntil = &v
				case "future":
					v := membershipClock.Add(48 * time.Hour)
					user.PremiumUntil = &v
					base = v.UTC().Truncate(time.Second)
				}
				previous := copyMembershipTime(user.PremiumUntil)
				want := base.Add(720 * time.Hour)
				request := uuid.NewString()
				actor := a
				action := entity.MembershipGrant
				if op == "checkout" {
					actor = m
					action = entity.MembershipCheckout
				}
				for attempt := 0; attempt < 2; attempt++ {
					var got dto.MembershipStatus
					var err error
					if op == "grant" {
						got, err = s.Grant(context.Background(), a, m.UserID, dto.MembershipRequest{RequestID: request})
					} else {
						var result *dto.CheckoutResponse
						result, err = s.Checkout(context.Background(), m, dto.CheckoutRequest{RequestID: request, Confirm: true})
						if err == nil {
							got = result.Membership
							if result.Credentials == nil || result.Credentials.AccessToken != "synthetic-access" || result.Credentials.RefreshToken != "synthetic-refresh" || result.Credentials.AccessExpire != 900 || result.Credentials.RefreshExpire != 3600 {
								t.Fatalf("credentials = %+v", result.Credentials)
							}
						}
					}
					if err != nil {
						t.Fatal(err)
					}
					requireMembershipExpiry(t, got.PremiumUntil, want)
					if !got.Active || got.UserID != m.UserID {
						t.Fatalf("status = %+v", got)
					}
					if op == "checkout" {
						requireMembershipTokens(t, j, m, want)
						j.calls = nil
					}
					// Time passing on a retry must not count as an intentional renewal.
					s.now = func() time.Time { return membershipClock.Add(time.Hour) }
				}
				requireMembershipExpiry(t, r.users[m.UserID].PremiumUntil, want)
				if r.writes != 1 || r.appends != 1 || len(r.audits) != 1 {
					t.Fatalf("writes/audits = %d/%d/%d", r.writes, r.appends, len(r.audits))
				}
				audit := r.audits[auditKey(actor.UserID, request)]
				if audit == nil {
					t.Fatal("missing actor-scoped audit")
				}
				if _, err := uuid.Parse(audit.ID); err != nil {
					t.Fatalf("invalid audit id: %v", err)
				}
				if audit.ActorID != actor.UserID || audit.UserID != m.UserID || audit.RequestID != request || audit.Action != action || !reflect.DeepEqual(audit.PreviousPremiumUntil, previous) || !audit.CreatedAt.Equal(membershipClock.Truncate(time.Second)) || !r.users[m.UserID].UpdatedAt.Equal(audit.CreatedAt) {
					t.Fatalf("audit = %+v", audit)
				}
				requireMembershipExpiry(t, audit.PremiumUntil, want)
			})
		}
	}
}

func TestMembershipStatusUsesStrictExpiry(t *testing.T) {
	for _, tc := range []struct {
		name   string
		expiry *time.Time
		active bool
	}{
		{"absent", nil, false},
		{"expired", copyMembershipTimeValue(membershipClock.Add(-time.Nanosecond)), false},
		{"exact", copyMembershipTimeValue(membershipClock), false},
		{"future", copyMembershipTimeValue(membershipClock.Add(time.Nanosecond)), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, r, _, m, a := membershipFixture()
			r.users[m.UserID].PremiumUntil = tc.expiry
			for _, admin := range []bool{false, true} {
				var got dto.MembershipStatus
				var err error
				if admin {
					got, err = s.GetAdmin(context.Background(), a, m.UserID)
				} else {
					got, err = s.GetSelf(context.Background(), m)
				}
				if err != nil {
					t.Fatal(err)
				}
				if got.UserID != m.UserID || got.Active != tc.active || !reflect.DeepEqual(got.PremiumUntil, tc.expiry) {
					t.Fatalf("status = %+v", got)
				}
			}
			if r.writes+r.appends+r.locks != 0 {
				t.Fatal("status read mutated membership")
			}
		})
	}
}
func copyMembershipTimeValue(v time.Time) *time.Time { return &v }

func TestMembershipDisabledAccountsRefuseGrantCheckoutButAllowAdminRevoke(t *testing.T) {
	for _, disabled := range []string{"inactive", "suspended"} {
		for _, op := range []string{"self", "checkout", "grant", "admin read", "revoke"} {
			t.Run(disabled+"/"+op, func(t *testing.T) {
				s, r, j, m, a := membershipFixture()
				user := r.users[m.UserID]
				expiry := membershipClock.Add(time.Hour)
				user.PremiumUntil = &expiry
				wantErr := domain.ErrUserInactive
				if disabled == "inactive" {
					user.IsActive = false
				} else {
					user.IsSuspended = true
					wantErr = domain.ErrUserSuspended
				}
				request := uuid.NewString()
				var err error
				var got dto.MembershipStatus
				switch op {
				case "self":
					_, err = s.GetSelf(context.Background(), m)
				case "checkout":
					_, err = s.Checkout(context.Background(), m, dto.CheckoutRequest{RequestID: request, Confirm: true})
				case "grant":
					_, err = s.Grant(context.Background(), a, m.UserID, dto.MembershipRequest{RequestID: request})
				case "admin read":
					got, err = s.GetAdmin(context.Background(), a, m.UserID)
				case "revoke":
					got, err = s.Revoke(context.Background(), a, m.UserID, dto.MembershipRequest{RequestID: request})
				}
				if op == "admin read" {
					if err != nil || !got.Active {
						t.Fatalf("admin read = %+v, %v", got, err)
					}
				} else if op == "revoke" {
					if err != nil || got.Active || got.PremiumUntil != nil || r.users[m.UserID].PremiumUntil != nil {
						t.Fatalf("revoke = %+v, %v", got, err)
					}
					audit := r.audits[auditKey(a.UserID, request)]
					if r.writes != 1 || r.appends != 1 || audit == nil || audit.Action != entity.MembershipRevoke || audit.PremiumUntil != nil {
						t.Fatal("revoke did not atomically audit cleared expiry")
					}
					requireMembershipExpiry(t, audit.PreviousPremiumUntil, expiry)
				} else {
					if !errors.Is(err, wantErr) {
						t.Fatalf("error = %v, want %v", err, wantErr)
					}
					if r.writes+r.appends+r.finds != 0 {
						t.Fatal("disabled account reached mutation/audit")
					}
				}
				if op != "revoke" {
					requireMembershipExpiry(t, r.users[m.UserID].PremiumUntil, expiry)
					if r.writes+r.appends != 0 {
						t.Fatal("unexpected mutation")
					}
				}
				if len(j.calls) != 0 {
					t.Fatal("disabled account minted tokens")
				}
			})
		}
	}
}

func TestMembershipRequestIdentityRejectsDifferentActionOrTarget(t *testing.T) {
	for _, reuse := range []string{"action", "target"} {
		t.Run(reuse, func(t *testing.T) {
			s, r, _, m, a := membershipFixture()
			request := dto.MembershipRequest{RequestID: uuid.NewString()}
			if _, err := s.Grant(context.Background(), a, m.UserID, request); err != nil {
				t.Fatal(err)
			}
			before := copyMembershipUser(r.users[m.UserID])
			audit := copyMembershipAudit(r.audits[auditKey(a.UserID, request.RequestID)])
			var err error
			if reuse == "action" {
				_, err = s.Revoke(context.Background(), a, m.UserID, request)
			} else {
				other := &entity.User{ID: uuid.NewString(), IsActive: true}
				r.users[other.ID] = other
				_, err = s.Grant(context.Background(), a, other.ID, request)
				if r.users[other.ID].PremiumUntil != nil {
					t.Fatal("request reuse granted another account")
				}
			}
			requireMembershipError(t, err, response.CodeConflict)
			if response.GetHTTPStatus(response.CodeConflict) != 409 {
				t.Fatal("conflict must map to HTTP 409")
			}
			if r.writes != 1 || r.appends != 1 || len(r.audits) != 1 || !reflect.DeepEqual(r.users[m.UserID], before) || !reflect.DeepEqual(r.audits[auditKey(a.UserID, request.RequestID)], audit) {
				t.Fatal("conflicting request modified membership or history")
			}
		})
	}
}

func TestMembershipRequestIdentityIsScopedToActor(t *testing.T) {
	s, r, _, m, a := membershipFixture()
	request := dto.MembershipRequest{RequestID: uuid.NewString()}
	if _, err := s.Grant(context.Background(), a, m.UserID, request); err != nil {
		t.Fatal(err)
	}
	otherAdmin := auth.Claims{UserID: uuid.NewString(), Role: rbac.RoleAdmin}
	got, err := s.Grant(context.Background(), otherAdmin, m.UserID, request)
	if err != nil {
		t.Fatal(err)
	}
	requireMembershipExpiry(t, got.PremiumUntil, membershipClock.Truncate(time.Second).Add(1440*time.Hour))
	if r.writes != 2 || r.appends != 2 || len(r.audits) != 2 {
		t.Fatal("different actors must have independent request identities")
	}
}

func TestMembershipOldCheckoutReplayAfterRevokeUsesCurrentExpiry(t *testing.T) {
	s, r, j, m, a := membershipFixture()
	checkout := dto.CheckoutRequest{RequestID: uuid.NewString(), Confirm: true}
	first, err := s.Checkout(context.Background(), m, checkout)
	if err != nil {
		t.Fatal(err)
	}
	granted := *first.Membership.PremiumUntil
	revoke := dto.MembershipRequest{RequestID: uuid.NewString()}
	if _, err = s.Revoke(context.Background(), a, m.UserID, revoke); err != nil {
		t.Fatal(err)
	}
	// Revocation itself is idempotent, including its audit record.
	if _, err = s.Revoke(context.Background(), a, m.UserID, revoke); err != nil {
		t.Fatal(err)
	}
	j.calls = nil
	replay, err := s.Checkout(context.Background(), m, checkout)
	if err != nil {
		t.Fatal(err)
	}
	if replay.Receipt != first.Receipt || replay.Receipt.ID == "" || !replay.Receipt.PremiumUntil.Equal(granted) {
		t.Fatal("unstable checkout receipt")
	}
	self, e := s.GetSelf(context.Background(), m)
	if e != nil || len(self.Receipts) != 1 || self.Receipts[0] != first.Receipt {
		t.Fatal("missing own checkout")
	}
	admin, e := s.GetAdmin(context.Background(), a, m.UserID)
	if e != nil || len(admin.Receipts) != 0 {
		t.Fatal("admin receipt disclosure")
	}
	if replay.Membership.Active || replay.Membership.PremiumUntil != nil || r.users[m.UserID].PremiumUntil != nil {
		t.Fatal("old checkout replay resurrected revoked entitlement")
	}
	requireMembershipTokens(t, j, m, time.Time{})
	if r.writes != 2 || r.appends != 2 || len(r.audits) != 2 {
		t.Fatal("checkout/revoke retries added mutation or audit")
	}
	// Audit history keeps the old grant even though new credentials use NULL.
	requireMembershipExpiry(t, r.audits[auditKey(m.UserID, checkout.RequestID)].PremiumUntil, granted)
	requireMembershipExpiry(t, r.audits[auditKey(a.UserID, revoke.RequestID)].PreviousPremiumUntil, granted)
}

func TestMembershipTransactionFailuresRollBackAndAllowSameRequestRetry(t *testing.T) {
	for _, op := range []string{"grant", "checkout", "revoke"} {
		for _, failure := range []string{"lock", "find", "write", "audit", "commit"} {
			t.Run(op+"/"+failure, func(t *testing.T) {
				s, r, j, m, a := membershipFixture()
				expiry := membershipClock.Add(24 * time.Hour)
				r.users[m.UserID].PremiumUntil = &expiry
				before := copyMembershipUser(r.users[m.UserID])
				request := uuid.NewString()
				invoke := func() error {
					switch op {
					case "grant":
						_, err := s.Grant(context.Background(), a, m.UserID, dto.MembershipRequest{RequestID: request})
						return err
					case "revoke":
						_, err := s.Revoke(context.Background(), a, m.UserID, dto.MembershipRequest{RequestID: request})
						return err
					default:
						_, err := s.Checkout(context.Background(), m, dto.CheckoutRequest{RequestID: request, Confirm: true})
						return err
					}
				}
				r.fail = failure
				requireMembershipError(t, invoke(), response.CodeInternalServer)
				if !reflect.DeepEqual(r.users[m.UserID], before) || len(r.audits) != 0 || len(j.calls) != 0 {
					t.Fatal("failed transaction committed state/audit or issued credentials")
				}
				if (failure == "write" || failure == "audit" || failure == "commit") && r.writes != 1 {
					t.Fatal("failure did not exercise a staged membership write")
				}
				if (failure == "audit" || failure == "commit") && r.appends != 1 {
					t.Fatal("failure did not exercise a staged audit append")
				}
				r.fail = ""
				if err := invoke(); err != nil {
					t.Fatal(err)
				}
				if len(r.audits) != 1 {
					t.Fatal("rolled-back request could not be retried exactly once")
				}
				if op == "revoke" {
					if r.users[m.UserID].PremiumUntil != nil {
						t.Fatal("retry did not revoke")
					}
				} else {
					requireMembershipExpiry(t, r.users[m.UserID].PremiumUntil, expiry.Truncate(time.Second).Add(720*time.Hour))
				}
			})
		}
	}
}

func TestMembershipTokenIssuanceFailurePersistsOnceAndRetryRecovers(t *testing.T) {
	for _, failure := range []string{"access", "refresh"} {
		t.Run(failure, func(t *testing.T) {
			s, r, j, m, _ := membershipFixture()
			request := dto.CheckoutRequest{RequestID: uuid.NewString(), Confirm: true}
			j.fail = failure
			result, err := s.Checkout(context.Background(), m, request)
			requireMembershipError(t, err, response.CodeInternalServer)
			if result != nil {
				t.Fatal("failed issuance returned partial credentials")
			}
			want := membershipClock.Truncate(time.Second).Add(720 * time.Hour)
			requireMembershipExpiry(t, r.users[m.UserID].PremiumUntil, want)
			if r.writes != 1 || r.appends != 1 || len(r.audits) != 1 {
				t.Fatal("issuance failure must preserve exactly one committed operation")
			}
			expectedCalls := 1
			if failure == "refresh" {
				expectedCalls = 2
			}
			if len(j.calls) != expectedCalls {
				t.Fatalf("failed issuance calls = %d, want %d", len(j.calls), expectedCalls)
			}
			for _, call := range j.calls {
				if len(call.expiry) != 1 || !call.expiry[0].Equal(want) {
					t.Fatal("failed issuer did not receive committed expiry")
				}
			}
			originalAudit := copyMembershipAudit(r.audits[auditKey(m.UserID, request.RequestID)])
			j.fail = ""
			j.calls = nil
			s.now = func() time.Time { return membershipClock.Add(time.Hour) }
			result, err = s.Checkout(context.Background(), m, request)
			if err != nil {
				t.Fatal(err)
			}
			if result.Credentials == nil || result.Credentials.AccessToken != "synthetic-access" || result.Credentials.RefreshToken != "synthetic-refresh" {
				t.Fatal("retry did not recover credentials")
			}
			requireMembershipExpiry(t, result.Membership.PremiumUntil, want)
			requireMembershipTokens(t, j, m, want)
			if r.writes != 1 || r.appends != 1 || len(r.audits) != 1 || !reflect.DeepEqual(r.audits[auditKey(m.UserID, request.RequestID)], originalAudit) {
				t.Fatal("issuance retry applied or audited another renewal")
			}
		})
	}
}

func TestMembershipMissingAccountsAndStorageErrors(t *testing.T) {
	for _, op := range []string{"self", "admin read", "grant", "checkout", "revoke"} {
		for _, failure := range []string{"missing", "storage"} {
			t.Run(op+"/"+failure, func(t *testing.T) {
				s, r, j, m, a := membershipFixture()
				want := response.CodeAccountNotFound
				if failure == "missing" {
					delete(r.users, m.UserID)
				} else {
					r.fail = "lock"
					if op == "self" || op == "admin read" {
						r.fail = "read"
					}
					want = response.CodeInternalServer
				}
				var err error
				switch op {
				case "self":
					_, err = s.GetSelf(context.Background(), m)
				case "admin read":
					_, err = s.GetAdmin(context.Background(), a, m.UserID)
				case "grant":
					_, err = s.Grant(context.Background(), a, m.UserID, dto.MembershipRequest{RequestID: uuid.NewString()})
				case "checkout":
					_, err = s.Checkout(context.Background(), m, dto.CheckoutRequest{RequestID: uuid.NewString(), Confirm: true})
				case "revoke":
					_, err = s.Revoke(context.Background(), a, m.UserID, dto.MembershipRequest{RequestID: uuid.NewString()})
				}
				requireMembershipError(t, err, want)
				if r.writes+r.appends != 0 || len(j.calls) != 0 {
					t.Fatal("missing account/storage error caused side effects")
				}
			})
		}
	}
}

func (r *membershipRepoFake) RecentCheckouts(_ context.Context, id string, limit int) ([]entity.MembershipAudit, error) {
	var rows []entity.MembershipAudit
	for _, a := range r.audits {
		if a.UserID == id && a.ActorID == id && a.Action == entity.MembershipCheckout && len(rows) < limit {
			rows = append(rows, *a)
		}
	}
	return rows, nil
}
