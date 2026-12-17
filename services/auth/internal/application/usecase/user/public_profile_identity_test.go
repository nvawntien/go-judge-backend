package user_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go-judge-system/pkg/rbac"
	httpuser "go-judge-system/services/auth/internal/adapter/inbound/http/handler/user"
	"go-judge-system/services/auth/internal/application/port/outbound"
	usercase "go-judge-system/services/auth/internal/application/usecase/user"
	"go-judge-system/services/auth/internal/domain"
	"go-judge-system/services/auth/internal/domain/entity"
)

type publicIdentityRepo struct {
	outbound.UserRepository
	account *entity.User
	err     error
}

func (r publicIdentityRepo) GetUserByUsername(context.Context, string) (*entity.User, error) {
	return r.account, r.err
}

func publicIdentityAccount() *entity.User {
	avatar, privateKey := "https://example.invalid/public.png", "private-object-marker"
	return &entity.User{
		ID: "abcdefab-1234-4234-8234-123456789012", Username: "public-user", FullName: "Public Name",
		Email: "private-marker@example.invalid", Password: "private-password-marker", Role: rbac.RoleAdmin,
		IsActive: true, AvatarURL: &avatar, AvatarObjectKey: &privateKey, CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
}

func publicIdentityHTTP(t *testing.T, repo publicIdentityRepo) *httptest.ResponseRecorder {
	t.Helper()
	router := gin.New()
	handler := httpuser.NewGetProfileHandler(usercase.NewGetProfileUseCase(repo))
	router.GET("/api/v1/users/:username/profile", handler.Handle)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/users/public-user/profile?id=22222222-2222-4222-8222-222222222222", nil)
	request.Header.Set("X-User-Id", "22222222-2222-4222-8222-222222222222")
	result := httptest.NewRecorder()
	router.ServeHTTP(result, request)
	return result
}

func TestPublicProfileCanonicalIdentityAndPrivateExclusions(t *testing.T) {
	account := publicIdentityAccount()
	result := publicIdentityHTTP(t, publicIdentityRepo{account: account})
	if result.Code != http.StatusOK {
		t.Fatalf("profile status=%d", result.Code)
	}
	var envelope struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(result.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	var id string
	if err := json.Unmarshal(envelope.Data["id"], &id); err != nil {
		t.Fatal("id was not a UUID string")
	}
	parsed, err := uuid.Parse(id)
	if err != nil || parsed == uuid.Nil || parsed.String() != id || id != account.ID {
		t.Fatal("identity was noncanonical,zero or supplied by the browser")
	}
	allowed := map[string]bool{"id": true, "username": true, "full_name": true, "rating": true, "avatar_url": true,
		"bio": true, "country": true, "school": true, "company": true, "github_url": true, "website_url": true, "linkedin_url": true, "created_at": true}
	for key := range envelope.Data {
		if !allowed[key] {
			t.Fatalf("private or unapproved field returned: %s", key)
		}
	}
	for _, marker := range []string{account.Email, account.Password, *account.AvatarObjectKey} {
		if strings.Contains(result.Body.String(), marker) {
			t.Fatal("private account value leaked")
		}
	}
}

func TestPublicProfileDeniedAndMalformedIdentityDoesNotLeak(t *testing.T) {
	var notFoundBody string
	for _, name := range []string{"unverified", "suspended", "hidden", "missing", "nil_source", "source_failure", "invalid_id", "zero_id", "noncanonical_id"} {
		t.Run(name, func(t *testing.T) {
			account := publicIdentityAccount()
			repo := publicIdentityRepo{account: account}
			status := http.StatusNotFound
			switch name {
			case "unverified":
				account.IsActive = false
			case "suspended":
				account.IsSuspended = true
			case "hidden":
				account.IsActive, account.IsSuspended, account.ID = false, true, "invalid-hidden-source"
			case "missing":
				repo.account, repo.err = nil, domain.ErrUserNotFound
			case "nil_source":
				repo.account, status = nil, http.StatusInternalServerError
			case "source_failure":
				repo.account, repo.err, status = nil, errors.New("private-source-marker"), http.StatusInternalServerError
			case "invalid_id":
				account.ID, status = "not-a-uuid", http.StatusInternalServerError
			case "zero_id":
				account.ID, status = uuid.Nil.String(), http.StatusInternalServerError
			case "noncanonical_id":
				account.ID, status = strings.ToUpper(account.ID), http.StatusInternalServerError
			}
			result := publicIdentityHTTP(t, repo)
			if result.Code != status {
				t.Fatalf("status=%d want=%d", result.Code, status)
			}
			var envelope map[string]json.RawMessage
			if err := json.Unmarshal(result.Body.Bytes(), &envelope); err != nil {
				t.Fatal(err)
			}
			if data, ok := envelope["data"]; ok && string(data) != "null" {
				t.Fatal("denied response contained profile data")
			}
			for _, forbidden := range []string{account.ID, account.Email, account.Password, "private-source-marker"} {
				if strings.Contains(result.Body.String(), forbidden) {
					t.Fatal("denied profile or private diagnostic leaked")
				}
			}
			if status == http.StatusNotFound {
				if notFoundBody == "" {
					notFoundBody = result.Body.String()
				} else if notFoundBody != result.Body.String() {
					t.Fatal("visibility failures became distinguishable")
				}
			}
		})
	}
}
