package proc

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPIDLifecycleAndTailLogs(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "teef.pid")
	logFile := filepath.Join(dir, "teef.log")

	if err := WritePID(pidFile); err != nil {
		t.Fatal(err)
	}
	pid, alive := IsRunning(pidFile)
	if !alive || pid != os.Getpid() {
		t.Fatalf("expected current pid %d alive, got pid=%d alive=%v", os.Getpid(), pid, alive)
	}
	RemovePID(pidFile)
	if _, err := os.Stat(pidFile); !os.IsNotExist(err) {
		t.Fatalf("expected pidFile removed")
	}

	_ = os.WriteFile(logFile, []byte("line1\nline2\nline3\nline4\n"), 0o600)
	tail, err := TailLogs(logFile, 2)
	if err != nil || tail != "line3\nline4" {
		t.Fatalf("unexpected tail: %q err=%v", tail, err)
	}
}
