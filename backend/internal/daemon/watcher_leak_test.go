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
