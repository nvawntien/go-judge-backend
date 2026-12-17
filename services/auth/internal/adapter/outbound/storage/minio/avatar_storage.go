package minio

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"regexp"
	"strings"
	"time"

	"go-judge-system/pkg/config"
	"go-judge-system/services/auth/internal/application/port/outbound"

	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
)

// DedicatedAvatarBucket is the sole object-storage bucket Auth is permitted to
// address for user avatars. The bucket itself remains private in MinIO (no
// SetBucketPolicy / anonymous bucket permissions); Auth streams active account
// avatars through GET /api/v1/avatars/users/:user_id/:filename using its own
// scoped runtime credentials.
const DedicatedAvatarBucket = "avatars"

var validAvatarObjectKeyRe = regexp.MustCompile(
	`^users/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/[0-9]+-[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.(jpg|png|webp)$`,
)

type avatarStorage struct {
	client *minio.Client
	bucket string
}

func validateDedicatedAvatarBucket(bucket string) (string, error) {
	clean := strings.TrimSpace(bucket)
	if clean == "" {
		return "", fmt.Errorf("avatar bucket name must not be empty")
	}
	if clean != DedicatedAvatarBucket {
		return "", fmt.Errorf("refusing avatar storage initialization on non-dedicated bucket %q (must be %q)", clean, DedicatedAvatarBucket)
	}
	return clean, nil
}

func NewAvatarStorage(client *minio.Client, cfg config.MinIOConfig) (outbound.AvatarStorage, error) {
	bucket, err := validateDedicatedAvatarBucket(cfg.Bucket)
	if err != nil {
		return nil, err
	}

	storage := &avatarStorage{
		client: client,
		bucket: bucket,
	}

	ctxInit, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := storage.ensureBucket(ctxInit); err != nil {
		return nil, err
	}

	return storage, nil
}

func (s *avatarStorage) UploadAvatar(ctx context.Context, userID string, contentType string, reader io.Reader, size int64) (string, string, error) {
	if _, err := validateDedicatedAvatarBucket(s.bucket); err != nil {
		return "", "", err
	}
	objectKey := fmt.Sprintf("users/%s/%d-%s%s", userID, time.Now().UnixMilli(), uuid.NewString(), extensionForContentType(contentType))

	if _, err := s.client.PutObject(ctx, s.bucket, objectKey, reader, size, minio.PutObjectOptions{
		ContentType: contentType,
	}); err != nil {
		return "", "", fmt.Errorf("failed to upload avatar: %w", err)
	}

	avatarURL := buildAvatarURL(objectKey)
	return avatarURL, objectKey, nil
}

func buildAvatarURL(objectKey string) string {
	cleanKey := strings.TrimLeft(strings.TrimSpace(objectKey), "/")
	return "/api/v1/avatars/" + cleanKey
}

func isValidAvatarObjectKey(objectKey string) bool {
	return validAvatarObjectKeyRe.MatchString(objectKey)
}

func (s *avatarStorage) OpenAvatar(ctx context.Context, objectKey string) (io.ReadCloser, string, int64, error) {
	cleanBucket, err := validateDedicatedAvatarBucket(s.bucket)
	if err != nil {
		return nil, "", 0, err
	}
	if !isValidAvatarObjectKey(objectKey) {
		return nil, "", 0, os.ErrNotExist
	}
	contentType := contentTypeForObjectKey(objectKey)
	if contentType == "" {
		return nil, "", 0, os.ErrNotExist
	}

	obj, err := s.client.GetObject(ctx, cleanBucket, objectKey, minio.GetObjectOptions{})
	if err != nil {
		return nil, "", 0, mapObjectReadError(err)
	}
	info, err := obj.Stat()
	if err != nil {
		_ = obj.Close()
		return nil, "", 0, mapObjectReadError(err)
	}
	if info.Size <= 0 {
		_ = obj.Close()
		return nil, "", 0, os.ErrNotExist
	}
	return obj, contentType, info.Size, nil
}

func mapObjectReadError(err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return os.ErrNotExist
	}
	var resp minio.ErrorResponse
	if errors.As(err, &resp) {
		if resp.StatusCode == http.StatusNotFound || resp.Code == "NoSuchKey" || resp.Code == "NoSuchBucket" {
			return os.ErrNotExist
		}
	}
	return fmt.Errorf("failed to read avatar object: %w", err)
}

func (s *avatarStorage) DeleteAvatar(ctx context.Context, objectKey string) error {
	if objectKey == "" {
		return nil
	}

	if err := s.client.RemoveObject(ctx, s.bucket, objectKey, minio.RemoveObjectOptions{}); err != nil {
		return fmt.Errorf("failed to delete avatar: %w", err)
	}

	return nil
}

func (s *avatarStorage) ensureBucket(ctx context.Context) error {
	cleanBucket, err := validateDedicatedAvatarBucket(s.bucket)
	if err != nil {
		return err
	}

	exists, err := s.client.BucketExists(ctx, cleanBucket)
	if err != nil {
		return fmt.Errorf("failed to check avatar bucket existence: %w", err)
	}
	if exists {
		return nil
	}

	if err := s.client.MakeBucket(ctx, cleanBucket, minio.MakeBucketOptions{}); err != nil {
		return fmt.Errorf("failed to create avatar bucket %s: %w", cleanBucket, err)
	}

	return nil
}

func extensionForContentType(contentType string) string {
	switch contentType {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	default:
		return ".bin"
	}
}

func contentTypeForObjectKey(objectKey string) string {
	switch path.Ext(objectKey) {
	case ".jpg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	default:
		return ""
	}
}
