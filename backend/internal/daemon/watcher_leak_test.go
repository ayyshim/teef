package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ayyshim/teef/backend/internal/protocol"
)

func openFDs(t *testing.T) int {
	t.Helper()
	ents, err := os.ReadDir("/dev/fd")
	if err != nil {
		t.Skip("no /dev/fd")
	}
	return len(ents)
}

// Closing a job's watcher releases every file descriptor it opened.
func TestDirWatcherCloseReleasesFDs(t *testing.T) {
	root := t.TempDir()
	for d := 0; d < 5; d++ {
		sub := filepath.Join(root, fmt.Sprintf("d%d", d))
		_ = os.MkdirAll(sub, 0o755)
		for f := 0; f < 40; f++ {
			_ = os.WriteFile(filepath.Join(sub, fmt.Sprintf("f%d.txt", f)), []byte("x"), 0o644)
		}
	}
	before := openFDs(t)
	dw, err := StartDirWatcher(root, func(protocol.DiffProducedPayload) {})
	if err != nil {
		t.Fatal(err)
	}
	during := openFDs(t)
	dw.Close()
	time.Sleep(100 * time.Millisecond)
	after := openFDs(t)
	t.Logf("fds before=%d during=%d after=%d", before, during, after)
	if after > before+2 {
		t.Fatalf("watcher leaked %d fds after Close", after-before)
	}
}

// A job's watcher stays within its descriptor budget and skips generated trees, but still
// reports edits in what it watches.
func TestDirWatcherStaysWithinBudget(t *testing.T) {
	old := maxWatchedEntries
	maxWatchedEntries = 50
	t.Cleanup(func() { maxWatchedEntries = old })

	root := t.TempDir()
	for _, d := range []string{"a", "b", "c", ".venv", "__pycache__"} {
		sub := filepath.Join(root, d)
		_ = os.MkdirAll(sub, 0o755)
		for f := 0; f < 30; f++ {
			_ = os.WriteFile(filepath.Join(sub, fmt.Sprintf("f%d.txt", f)), []byte("x"), 0o644)
		}
	}
	before := openFDs(t)
	diffs := make(chan string, 4)
	dw, err := StartDirWatcher(root, func(p protocol.DiffProducedPayload) { diffs <- p.FilePath })
	if err != nil {
		t.Fatal(err)
	}
	defer dw.Close()
	if used := openFDs(t) - before; used > maxWatchedEntries+2 {
		t.Fatalf("watcher holds %d fds, budget %d", used, maxWatchedEntries)
	}
	if err := os.WriteFile(filepath.Join(root, "a", "f1.txt"), []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	select {
	case p := <-diffs:
		if p != "a/f1.txt" {
			t.Fatalf("diff for %q", p)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no diff for an edit inside the watched part")
	}
}
