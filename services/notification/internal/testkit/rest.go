package testkit

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// RegisteredREST follows the same authority for the router and handler tests.
// Never fall back to a leftover draft when the registry selects publication.
func RegisteredREST(t testing.TB, name string) []byte {
	t.Helper()
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate REST test source")
	}
	data, err := readRegisteredREST(filepath.Join(filepath.Dir(source), "../../../.."), name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func readRegisteredREST(root, name string) ([]byte, error) {
	raw, err := os.ReadFile(filepath.Join(root, "docs/architecture/contracts/notification/rest-contracts.json"))
	if err != nil {
		return nil, err
	}
	var registry struct {
		Contracts map[string]struct {
			State     string `json:"state"`
			Owner     string `json:"owner_change"`
			Draft     string `json:"draft_relative_path"`
			Canonical string `json:"canonical_path"`
			SHA256    string `json:"sha256"`
		} `json:"contracts"`
	}
	if err = json.Unmarshal(raw, &registry); err != nil {
		return nil, err
	}
	entry, ok := registry.Contracts[name]
	if !ok {
		return nil, fmt.Errorf("unregistered REST artifact %q", name)
	}
	path := filepath.Join(root, entry.Canonical)
	switch entry.State {
	case "published":
	case "draft", "reviewed":
		changes := filepath.Join(root, "openspec/changes")
		path = filepath.Join(changes, entry.Owner, entry.Draft)
		if _, e := os.Stat(path); os.IsNotExist(e) {
			matches, e := filepath.Glob(filepath.Join(changes, "archive", "*-"+entry.Owner, entry.Draft))
			if e != nil || len(matches) != 1 {
				return nil, fmt.Errorf("missing or ambiguous archived REST artifact %q", name)
			}
			path = matches[0]
		}
	default:
		return nil, fmt.Errorf("unsupported REST state for %q", name)
	}
	raw, err = os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if fmt.Sprintf("%x", sha256.Sum256(raw)) != entry.SHA256 {
		return nil, fmt.Errorf("registered REST hash mismatch: %s", name)
	}
	return raw, nil
}
