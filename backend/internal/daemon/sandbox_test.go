package daemon

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSandboxBlocksTraversalAndSymlinkEscape(t *testing.T) {
	base := t.TempDir()
	allowed := filepath.Join(base, "allowed")
	outside := filepath.Join(base, "secret")
	if err := os.MkdirAll(allowed, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	secretFile := filepath.Join(outside, "keys.txt")
	if err := os.WriteFile(secretFile, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	escapeLink := filepath.Join(allowed, "escape")
	if err := os.Symlink(outside, escapeLink); err != nil {
		t.Fatal(err)
	}

	sb, err := NewSandbox([]string{allowed})
	if err != nil {
		t.Fatal(err)
	}

	// Valid subdir inside allowed root
	okPath, err := sb.Validate(filepath.Join(allowed, "sub", "brief.md"))
	if err != nil || okPath == "" {
		t.Fatalf("expected valid path inside sandbox, got err=%v", err)
	}

	// Traversal outside root
	if _, err := sb.Validate(filepath.Join(allowed, "..", "secret", "keys.txt")); !errors.Is(err, ErrPathOutsideSandbox) {
		t.Fatalf("expected ErrPathOutsideSandbox for traversal, got %v", err)
	}

	// Symlink pointing outside root
	if _, err := sb.Validate(filepath.Join(escapeLink, "keys.txt")); !errors.Is(err, ErrPathOutsideSandbox) {
		t.Fatalf("expected ErrPathOutsideSandbox for symlink escape, got %v", err)
	}
}
