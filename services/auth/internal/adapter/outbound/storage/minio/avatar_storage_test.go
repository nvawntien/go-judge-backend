package minio

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"go-judge-system/pkg/config"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

func TestBuildAvatarURL(t *testing.T) {
	cases := []struct {
		name      string
		publicURL string
		bucket    string
		objectKey string
		want      string
	}{
		{
			name:      "empty public URL yields canonical root-relative path",
			publicURL: "",
			bucket:    "avatars",
			objectKey: "users/u1/123-abc.png",
			want:      "/avatars/users/u1/123-abc.png",
		},
		{
			name:      "slash public URL yields canonical root-relative path",
			publicURL: "/",
			bucket:    "avatars",
			objectKey: "users/u1/123-abc.webp",
			want:      "/avatars/users/u1/123-abc.webp",
		},
		{
			name:      "full origin preserves origin without double slash",
			publicURL: "https://staging.astracode.app/",
			bucket:    "avatars",
			objectKey: "users/u1/123-abc.jpg",
			want:      "https://staging.astracode.app/avatars/users/u1/123-abc.jpg",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := buildAvatarURL(tc.publicURL, tc.bucket, tc.objectKey); got != tc.want {
				t.Fatalf("buildAvatarURL(%q, %q, %q) = %q, want %q", tc.publicURL, tc.bucket, tc.objectKey, got, tc.want)
			}
		})
	}
}

func TestAvatarReadOnlyObjectPolicyScope(t *testing.T) {
	raw, err := avatarReadOnlyObjectPolicy("avatars")
	if err != nil {
		t.Fatalf("unexpected policy error: %v", err)
	}

	var parsed struct {
		Version   string `json:"Version"`
		Statement []struct {
			Effect    string `json:"Effect"`
			Principal struct {
				AWS []string `json:"AWS"`
			} `json:"Principal"`
			Action   []string `json:"Action"`
			Resource []string `json:"Resource"`
		} `json:"Statement"`
	}
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		t.Fatalf("invalid policy json: %v", err)
	}
	if len(parsed.Statement) != 1 {
		t.Fatalf("expected 1 statement, got %d", len(parsed.Statement))
	}
	stmt := parsed.Statement[0]
	if stmt.Effect != "Allow" {
		t.Fatalf("expected Allow effect, got %q", stmt.Effect)
	}
	if len(stmt.Principal.AWS) != 1 || stmt.Principal.AWS[0] != "*" {
		t.Fatalf("expected anonymous principal [*], got %v", stmt.Principal.AWS)
	}
	if len(stmt.Action) != 1 || stmt.Action[0] != "s3:GetObject" {
		t.Fatalf("expected strictly [s3:GetObject], got %v", stmt.Action)
	}
	if len(stmt.Resource) != 1 || stmt.Resource[0] != "arn:aws:s3:::avatars/users/*" {
		t.Fatalf("expected strictly [arn:aws:s3:::avatars/users/*], got %v", stmt.Resource)
	}
}

func TestDedicatedAvatarBucketRejectsNonAvatarBuckets(t *testing.T) {
	var requestCount atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	parsedURL, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	client, err := minio.New(parsedURL.Host, &minio.Options{
		Creds:        credentials.NewStaticV4("astracode", "astracode-secret", ""),
		Secure:       false,
		BucketLookup: minio.BucketLookupPath,
	})
	if err != nil {
		t.Fatal(err)
	}

	disallowed := []string{"", "   ", "testcases", "private", "submissions", "avatars-private", "judge"}
	for _, bucket := range disallowed {
		if _, err := avatarReadOnlyObjectPolicy(bucket); err == nil {
			t.Fatalf("expected avatarReadOnlyObjectPolicy(%q) to fail", bucket)
		}
		if _, err := NewAvatarStorage(client, config.MinIOConfig{
			Endpoint:  parsedURL.Host,
			Bucket:    bucket,
			PublicURL: "/",
		}); err == nil {
			t.Fatalf("expected NewAvatarStorage with bucket %q to fail before any storage call", bucket)
		}
	}

	if got := requestCount.Load(); got != 0 {
		t.Fatalf("expected 0 MinIO HTTP requests for disallowed bucket names, got %d", got)
	}
}

func TestNewAvatarStorageAppliesPolicyOnExistingBucket(t *testing.T) {
	var sawPolicyPut bool
	var policyBody string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, hasLocation := r.URL.Query()["location"]; hasLocation {
			w.Header().Set("Content-Type", "application/xml")
			_, _ = w.Write([]byte(`<LocationConstraint xmlns="http://s3.amazonaws.com/doc/2006-03-01/"></LocationConstraint>`))
			return
		}
		if r.Method == http.MethodHead && strings.HasPrefix(r.URL.Path, "/avatars") {
			w.WriteHeader(http.StatusOK)
			return
		}
		if r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/avatars") {
			if _, isPolicy := r.URL.Query()["policy"]; isPolicy {
				sawPolicyPut = true
				b, _ := io.ReadAll(r.Body)
				policyBody = string(b)
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	parsedURL, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}

	client, err := minio.New(parsedURL.Host, &minio.Options{
		Creds:        credentials.NewStaticV4("astracode", "astracode-secret", ""),
		Secure:       false,
		BucketLookup: minio.BucketLookupPath,
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = NewAvatarStorage(client, config.MinIOConfig{
		Endpoint:  parsedURL.Host,
		Bucket:    "avatars",
		PublicURL: "/",
	})
	if err != nil {
		t.Fatalf("NewAvatarStorage failed: %v", err)
	}
	if !sawPolicyPut {
		t.Fatal("expected SetBucketPolicy PUT ?policy on existing bucket")
	}
	if !strings.Contains(policyBody, "arn:aws:s3:::avatars/users/*") || strings.Contains(policyBody, "ListBucket") {
		t.Fatalf("unexpected policy body: %s", policyBody)
	}
}
