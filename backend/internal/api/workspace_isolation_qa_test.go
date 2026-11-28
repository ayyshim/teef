package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/scheduler"
	"github.com/ayyshim/teef/backend/internal/store"
	"github.com/ayyshim/teef/backend/internal/ws"
	"github.com/gorilla/websocket"
)

// isoFixture holds two workspaces seeded with one entity of each kind.
// Every B entity carries the marker "SECRET-B" so leaks are easy to grep.
type isoFixture struct {
	st     *store.Store
	h      http.Handler
	wsA    string
	wsB    string
	bShort map[string]string // kind -> B short ID
}

func newIsoFixture(t *testing.T) *isoFixture {
	t.Helper()
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("GEMINI_API_KEY", "")
	t.Setenv("OPENAI_API_KEY", "")

	st, err := store.New(context.Background(), nil, false)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	hub := ws.NewHub()
	srv := NewServer(Config{PublicURL: "http://localhost:8080", SimMode: true}, st, hub, scheduler.New(st, hub, true))
	f := &isoFixture{st: st, h: srv.Handler(), bShort: map[string]string{}}

	f.wsA = createWorkspace(t, f.h, "Iso A")
	f.wsB = createWorkspace(t, f.h, "Iso B")
	seedWorkspace(t, st, f.wsA, "a", "PUBLIC-A")
	seedWorkspace(t, st, f.wsB, "b", "SECRET-B")

	b, _ := st.GetBoard(f.wsB)
	for _, n := range b.Nodes {
		f.bShort[n.Type] = n.ShortID
	}
	f.bShort["inbox"] = b.InboxItems[0].ShortID
	f.bShort["att"] = b.Attachments[0].ShortID
	return f
}

func createWorkspace(t *testing.T, h http.Handler, name string) string {
	t.Helper()
	rr := doReq(h, http.MethodPost, "/api/workspaces", map[string]any{"name": name})
	if rr.Code != http.StatusCreated {
		t.Fatalf("create workspace %q: %d %s", name, rr.Code, rr.Body.String())
	}
	var b domain.Board
	_ = json.Unmarshal(rr.Body.Bytes(), &b)
	return b.ID
}

// seedWorkspace adds goal/agent/diff/memory/sticky nodes, an open approval and an attachment.
func seedWorkspace(t *testing.T, st *store.Store, wsID, p, marker string) {
	t.Helper()
	_, err := st.MutateBoard(wsID, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
		b.Nodes = append(b.Nodes,
			domain.CanvasNode{ID: p + "-goal", Type: "goal", Title: marker + " goal", Status: "active"},
			domain.CanvasNode{ID: p + "-agent", Type: "agent", Title: marker + " task", Persona: "Ada", Status: "running"},
			domain.CanvasNode{ID: p + "-diff", Type: "diff", FilePath: marker + ".md", ReviewStatus: "pending"},
			domain.CanvasNode{ID: p + "-mem", Type: "memory", Title: marker + " memory",
				Entries: []domain.MemoryEntry{{ID: p + "-entry", Text: marker + " fact", Category: "fact"}}},
			domain.CanvasNode{ID: p + "-sticky", Type: "sticky", Text: marker + " sticky"},
		)
		b.InboxItems = append(b.InboxItems, domain.InboxItem{
			ID: p + "-inbox", NodeID: p + "-diff", Kind: "diff_review", Title: marker + " approval", Status: "open",
		})
		b.Attachments = append(b.Attachments, domain.Attachment{
			ID: p + "-att", FileName: marker + ".txt", MimeType: "text/plain", ExtractedText: marker + " attachment",
		})
		return nil
	})
	if err != nil {
		t.Fatalf("seed %s: %v", wsID, err)
	}
}

func TestQAWorkspaceIsolationReads(t *testing.T) {
	f := newIsoFixture(t)

	// Scoped state for A must never carry B's board contents.
	rr := doReq(f.h, http.MethodGet, "/api/state?workspaceId="+f.wsA, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("GET state A: %d", rr.Code)
	}
	if strings.Contains(rr.Body.String(), "SECRET-B") {
		t.Fatalf("A's scoped state leaks B content")
	}
	if !strings.Contains(rr.Body.String(), "PUBLIC-A") {
		t.Fatalf("A's scoped state is missing its own content")
	}

	// Workspace list exposes metadata only.
	rr = doReq(f.h, http.MethodGet, "/api/workspaces", nil)
	if strings.Contains(rr.Body.String(), "SECRET-B") || strings.Contains(rr.Body.String(), "PUBLIC-A") {
		t.Fatalf("workspace list leaks board contents: %s", rr.Body.String())
	}

	// Unknown workspace is 404 for state and websocket.
	if rr := doReq(f.h, http.MethodGet, "/api/state?workspaceId=ws-missing", nil); rr.Code != http.StatusNotFound {
		t.Fatalf("state for unknown workspace: want 404, got %d", rr.Code)
	}

	// Fetching B's entities through A's routes, by full or short ID, is a 404.
	cases := []struct{ route, fullID, short string }{
		{"goals", "b-goal", f.bShort["goal"]},
		{"pods", "b-agent", f.bShort["agent"]},
		{"outputs", "b-diff", f.bShort["diff"]},
		{"memory", "b-mem", f.bShort["memory"]},
		{"attachments", "b-att", f.bShort["att"]},
	}
	for _, c := range cases {
		for _, id := range []string{c.fullID, c.short} {
			path := "/api/workspaces/" + f.wsA + "/" + c.route + "/" + id
			rr := doReq(f.h, http.MethodGet, path, nil)
			if rr.Code != http.StatusNotFound {
				t.Errorf("GET %s: want 404, got %d %s", path, rr.Code, rr.Body.String())
			}
			if strings.Contains(rr.Body.String(), "SECRET-B") {
				t.Errorf("GET %s leaks B content", path)
			}
		}
		// Sanity: the same entity is reachable through its own workspace.
		path := "/api/workspaces/" + f.wsB + "/" + c.route + "/" + c.fullID
		if rr := doReq(f.h, http.MethodGet, path, nil); rr.Code != http.StatusOK {
			t.Errorf("GET %s in own workspace: want 200, got %d", path, rr.Code)
		}
	}

	// List routes for A must not include B entities.
	for _, route := range []string{"goals", "pods", "outputs", "memory", "attachments"} {
		rr := doReq(f.h, http.MethodGet, "/api/workspaces/"+f.wsA+"/"+route, nil)
		if rr.Code != http.StatusOK {
			t.Errorf("list %s on A: %d", route, rr.Code)
		}
		if strings.Contains(rr.Body.String(), "SECRET-B") {
			t.Errorf("list %s on A leaks B content", route)
		}
	}
}

func TestQAWorkspaceIsolationWrites(t *testing.T) {
	f := newIsoFixture(t)
	before, _ := f.st.GetBoard(f.wsB)
	beforeJSON, _ := json.Marshal(before)

	writes := []struct {
		method, path string
		body         any
	}{
		{http.MethodPost, "/inbox/b-inbox/resolve", map[string]any{"action": "approve", "resolution": "hijack"}},
		{http.MethodPost, "/inbox/" + f.bShort["inbox"] + "/resolve", map[string]any{"action": "approve"}},
		{http.MethodPost, "/diffs/b-diff/approve", nil},
		{http.MethodPost, "/diffs/" + f.bShort["diff"] + "/approve", nil},
		{http.MethodPost, "/diffs/b-diff/request-changes", map[string]any{"feedback": "x"}},
		{http.MethodPost, "/diffs/b-diff/comments", map[string]any{"text": "hijack"}},
		{http.MethodDelete, "/memory/b-mem/entries/b-entry", nil},
		{http.MethodDelete, "/attachments/b-att", nil},
		{http.MethodPost, "/tasks/b-agent/disband", nil},
		{http.MethodPost, "/goals/b-goal/disband", nil},
		{http.MethodPost, "/goals/b-goal/close", nil},
		{http.MethodPatch, "/nodes/batch", map[string]any{"nodes": []map[string]any{{"id": "b-goal", "x": 999, "y": 999}}}},
	}
	for _, w := range writes {
		path := "/api/workspaces/" + f.wsA + w.path
		rr := doReq(f.h, w.method, path, w.body)
		if rr.Code < 400 {
			t.Errorf("%s %s via workspace A: want 4xx, got %d %s", w.method, path, rr.Code, rr.Body.String())
		}
	}

	after, _ := f.st.GetBoard(f.wsB)
	afterJSON, _ := json.Marshal(after)
	if string(beforeJSON) != string(afterJSON) {
		t.Fatalf("workspace B was mutated by requests addressed to workspace A")
	}
}

// readUntil reads events from conn until one satisfies stop, returning everything read.
func readUntil(t *testing.T, conn *websocket.Conn, stop func(raw string) bool) []string {
	t.Helper()
	var got []string
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	for {
		_, msg, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("ws read: %v (read so far: %d events)", err, len(got))
		}
		got = append(got, string(msg))
		if stop(string(msg)) {
			return got
		}
	}
}

func dialWorkspace(t *testing.T, base, wsID string) *websocket.Conn {
	t.Helper()
	url := "ws" + strings.TrimPrefix(base, "http") + "/ws/workspaces/" + wsID
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf("dial %s: %v", url, err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func TestQAWorkspaceIsolationRealtime(t *testing.T) {
	f := newIsoFixture(t)
	srv := httptest.NewServer(f.h)
	defer srv.Close()

	connA := dialWorkspace(t, srv.URL, f.wsA)
	connB := dialWorkspace(t, srv.URL, f.wsB)

	// Initial snapshots are scoped.
	initA := readUntil(t, connA, func(string) bool { return true })[0]
	if strings.Contains(initA, "SECRET-B") || !strings.Contains(initA, "PUBLIC-A") {
		t.Fatalf("initial A snapshot not scoped correctly")
	}
	initB := readUntil(t, connB, func(string) bool { return true })[0]
	if strings.Contains(initB, "PUBLIC-A") || !strings.Contains(initB, "SECRET-B") {
		t.Fatalf("initial B snapshot not scoped correctly")
	}

	// Mutate B, then A. Broadcasts are written synchronously per request, so A's
	// stream is ordered: anything from B would arrive before A's own event.
	if rr := doReq(f.h, http.MethodPost, "/api/workspaces/"+f.wsB+"/diffs/b-diff/comments", map[string]any{"text": "B-ONLY-COMMENT"}); rr.Code != http.StatusOK {
		t.Fatalf("comment on B: %d %s", rr.Code, rr.Body.String())
	}
	// A workspace-wide event (new workspace) fans out to every room.
	createWorkspace(t, f.h, "Iso C")
	if rr := doReq(f.h, http.MethodPost, "/api/workspaces/"+f.wsA+"/diffs/a-diff/comments", map[string]any{"text": "A-MARKER"}); rr.Code != http.StatusOK {
		t.Fatalf("comment on A: %d %s", rr.Code, rr.Body.String())
	}

	eventsA := readUntil(t, connA, func(raw string) bool { return strings.Contains(raw, "A-MARKER") })
	for _, ev := range eventsA {
		if strings.Contains(ev, "SECRET-B") || strings.Contains(ev, "B-ONLY-COMMENT") {
			t.Fatalf("workspace A received B content over realtime: %.300s", ev)
		}
		var env struct {
			WorkspaceID string `json:"workspaceId"`
		}
		_ = json.Unmarshal([]byte(ev), &env)
		if env.WorkspaceID != "" && env.WorkspaceID != f.wsA {
			t.Fatalf("A received event stamped for workspace %q", env.WorkspaceID)
		}
	}

	eventsB := readUntil(t, connB, func(raw string) bool { return strings.Contains(raw, "B-ONLY-COMMENT") })
	for _, ev := range eventsB {
		if strings.Contains(ev, "PUBLIC-A") {
			t.Fatalf("workspace B received A content over realtime")
		}
	}
}

func TestQAWorkspaceIsolationUnknownWorkspaceSocket(t *testing.T) {
	f := newIsoFixture(t)
	if rr := doReq(f.h, http.MethodGet, "/ws/workspaces/ws-missing", nil); rr.Code != http.StatusNotFound {
		t.Fatalf("ws for unknown workspace: want 404, got %d", rr.Code)
	}
}

func TestQAOrchestratorMessageScopesMentionsAndRefs(t *testing.T) {
	f := newIsoFixture(t)
	base := "/api/workspaces/" + f.wsA + "/orchestrator/messages"

	// Explicit goal / attachment refs from B are rejected before any mutation.
	for _, body := range []map[string]any{
		{"text": "hi", "goalId": "b-goal"},
		{"text": "hi", "goalId": f.bShort["goal"]},
		{"text": "hi", "attachmentIds": []string{"b-att"}},
		{"text": "hi", "attachmentIds": []string{f.bShort["att"]}},
	} {
		if rr := doReq(f.h, http.MethodPost, base, body); rr.Code != http.StatusNotFound {
			t.Errorf("POST %v: want 404, got %d %s", body, rr.Code, rr.Body.String())
		}
	}

	// Inline mentions of B's short IDs never pull B content into A's chat.
	text := "What about @t:" + f.bShort["agent"] + " @n:" + f.bShort["sticky"] + " @o:" + f.bShort["diff"] +
		" @a:" + f.bShort["att"] + " @i:" + f.bShort["inbox"] + " @g:" + f.bShort["goal"] + "?"
	rr := doReq(f.h, http.MethodPost, base, map[string]any{"text": text})
	if rr.Code != http.StatusOK {
		t.Fatalf("orchestrator message: %d %s", rr.Code, rr.Body.String())
	}
	a, _ := f.st.GetBoard(f.wsA)
	raw, _ := json.Marshal(a)
	if strings.Contains(string(raw), "SECRET-B") {
		t.Fatalf("workspace A board now contains B content after mentioning B short IDs")
	}
}
