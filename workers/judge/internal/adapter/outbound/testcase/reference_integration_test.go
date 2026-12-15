package testcase

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	judgepb "github.com/criyle/go-judge/pb"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	contract "go-judge-system/pkg/judge"
	"go-judge-system/workers/judge/internal/adapter/outbound/execute"
	"go-judge-system/workers/judge/internal/application/dispatch"
	"go-judge-system/workers/judge/internal/application/port/outbound"
	usecase "go-judge-system/workers/judge/internal/application/usecase/judge"
)

type localReferences struct {
	claim  *outbound.ReferenceClaim
	result contract.ReferenceOutcome
}

func (l *localReferences) Claim(context.Context) (*outbound.ReferenceClaim, error) {
	c := l.claim
	l.claim = nil
	return c, nil
}
func (l *localReferences) Seal(_ context.Context, r contract.ReferenceOutcome) error {
	l.result = r
	return nil
}
func (l *localReferences) Confirm(context.Context, contract.ReferenceOutcome) (bool, error) {
	panic("unexpected recovery")
}

// Opt-in local fixture. No credentials, remote target override or official content.
func TestReferenceSandbox(t *testing.T) {
	if os.Getenv("ASTRACODE_LOCAL_REFERENCE_SANDBOX") != "1" {
		t.Skip("requires local executorserver")
	}
	conn, err := grpc.NewClient("127.0.0.1:5051", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	log := zap.NewNop()
	executor := execute.NewGoJudgeClient(judgepb.NewExecutorClient(conn), log)
	defer executor.Close()
	loader := NewOfficialLoader(log)
	loader.cacheBaseDir = t.TempDir()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for i, v := range []string{"2", "-7"} {
		for _, suffix := range []string{"in", "out"} {
			f, err := z.Create(fmt.Sprintf("%d.%s", i+1, suffix))
			if err != nil {
				t.Fatal(err)
			}
			if _, err = fmt.Fprintln(f, v); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(buf.Bytes()) }))
	defer srv.Close()
	id := func(n int) string { return fmt.Sprintf("baf572d5-782e-425e-930e-%012d", n) }
	for i, expected := range []string{"ACCEPTED", "WRONG_ANSWER"} {
		source := fmt.Sprintf("package main\nimport \"fmt\"\nfunc main(){var n int;fmt.Scan(&n);fmt.Println(n+%d)}", i)
		binding := contract.ReferenceBinding{
			Policy: contract.ReferencePolicy, CommandID: id(1), AuthorID: id(2), ContentID: id(3), ReviewID: id(4 + i*100), RevisionID: id(5 + i*100), DatasetID: id(6), SolutionID: id(7 + i*100), AttemptID: id(8 + i*100),
			ProblemID: 123, SourceSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(source))), DatasetSHA256: fmt.Sprintf("%x", sha256.Sum256(buf.Bytes())), Language: "GO", Version: 1, TestCount: 2, TimeLimitMS: 1000, MemoryLimitKB: 131072, DeadlineUnixMillis: time.Now().Add(30 * time.Second).UnixMilli(),
		}
		digest, err := binding.Digest()
		if err != nil {
			t.Fatal(err)
		}
		repo := &localReferences{claim: &outbound.ReferenceClaim{Binding: binding, BindingSHA256: digest, Source: source, DownloadURL: srv.URL + "/frozen.zip"}}
		handler := usecase.NewReferences(repo, loader, executor, dispatch.New(1))
		ok, err := handler.ProcessOne(context.Background())
		if !ok || err != nil || repo.result.Validate(binding) != nil || repo.result.Status != expected {
			t.Fatalf("reference %d: %v %v %s", i, ok, err, repo.result.Status)
		}
		t.Log(expected, len(repo.result.Cases))
	}
}
