package browser

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ayyshim/teef/backend/internal/protocol"
)

func TestInstallerReportsDownloadAndInstalled(t *testing.T) {
	archive := buildZip(t, map[string]string{"chrome-headless-shell-linux64/" + binName(): "#!/bin/sh\necho fake\n"})
	var downloads atomic.Int32
	srv := fakeCfT(t, archive, &downloads)
	inst := newTestInstaller(t.TempDir(), srv)
	var logs []string
	inst.Logf = func(format string, args ...any) { logs = append(logs, fmt.Sprintf(format, args...)) }

	if _, ok := inst.Installed(); ok {
		t.Fatal("Installed before any download")
	}
	bin, err := inst.Ensure(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Join(logs, "\n")
	for _, want := range []string{"downloading Chromium headless-shell 1.2.3.4 for linux64", "download 25%", "download 50%", "download 75%", "Chromium 1.2.3.4 ready at " + bin} {
		if !strings.Contains(all, want) {
			t.Fatalf("logs missing %q:\n%s", want, all)
		}
	}
	info, ok := inst.Installed()
	if !ok || info.Version != "1.2.3.4" || info.Platform != "linux64" || info.Binary != bin || info.InstalledAt.IsZero() {
		t.Fatalf("Installed = %+v, %v", info, ok)
	}

	// A cached install is reused silently.
	logs = nil
	if _, err := inst.Ensure(context.Background()); err != nil || len(logs) != 0 {
		t.Fatalf("cached Ensure logged %v (err %v)", logs, err)
	}
	if err := os.Remove(bin); err != nil {
		t.Fatal(err)
	}
	if _, ok := inst.Installed(); ok {
		t.Fatal("Installed with the binary missing")
	}
}

func TestRuntimeRecordsSessionsForStatus(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(sessionsPath(dir), []byte(`[{"podId":"stale","state":"agent"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	r := NewRuntime(dir, nil)
	t.Cleanup(r.Close)
	if list, err := ReadSessions(dir); err != nil || len(list) != 0 {
		t.Fatalf("sessions after start = %+v, %v; want none (stale entries cleared)", list, err)
	}

	now := time.Now().UTC()
	r.record(protocol.BrowserStatus{NodeID: "pod-1", WorkspaceID: "ws-1", State: protocol.BrowserStateStarting, UpdatedAt: now})
	r.record(protocol.BrowserStatus{NodeID: "pod-2", WorkspaceID: "ws-1", State: protocol.BrowserStateAwaitingOperator, Reason: "2FA code", URL: "https://example.com/", UpdatedAt: now})
	list, err := ReadSessions(dir)
	if err != nil || len(list) != 2 || list[0].PodID != "pod-1" || list[0].State != "starting" || list[1].Reason != "2FA code" {
		t.Fatalf("sessions = %+v, %v", list, err)
	}
	r.record(protocol.BrowserStatus{NodeID: "pod-1", State: protocol.BrowserStateClosed})
	if list, _ := ReadSessions(dir); len(list) != 1 || list[0].PodID != "pod-2" {
		t.Fatalf("closed session still listed: %+v", list)
	}
}
