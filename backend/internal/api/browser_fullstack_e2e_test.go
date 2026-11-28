package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ayyshim/teef/backend/internal/browser"
	"github.com/ayyshim/teef/backend/internal/daemon"
	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/scheduler"
	"github.com/ayyshim/teef/backend/internal/store"
	"github.com/ayyshim/teef/backend/internal/ws"
)

const fullstackPage = `<!doctype html><title>Teef Verify</title>
<form onsubmit="document.getElementById('status').textContent='verified:'+document.getElementById('code').value;return false">
<input id="code" autofocus><button>Continue</button></form><p id="status">pending</p>`

// TestBrowserFullStack drives the whole feature: a real hub, a real teefd tunnel, a real
// Claude Code pod and a real Chromium. The agent asks for help; the Operator takes over
// through the hub API, types into the page, and hands back; the agent reads the result.
// Opt in with TEEF_BROWSER_E2E=1 TEEF_BROWSER_CLAUDE_E2E=1 (one small model call).
func TestBrowserFullStack(t *testing.T) {
	if os.Getenv("TEEF_BROWSER_E2E") != "1" || os.Getenv("TEEF_BROWSER_CLAUDE_E2E") != "1" {
		t.Skip("set TEEF_BROWSER_E2E=1 TEEF_BROWSER_CLAUDE_E2E=1 to run the full browser stack")
	}
	if _, err := exec.LookPath("claude"); err != nil {
		t.Skip("claude CLI not installed")
	}
	cache := os.Getenv("TEEF_BROWSER_CACHE")
	if cache == "" {
		base, _ := os.UserCacheDir()
		cache = filepath.Join(base, "teef-browser-e2e")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()
	chromium, err := (&browser.Installer{Dir: cache}).Ensure(ctx)
	if err != nil {
		t.Fatalf("install chromium: %v", err)
	}
	t.Setenv("TEEF_CHROMIUM_PATH", chromium)

	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(fullstackPage))
	}))
	defer page.Close()

	st, err := store.New(context.Background(), nil, false)
	if err != nil {
		t.Fatal(err)
	}
	hub := ws.NewHub()
	sched := scheduler.New(st, hub, false)
	h := NewServer(Config{PublicURL: "http://localhost:8080", AttachmentsDir: t.TempDir()}, st, hub, sched).Handler()
	hubSrv := httptest.NewServer(h)
	defer hubSrv.Close()

	// Pair a device and run a real teefd tunnel against the hub.
	var tok struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(doReq(h, http.MethodPost, "/api/devices/pair-token", nil).Body.Bytes(), &tok)
	work := t.TempDir()
	rr := doReq(h, http.MethodPost, "/api/devices/pair", map[string]any{
		"token": tok.Code, "name": "e2e-mac", "hostname": "e2e-mac.local", "os": "macOS",
		"installedClis": []string{"Claude Code"},
		"directories":   []domain.DeviceDirectory{{ID: "dir-e2e", Path: work, RepoName: "e2e"}},
	})
	var pair struct {
		Device      domain.ClientDevice `json:"device"`
		DeviceToken string              `json:"deviceToken"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &pair); err != nil || pair.DeviceToken == "" {
		t.Fatalf("pair: %d %s", rr.Code, rr.Body.String())
	}
	cfgDir := t.TempDir()
	tunnel, err := daemon.NewTunnel(&daemon.Config{
		HubURL: hubSrv.URL, DeviceID: pair.Device.ID, DeviceName: "e2e-mac", DeviceToken: pair.DeviceToken,
		SharedDirs: []domain.DeviceDirectory{{ID: "dir-e2e", Path: work}},
	}, filepath.Join(cfgDir, "device.json"), daemon.BuiltinAdapters(nil))
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = tunnel.Run(ctx) }()
	waitUntil(t, 10*time.Second, "device connects", func() bool { return hub.IsDeviceConnected(pair.Device.ID) })

	wsID := createWorkspace(t, h, "Browser E2E")
	pod := domain.CanvasNode{
		ID: "pod-e2e", Type: "agent", Status: "running", Persona: "Maya", Title: "Verify the page",
		DeviceID: pair.Device.ID, WorkingDir: work, CliRuntime: "Claude Code", Model: "haiku", EffortLevel: "low",
		Summary: "Use the teef-browser navigate tool to open " + page.URL + ". Then call its request_help tool with reason " +
			"\"E2E: enter the verification code\" and kind \"2fa\". When it returns, use its read tool with selector #status " +
			"and reply with exactly the text you read. Do not use any other tools.",
		Width: 300, Height: 200,
	}
	if _, err := st.MutateBoard(wsID, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
		b.Nodes = append(b.Nodes, pod)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !sched.DispatchPod(wsID, pod) {
		t.Fatal("dispatch failed")
	}

	base := "/api/workspaces/" + wsID + "/browser"
	session := func() (scheduler.WebBrowserSession, bool) {
		var out struct {
			Sessions []scheduler.WebBrowserSession `json:"sessions"`
		}
		_ = json.Unmarshal(doReq(h, http.MethodGet, base, nil).Body.Bytes(), &out)
		for _, s := range out.Sessions {
			if s.PodID == "pod-e2e" {
				return s, true
			}
		}
		return scheduler.WebBrowserSession{}, false
	}
	waitUntil(t, 3*time.Minute, "agent asks for help", func() bool {
		s, ok := session()
		return ok && s.State == "awaiting_operator"
	})
	s, _ := session()
	if !strings.Contains(s.Reason, "E2E") || !strings.HasPrefix(s.URL, page.URL) {
		t.Fatalf("awaiting session = %+v", s)
	}
	b, _ := st.GetBoard(wsID)
	for _, n := range b.Nodes {
		if n.ID == "pod-e2e" && !strings.HasPrefix(n.WaitingOn, "Browser needs you: ") {
			t.Fatalf("pod waitingOn = %q", n.WaitingOn)
		}
	}

	if rr := doReq(h, http.MethodPost, base+"/pod-e2e/takeover", nil); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "operator_active") {
		t.Fatalf("takeover = %d %s", rr.Code, rr.Body.String())
	}
	for _, in := range []map[string]any{
		{"kind": "key", "action": "down", "key": "4", "code": "Digit4", "text": "4"},
		{"kind": "key", "action": "up", "key": "4", "code": "Digit4"},
		{"kind": "key", "action": "down", "key": "2", "code": "Digit2", "text": "2"},
		{"kind": "key", "action": "up", "key": "2", "code": "Digit2"},
		{"kind": "key", "action": "down", "key": "Enter", "code": "Enter"},
		{"kind": "key", "action": "up", "key": "Enter", "code": "Enter"},
	} {
		if rr := doReq(h, http.MethodPost, base+"/pod-e2e/input", in); rr.Code != http.StatusNoContent {
			t.Fatalf("input %v = %d %s", in, rr.Code, rr.Body.String())
		}
	}
	time.Sleep(500 * time.Millisecond) // input is applied asynchronously on the device
	if rr := doReq(h, http.MethodPost, base+"/pod-e2e/handback", nil); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "agent_active") {
		t.Fatalf("handback = %d %s", rr.Code, rr.Body.String())
	}

	var done domain.CanvasNode
	waitUntil(t, 3*time.Minute, "job completes", func() bool {
		b, _ := st.GetBoard(wsID)
		for _, n := range b.Nodes {
			if n.ID == "pod-e2e" && (n.Status == "done" || n.Status == "error") {
				done = n
				return true
			}
		}
		return false
	})
	if done.Status != "done" || !strings.Contains(done.ResultSummary, "verified:42") {
		t.Fatalf("pod finished %s with summary %q (error %q)", done.Status, done.ResultSummary, done.ErrorMessage)
	}
	waitUntil(t, 10*time.Second, "session closes after the job", func() bool {
		_, ok := session()
		return !ok
	})
}

func waitUntil(t *testing.T, d time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting: %s", what)
		}
		time.Sleep(100 * time.Millisecond)
	}
}
