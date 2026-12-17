package testkit

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestRESTPublicationSelectsOnlyRegisteredBytes(t *testing.T) {
	root := t.TempDir()
	write := func(path, data string) {
		t.Helper()
		p := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	selectState := func(state string) {
		write("docs/architecture/contracts/notification/rest-contracts.json", fmt.Sprintf(`{"contracts":{"test":{"state":%q,"owner_change":"fixture","draft_relative_path":"draft.yaml","canonical_path":"canonical.yaml","sha256":"%x"}}}`, state, sha256.Sum256([]byte("expected"))))
	}
	check := func(valid bool) {
		t.Helper()
		data, err := readRegisteredREST(root, "test")
		if valid && (err != nil || string(data) != "expected") || !valid && err == nil {
			t.Fatalf("expected valid=%v, got %v", valid, err)
		}
	}
	selectState("reviewed")
	write("openspec/changes/archive/2026-01-01-fixture/draft.yaml", "expected")
	check(true)
	write("openspec/changes/archive/2026-01-02-fixture/draft.yaml", "expected")
	check(false)
	selectState("published")
	check(false)
	write("canonical.yaml", "modified")
	check(false)
	write("canonical.yaml", "expected")
	check(true)
	selectState("unknown")
	check(false)
}
