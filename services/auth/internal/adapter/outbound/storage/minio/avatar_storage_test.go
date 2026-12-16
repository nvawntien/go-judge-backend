package minio

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"

	"go-judge-system/pkg/config"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

func TestBuildAvatarURL(t *testing.T) {
	got := buildAvatarURL("users/11111111-1111-4111-8111-111111111111/123-22222222-2222-4222-8222-222222222222.png")
	want := "/api/v1/avatars/users/11111111-1111-4111-8111-111111111111/123-22222222-2222-4222-8222-222222222222.png"
	if got != want {
		t.Fatalf("buildAvatarURL() = %q, want %q", got, want)
	}
}

func TestIsValidAvatarObjectKey(t *testing.T) {
	valid := "users/11111111-1111-4111-8111-111111111111/1700000000-22222222-2222-4222-8222-222222222222.webp"
	if !isValidAvatarObjectKey(valid) {
		t.Fatalf("expected %q to be valid", valid)
	}
	for _, invalid := range []string{
		"",
		"users/../secret.png",
		"users/not-a-uuid/123-22222222-2222-4222-8222-222222222222.png",
		"users/11111111-1111-4111-8111-111111111111/../../testcases/1.zip",
		"users/11111111-1111-4111-8111-111111111111/123-22222222-2222-4222-8222-222222222222.svg",
	} {
		if isValidAvatarObjectKey(invalid) {
			t.Fatalf("expected %q to be rejected", invalid)
		}
	}
}

func TestDedicatedAvatarBucketRejectsNonAvatarBucketsWithoutHTTP(t *testing.T) {
	var outboundCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		outboundCalls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	endpoint := srv.Listener.Addr().String()
	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4("testkey", "testsecret", ""),
		Secure: false,
	})
	if err != nil {
		t.Fatalf("minio.New: %v", err)
	}

	for _, bucket := range []string{"", "   ", "testcases", "private", "submissions", "avatars-private", "judge"} {
		if _, err := validateDedicatedAvatarBucket(bucket); err == nil {
			t.Fatalf("expected validateDedicatedAvatarBucket(%q) to fail", bucket)
		}
		if _, err := NewAvatarStorage(client, config.MinIOConfig{
			Endpoint: endpoint,
			Bucket:   bucket,
		}); err == nil {
			t.Fatalf("expected NewAvatarStorage with bucket %q to fail before any storage call", bucket)
		}
	}

	if got := outboundCalls.Load(); got != 0 {
		t.Fatalf("expected 0 outbound storage requests for disallowed buckets, got %d", got)
	}
}

func TestNewAvatarStorageNeverMutatesBucketPolicyUnderLeastPrivilegeIAM(t *testing.T) {
	var policyCalls atomic.Int32
	var headCalls atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, hasPolicy := r.URL.Query()["policy"]; hasPolicy {
			policyCalls.Add(1)
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if _, hasLoc := r.URL.Query()["location"]; hasLoc {
			w.Header().Set("Content-Type", "application/xml")
			_, _ = w.Write([]byte(`<LocationConstraint xmlns="http://s3.amazonaws.com/doc/2006-03-01/"></LocationConstraint>`))
			return
		}
		if r.Method == http.MethodHead && (r.URL.Path == "/avatars" || r.URL.Path == "/avatars/") {
			headCalls.Add(1)
			w.WriteHeader(http.StatusOK)
			return
		}
		if r.URL.Path == "/avatars/users/11111111-1111-4111-8111-111111111111/123-22222222-2222-4222-8222-222222222222.png" {
			w.Header().Set("Content-Type", "image/png")
			w.Header().Set("Content-Length", "4")
			w.Header().Set("Last-Modified", "Wed, 16 Dec 2026 12:00:00 GMT")
			w.Header().Set("ETag", `"etag1"`)
			if r.Method == http.MethodHead {
				w.WriteHeader(http.StatusOK)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("PNG!"))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	endpoint := srv.Listener.Addr().String()
	client, err := minio.New(endpoint, &minio.Options{
		Creds:        credentials.NewStaticV4("scoped-auth", "scoped-secret", ""),
		Secure:       false,
		BucketLookup: minio.BucketLookupPath,
	})
	if err != nil {
		t.Fatalf("minio.New: %v", err)
	}

	store, err := NewAvatarStorage(client, config.MinIOConfig{
		Endpoint:  endpoint,
		Bucket:    "avatars",
		PublicURL: "http://minio:9000",
	})
	if err != nil {
		t.Fatalf("NewAvatarStorage failed under least-privilege IAM: %v", err)
	}
	if headCalls.Load() == 0 {
		t.Fatalf("expected BucketExists HEAD call on avatars")
	}
	if policyCalls.Load() != 0 {
		t.Fatalf("expected 0 SetBucketPolicy calls, got %d", policyCalls.Load())
	}

	// OpenAvatar rejects malformed keys without hitting MinIO
	if _, _, _, err := store.OpenAvatar(t.Context(), "users/../escape.png"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected os.ErrNotExist on traversal key, got %v", err)
	}

	// OpenAvatar streams valid avatar object
	rc, ct, size, err := store.OpenAvatar(
		t.Context(),
		"users/11111111-1111-4111-8111-111111111111/123-22222222-2222-4222-8222-222222222222.png",
	)
	if err != nil {
		t.Fatalf("OpenAvatar failed: %v", err)
	}
	defer rc.Close()
	if ct != "image/png" || size != 4 {
		t.Fatalf("unexpected metadata ct=%q size=%d", ct, size)
	}
}
