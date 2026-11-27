package daemon

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ayyshim/teef/backend/internal/protocol"
)

func TestListFilesSandboxAndSearch(t *testing.T) {
	tmp := t.TempDir()
	allowed := filepath.Join(tmp, "repo")
	outside := filepath.Join(tmp, "secret")
	if err := os.MkdirAll(filepath.Join(allowed, "backend", "api"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(allowed, "node_modules", "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(allowed, "README.md"), []byte("# repo"), 0o644)
	_ = os.WriteFile(filepath.Join(allowed, "backend", "api", "server.go"), []byte("package api"), 0o644)
	_ = os.WriteFile(filepath.Join(allowed, "node_modules", "pkg", "index.js"), []byte(""), 0o644)
	_ = os.WriteFile(filepath.Join(outside, "passwords.txt"), []byte("secret"), 0o644)

	sb, err := NewSandbox([]string{allowed})
	if err != nil {
		t.Fatal(err)
	}

	// 1. Empty query lists root + top-level entries (and excludes node_modules)
	res := ListFiles(sb, protocol.ListFilesReqPayload{Query: ""})
	if len(res.Entries) < 2 {
		t.Fatalf("expected root + children, got %+v", res.Entries)
	}
	for _, e := range res.Entries {
		if e.Name == "node_modules" {
			t.Fatalf("node_modules should be skipped")
		}
	}

	// 2. Fuzzy filename search finds server.go
	res = ListFiles(sb, protocol.ListFilesReqPayload{Query: "server.go"})
	if len(res.Entries) == 0 || res.Entries[0].Name != "server.go" {
		t.Fatalf("expected server.go first, got %+v", res.Entries)
	}

	// 3. Path browse with trailing slash lists directory children
	res = ListFiles(sb, protocol.ListFilesReqPayload{Query: filepath.Join(allowed, "backend") + "/"})
	if len(res.Entries) != 1 || res.Entries[0].Name != "api" || !res.Entries[0].IsDir {
		t.Fatalf("expected api dir inside backend/, got %+v", res.Entries)
	}

	// 4. Outside sandbox path returns nothing
	res = ListFiles(sb, protocol.ListFilesReqPayload{Query: outside + "/"})
	if len(res.Entries) != 0 {
		t.Fatalf("expected outside sandbox path to return no entries, got %+v", res.Entries)
	}

	// 5. ReadFile reads allowed UTF-8 text file and rejects outside sandbox
	rf := ReadFile(sb, protocol.ReadFileReqPayload{Path: filepath.Join(allowed, "README.md")})
	if rf.Error != "" || rf.Content != "# repo" {
		t.Fatalf("expected README.md content, got %+v", rf)
	}
	rfDir := ReadFile(sb, protocol.ReadFileReqPayload{Path: allowed})
	if rfDir.Error != "" || !rfDir.IsDir || rfDir.Content == "" {
		t.Fatalf("expected directory listing, got %+v", rfDir)
	}
	rfOut := ReadFile(sb, protocol.ReadFileReqPayload{Path: filepath.Join(outside, "passwords.txt")})
	if rfOut.Error == "" || rfOut.Content != "" {
		t.Fatalf("expected outside sandbox rejection, got %+v", rfOut)
	}

	// 6. ReadFile cleanly trims mid-rune UTF-8 truncation boundary (regression for multi-byte chars at maxBytes)
	mdPath := filepath.Join(allowed, "design.md")
	// 10 ASCII bytes + 3-byte em-dash "—" (bytes 10,11,12) + trailing text -> truncating at 11 splits the rune
	_ = os.WriteFile(mdPath, []byte("0123456789—after"), 0o644)
	rfTrunc := ReadFile(sb, protocol.ReadFileReqPayload{Path: mdPath, MaxBytes: 11})
	if rfTrunc.Error != "" || !rfTrunc.Truncated || rfTrunc.Content != "0123456789" {
		t.Fatalf("expected clean UTF-8 boundary truncation, got %+v", rfTrunc)
	}
}
