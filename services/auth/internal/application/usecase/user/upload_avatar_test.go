package user

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"go-judge-system/services/auth/internal/application/port/outbound"
	"go-judge-system/services/auth/internal/domain"
	"go-judge-system/services/auth/internal/domain/entity"
)

type stubAvatarUserRepo struct {
	outbound.UserRepository
	user entity.User
	err  error
}

func (s *stubAvatarUserRepo) GetUserById(context.Context, string) (*entity.User, error) {
	if s.err != nil {
		return nil, s.err
	}
	copy := s.user
	return &copy, nil
}

type stubAvatarStorage struct {
	body        string
	contentType string
	err         error
}

func (s *stubAvatarStorage) UploadAvatar(context.Context, string, string, io.Reader, int64) (string, string, error) {
	return "", "", nil
}
func (s *stubAvatarStorage) OpenAvatar(context.Context, string) (io.ReadCloser, string, int64, error) {
	if s.err != nil {
		return nil, "", 0, s.err
	}
	return io.NopCloser(strings.NewReader(s.body)), s.contentType, int64(len(s.body)), nil
}
func (s *stubAvatarStorage) DeleteAvatar(context.Context, string) error { return nil }

func TestReadAvatarEnforcesCurrentActiveOwnerObjectBinding(t *testing.T) {
	uid := "aaaaaaaa-1111-4111-8111-111111111111"
	fname := "1700000000-22222222-2222-4222-8222-222222222222.png"
	objKey := "users/" + uid + "/" + fname

	repo := &stubAvatarUserRepo{
		user: entity.User{
			ID:              uid,
			IsActive:        true,
			IsSuspended:     false,
			AvatarObjectKey: &objKey,
		},
	}
	store := &stubAvatarStorage{body: "PNGDATA", contentType: "image/png"}
	uc := NewUploadAvatarUseCase(repo, store)

	// 1. Active non-suspended owner with matching current object key -> succeeds
	content, err := uc.ReadAvatar(context.Background(), uid, fname)
	if err != nil {
		t.Fatalf("ReadAvatar expected success, got %v", err)
	}
	_ = content.Reader.Close()
	if content.ContentType != "image/png" || content.Size != 7 {
		t.Fatalf("unexpected AvatarContent: %+v", content)
	}

	// 2. Old/stale replaced filename that no longer matches user.AvatarObjectKey -> 404
	otherFname := "1600000000-33333333-3333-4333-8333-333333333333.png"
	if _, err := uc.ReadAvatar(context.Background(), uid, otherFname); !errors.Is(err, domain.ErrUserNotFound) {
		t.Fatalf("expected ErrUserNotFound for stale replaced avatar, got %v", err)
	}

	// 3. Suspended account -> 404
	repo.user.IsSuspended = true
	if _, err := uc.ReadAvatar(context.Background(), uid, fname); !errors.Is(err, domain.ErrUserNotFound) {
		t.Fatalf("expected ErrUserNotFound for suspended user, got %v", err)
	}

	// 4. Noncanonical / uppercase UUID -> 404
	repo.user.IsSuspended = false
	if _, err := uc.ReadAvatar(context.Background(), strings.ToUpper(uid), fname); !errors.Is(err, domain.ErrUserNotFound) {
		t.Fatalf("expected ErrUserNotFound for uppercase UUID, got %v", err)
	}
}
