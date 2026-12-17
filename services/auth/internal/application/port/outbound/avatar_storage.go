package outbound

import (
	"context"
	"io"
)

type AvatarStorage interface {
	UploadAvatar(ctx context.Context, userID string, contentType string, reader io.Reader, size int64) (avatarURL string, objectKey string, err error)
	OpenAvatar(ctx context.Context, objectKey string) (reader io.ReadCloser, contentType string, size int64, err error)
	DeleteAvatar(ctx context.Context, objectKey string) error
}
