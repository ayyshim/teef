package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"

	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/scheduler"
	"github.com/ayyshim/teef/backend/internal/store"
	"github.com/ayyshim/teef/backend/internal/ws"
)

// tinyPNG is a valid 1x1 PNG header + IHDR (enough for MIME sniffing).
var tinyPNG = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89")

func newAttachmentServer(t *testing.T) (*store.Store, http.Handler, string) {
	t.Helper()
	st, err := store.New(context.Background(), nil, false)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	hub := ws.NewHub()
	srv := NewServer(Config{PublicURL: "http://localhost:8080", SimMode: true, AttachmentsDir: t.TempDir()}, st, hub, scheduler.New(st, hub, true))
	h := srv.Handler()
	wsID := createWorkspace(t, h, "Attach WS")
	return st, h, wsID
}

func seedGoalAndPod(t *testing.T, st *store.Store, wsID string) (goalID, podID string) {
	t.Helper()
	goalID, podID = "goal-att", "pod-att"
	_, err := st.MutateBoard(wsID, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
		b.Nodes = append(b.Nodes,
			domain.CanvasNode{ID: goalID, Type: "goal", Title: "G", SpawnedTaskIDs: []string{podID}, Width: 300, Height: 100},
			domain.CanvasNode{ID: podID, Type: "agent", Title: "P", Status: "running", Width: 300, Height: 100},
		)
		return nil
	})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	return goalID, podID
}

func TestAttachmentAddedEventCarriesScope(t *testing.T) {
	st, h, wsID := newAttachmentServer(t)
	goalID, podID := seedGoalAndPod(t, st, wsID)
	srv := httptest.NewServer(h)
	defer srv.Close()
	conn := dialWorkspace(t, srv.URL, wsID)
	readUntil(t, conn, func(raw string) bool { return strings.Contains(raw, "SNAPSHOT") })

	rr := uploadMultipart(t, h, "/api/workspaces/"+wsID+"/attachments", "trace.log", []byte("boom"), map[string]string{"podId": podID})
	if rr.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", rr.Code, rr.Body.String())
	}
	events := readUntil(t, conn, func(raw string) bool { return strings.Contains(raw, "ATTACHMENT_ADDED") })
	var ev struct {
		WorkspaceID string         `json:"workspaceId"`
		Payload     map[string]any `json:"payload"`
	}
	if err := json.Unmarshal([]byte(events[len(events)-1]), &ev); err != nil {
		t.Fatalf("decode event: %v", err)
	}
	if ev.WorkspaceID != wsID || ev.Payload["workspaceId"] != wsID || ev.Payload["goalId"] != goalID || ev.Payload["podId"] != podID {
		t.Fatalf("event scope missing: %+v", ev)
	}
}

func TestUploadSniffsMimeAndHardensDownload(t *testing.T) {
	_, h, wsID := newAttachmentServer(t)

	// A PNG declared as text/plain is detected as an image.
	rr := uploadMultipart(t, h, "/api/workspaces/"+wsID+"/attachments", "shot.txt", tinyPNG, nil)
	if rr.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", rr.Code, rr.Body.String())
	}
	var resp struct {
		Attachment domain.Attachment `json:"attachment"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &resp)
	if resp.Attachment.MimeType != "image/png" {
		t.Fatalf("expected sniffed image/png, got %q", resp.Attachment.MimeType)
	}

	// Active content is never rendered inline from the app origin.
	rr = uploadMultipart(t, h, "/api/workspaces/"+wsID+"/attachments", "page.html", []byte("<html><script>alert(1)</script></html>"), nil)
	_ = json.Unmarshal(rr.Body.Bytes(), &resp)
	dl := doReq(h, http.MethodGet, "/api/workspaces/"+wsID+"/attachments/"+resp.Attachment.ID+"/content", nil)
	if dl.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("missing nosniff header")
	}
	if !strings.HasPrefix(dl.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("html must download, got %q", dl.Header().Get("Content-Disposition"))
	}
}

func TestExtractPDFTextFallsBackToPdftotext(t *testing.T) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext not installed")
	}
	// Hex-encoded string: invisible to the cheap literal-string scanner.
	pdf := "%PDF-1.4\n1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n2 0 obj<</Type/Pages/Kids[3 0 R]/Count 1>>endobj\n" +
		"3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 200 100]/Contents 4 0 R/Resources<</Font<</F1 5 0 R>>>>>>endobj\n" +
		"4 0 obj<</Length 44>>stream\nBT /F1 12 Tf 10 50 Td <48656c6c6f20486578> Tj ET\nendstream endobj\n" +
		"5 0 obj<</Type/Font/Subtype/Type1/BaseFont/Helvetica>>endobj\ntrailer<</Root 1 0 R/Size 6>>\n%%EOF\n"
	txt, _ := extractAttachmentText("doc.pdf", "application/pdf", []byte(pdf))
	if !strings.Contains(txt, "Hello Hex") {
		t.Fatalf("expected pdftotext fallback text, got %q", txt)
	}
}

func TestGoalSteerTargetsAndDirective(t *testing.T) {
	b := &domain.Board{Nodes: []domain.CanvasNode{
		{ID: "g", Type: "goal", SpawnedTaskIDs: []string{"p1", "p2", "p3"}},
		{ID: "p1", Type: "agent", Status: "running"},
		{ID: "p2", Type: "agent", Status: "done"},
		{ID: "p3", Type: "agent", Status: "revising"},
		{ID: "other", Type: "agent", Status: "running"},
	}}
	pods := activePodsForGoal(b, "g")
	if len(pods) != 2 || pods[0].ID != "p1" || pods[1].ID != "p3" {
		t.Fatalf("unexpected steer targets: %+v", pods)
	}

	d := attachmentDirective([]domain.Attachment{{ShortID: "ab12", FileName: "a.txt", MimeType: "text/plain", StoragePath: "/x/a.txt", ExtractedText: "hello"}})
	for _, want := range []string{"@a:ab12", "/x/a.txt"} {
		if !strings.Contains(d, want) {
			t.Errorf("directive missing %q: %s", want, d)
		}
	}
	if strings.Contains(d, "hello") {
		t.Errorf("directive repeats the extracted text the resumed job already carries: %s", d)
	}
}

// Files sent without goal_id must not be linked to whichever goal is first on the board (or steer
// its pods); the orchestrator links them to the goal it creates. With goal_id they link to that goal.
func TestOrchestratorMessageLinksAttachmentsOnlyToExplicitGoal(t *testing.T) {
	st, err := store.New(context.Background(), nil, false)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	// Keep the detached orchestrator turn offline (no devices, no API provider).
	st.UpdateSettings(func(cur *domain.HubSettings) { cur.Orchestrator.Provider = "device_cli" })
	hub := ws.NewHub()
	h := NewServer(Config{PublicURL: "http://localhost:8080", AttachmentsDir: t.TempDir()}, st, hub, scheduler.New(st, hub, false)).Handler()
	wsID := createWorkspace(t, h, "Live WS")
	goalID, _ := seedGoalAndPod(t, st, wsID)

	send := func(fileName string, body map[string]any) domain.Attachment {
		t.Helper()
		var up struct {
			Attachment domain.Attachment `json:"attachment"`
		}
		_ = json.Unmarshal(uploadMultipart(t, h, "/api/workspaces/"+wsID+"/attachments", fileName, []byte("spec"), nil).Body.Bytes(), &up)
		body["attachmentIds"] = []string{up.Attachment.ID}
		rr := doReq(h, http.MethodPost, "/api/workspaces/"+wsID+"/orchestrator/messages", body)
		if rr.Code != http.StatusOK {
			t.Fatalf("message: %d %s", rr.Code, rr.Body.String())
		}
		var out struct {
			Board domain.Board `json:"board"`
		}
		_ = json.Unmarshal(rr.Body.Bytes(), &out)
		for _, a := range out.Board.Attachments {
			if a.ID == up.Attachment.ID {
				return a
			}
		}
		t.Fatalf("attachment %q missing from board", up.Attachment.ID)
		return domain.Attachment{}
	}

	if a := send("brief.txt", map[string]any{"text": "New goal: build the landing page"}); a.GoalID != "" {
		t.Fatalf("message without goal_id linked attachment to %q", a.GoalID)
	}
	if a := send("mid.txt", map[string]any{"text": "use this", "goal_id": goalID}); a.GoalID != goalID {
		t.Fatalf("goal_id message linked attachment to %q, want %q", a.GoalID, goalID)
	}
}
