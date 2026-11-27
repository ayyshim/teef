package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/scheduler"
	"github.com/ayyshim/teef/backend/internal/store"
	"github.com/ayyshim/teef/backend/internal/ws"
)

func TestWorkspaceSettingsLogoArchiveAndTeamMemberAvatarModel(t *testing.T) {
	st, err := store.New(context.Background(), nil, false)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	hub := ws.NewHub()
	sched := scheduler.New(st, hub, false)
	srv := NewServer(Config{PublicURL: "http://localhost:8080", AuthRequired: false, SimMode: false}, st, hub, sched)
	h := srv.Handler()

	// 1. Live DiceBear rings SVG endpoint
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/avatars/rings?seed=Ada", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("avatar rings status = %d", rec.Code)
	}
	if !strings.Contains(rec.Header().Get("Content-Type"), "image/svg+xml") || !strings.Contains(rec.Body.String(), "<svg") {
		t.Fatalf("expected SVG response, got ct=%q body=%q", rec.Header().Get("Content-Type"), rec.Body.String())
	}

	// 2. Save team member with model -> backend generates dicebear rings avatarUrl
	teamPayload := domain.AgentTeam{
		Name:   "Core Platform",
		Domain: "Engineering",
		Members: []domain.TeamMember{
			{
				Name:        "Ada",
				Role:        "Go Backend Engineer",
				Monogram:    "AD",
				AccentHex:   "#E05A47",
				CliRuntime:  "Claude Code",
				Model:       "claude-opus-4-6",
				EffortLevel: "high",
				Autonomy:    "ask_risky",
			},
		},
	}
	raw, _ := json.Marshal(teamPayload)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/teams", strings.NewReader(string(raw)))
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("save team status = %d body=%s", rec.Code, rec.Body.String())
	}
	var savedTeam domain.AgentTeam
	if err := json.Unmarshal(rec.Body.Bytes(), &savedTeam); err != nil {
		t.Fatalf("decode team: %v", err)
	}
	if len(savedTeam.Members) != 1 {
		t.Fatalf("expected 1 member, got %d", len(savedTeam.Members))
	}
	if savedTeam.Members[0].Model != "claude-opus-4-6" {
		t.Fatalf("expected model claude-opus-4-6, got %q", savedTeam.Members[0].Model)
	}
	if !strings.HasPrefix(savedTeam.Members[0].AvatarURL, "data:image/svg+xml") {
		t.Fatalf("expected generated dicebear rings data URI, got %q", savedTeam.Members[0].AvatarURL)
	}

	// 3. Update workspace name, subtitle, logo, and archive it (auto-creates fresh active workspace)
	wsID := st.Snapshot().Boards[0].ID
	patchBody := `{"name":"Billing Engine","subtitle":"Go + Postgres","logo":"data:image/svg+xml;base64,PHN2Zz48L3N2Zz4=","archived":true}`
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPatch, "/api/workspaces/"+wsID, strings.NewReader(patchBody))
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch workspace status = %d body=%s", rec.Code, rec.Body.String())
	}
	var patchResp struct {
		Board    domain.Board             `json:"board"`
		Snapshot domain.WorkspaceSnapshot `json:"snapshot"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &patchResp); err != nil {
		t.Fatalf("decode patch response: %v", err)
	}
	if patchResp.Board.Name != "Billing Engine" || !patchResp.Board.Archived || patchResp.Board.Logo == "" {
		t.Fatalf("unexpected patched board: %+v", patchResp.Board)
	}
	if len(patchResp.Snapshot.Boards) != 2 {
		t.Fatalf("expected auto-created fresh active workspace after archiving only board, got %d boards", len(patchResp.Snapshot.Boards))
	}
	if patchResp.Snapshot.Boards[1].Archived {
		t.Fatalf("expected replacement board to be active")
	}
}
