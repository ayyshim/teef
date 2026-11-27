package api

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/scheduler"
	"github.com/ayyshim/teef/backend/internal/store"
	"github.com/ayyshim/teef/backend/internal/ws"
)

func TestEndToEndMultiDeviceOrchestratorLifecycle(t *testing.T) {
	st, err := store.New(context.Background(), nil, true)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	hub := ws.NewHub()
	sched := scheduler.New(st, hub, false)
	srv := NewServer(Config{PublicURL: "http://localhost:8080", AuthRequired: false, SimMode: true}, st, hub, sched)
	h := srv.Handler()

	// 1. Pair 2 distinct client devices via one-time pairing codes
	pairDevice := func(name, osName, dirPath string, clis []string) domain.ClientDevice {
		rrTok := doReq(h, http.MethodPost, "/api/devices/pair-token", nil)
		if rrTok.Code != http.StatusOK {
			t.Fatalf("pair-token failed: %d", rrTok.Code)
		}
		var tokResp struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal(rrTok.Body.Bytes(), &tokResp)

		rrPair := doReq(h, http.MethodPost, "/api/devices/pair", map[string]any{
			"token":         tokResp.Code,
			"name":          name,
			"hostname":      name + ".local",
			"os":            osName,
			"installedClis": clis,
			"directories": []domain.DeviceDirectory{{
				ID: "dir-" + name, Path: dirPath, RepoName: name + "-repo", Branch: "main", Stack: "Go · Markdown",
			}},
		})
		if rrPair.Code != http.StatusOK {
			t.Fatalf("pair failed for %s: %d %s", name, rrPair.Code, rrPair.Body.String())
		}
		var pairResp struct {
			Device      domain.ClientDevice `json:"device"`
			DeviceToken string              `json:"deviceToken"`
		}
		_ = json.Unmarshal(rrPair.Body.Bytes(), &pairResp)
		if pairResp.DeviceToken == "" {
			t.Fatalf("expected deviceToken for %s", name)
		}
		if _, err := st.AuthenticateDevice(pairResp.DeviceToken); err != nil {
			t.Fatalf("paired device token failed authentication: %v", err)
		}
		return pairResp.Device
	}

	dev1 := pairDevice("laptop-mac", "macOS", "/tmp/work-mac", []string{"Claude Code", "Gemini CLI"})
	dev2 := pairDevice("rig-linux", "Linux", "/tmp/work-linux", []string{"Codex CLI", "Antigravity CLI"})

	// 2. Create fresh workspace and mount both devices' folders
	rrWS := doReq(h, http.MethodPost, "/api/workspaces", map[string]string{
		"name": "E2E Multi-Device Hub", "activeTeamId": "team-fullstack",
	})
	if rrWS.Code != http.StatusCreated {
		t.Fatalf("create workspace failed: %d", rrWS.Code)
	}
	var board domain.Board
	_ = json.Unmarshal(rrWS.Body.Bytes(), &board)

	for _, d := range []domain.ClientDevice{dev1, dev2} {
		rrMount := doReq(h, http.MethodPost, "/api/workspaces/"+board.ID+"/mounts/toggle", map[string]string{
			"deviceId": d.ID, "directoryId": d.Directories[0].ID,
		})
		if rrMount.Code != http.StatusOK {
			t.Fatalf("mount toggle failed: %d", rrMount.Code)
		}
	}

	// Add an Operator-owned frame to confirm it survives Close & Archive
	rrOpFrame := doReq(h, http.MethodPost, "/api/workspaces/"+board.ID+"/operator-nodes", map[string]any{
		"type": "frame", "x": 1800, "y": 80,
	})
	if rrOpFrame.Code != http.StatusCreated {
		t.Fatalf("create operator frame failed: %d", rrOpFrame.Code)
	}
	var opFrameResp struct {
		Node domain.CanvasNode `json:"node"`
	}
	_ = json.Unmarshal(rrOpFrame.Body.Bytes(), &opFrameResp)

	// 3. Decompose goal via Orchestrator chat
	rrGoal := doReq(h, http.MethodPost, "/api/workspaces/"+board.ID+"/orchestrator/messages", map[string]any{
		"text": "Create a goal to build a distributed webhook retry queue in Go",
	})
	if rrGoal.Code != http.StatusOK {
		t.Fatalf("orchestrator create goal failed: %d %s", rrGoal.Code, rrGoal.Body.String())
	}
	var goalResp struct {
		Board domain.Board `json:"board"`
	}
	_ = json.Unmarshal(rrGoal.Body.Bytes(), &goalResp)
	var goalID, firstAgentID, firstInboxID string
	for _, n := range goalResp.Board.Nodes {
		if n.Type == "goal" {
			goalID = n.ID
		}
		if n.Type == "agent" && firstAgentID == "" {
			firstAgentID = n.ID
		}
	}
	if goalID == "" || firstAgentID == "" {
		t.Fatalf("expected goal and spawned agent pods")
	}
	if len(goalResp.Board.InboxItems) > 0 {
		firstInboxID = goalResp.Board.InboxItems[0].ID
	}

	// 4. Threaded non-mutating Q&A
	beforeNodeCount := len(goalResp.Board.Nodes)
	rrQ := doReq(h, http.MethodPost, "/api/workspaces/"+board.ID+"/orchestrator/messages", map[string]any{
		"text": "Summarize the current outputs and active pods?",
	})
	if rrQ.Code != http.StatusOK {
		t.Fatalf("inquiry failed: %d", rrQ.Code)
	}
	var qResp struct {
		Board domain.Board `json:"board"`
	}
	_ = json.Unmarshal(rrQ.Body.Bytes(), &qResp)
	if len(qResp.Board.Nodes) != beforeNodeCount {
		t.Fatalf("threaded inquiry mutated node count: %d -> %d", beforeNodeCount, len(qResp.Board.Nodes))
	}
	lastMsg := qResp.Board.ChatMessages[len(qResp.Board.ChatMessages)-1]
	if lastMsg.IntentTag != "Inquiry" || lastMsg.ParentMessageID == "" {
		t.Fatalf("expected threaded Inquiry message, got %+v", lastMsg)
	}

	// 5. Context-Aware Suggestions endpoint
	rrSug := doReq(h, http.MethodGet, "/api/workspaces/"+board.ID+"/suggestions", nil)
	if rrSug.Code != http.StatusOK {
		t.Fatalf("suggestions failed: %d", rrSug.Code)
	}
	var sug domain.SuggestionsResponse
	_ = json.Unmarshal(rrSug.Body.Bytes(), &sug)
	if len(sug.AgentSuggestions) == 0 || len(sug.ActionSuggestions) == 0 {
		t.Fatalf("expected non-empty agent & action suggestions, got %+v", sug)
	}

	// 6. Resolve open gate and pin decision to Shared Team Memory
	if firstInboxID != "" {
		rrGate := doReq(h, http.MethodPost, "/api/workspaces/"+board.ID+"/inbox/"+firstInboxID+"/resolve", map[string]any{
			"action": "answer", "resolution": "Use exponential backoff with jitter", "pin_to_memory": true,
		})
		if rrGate.Code != http.StatusOK {
			t.Fatalf("resolve inbox failed: %d", rrGate.Code)
		}
	}

	// 7. Disband single pod mid-flight
	rrDisband := doReq(h, http.MethodPost, "/api/workspaces/"+board.ID+"/tasks/"+firstAgentID+"/disband", nil)
	if rrDisband.Code != http.StatusOK {
		t.Fatalf("disband task failed: %d", rrDisband.Code)
	}

	// 8. Close & Archive goal -> Orchestrator frames cleared, Operator frame preserved
	rrClose := doReq(h, http.MethodPost, "/api/workspaces/"+board.ID+"/goals/"+goalID+"/close", nil)
	if rrClose.Code != http.StatusOK {
		t.Fatalf("close goal failed: %d", rrClose.Code)
	}
	var closeResp struct {
		Board    domain.Board        `json:"board"`
		Archived domain.ArchivedGoal `json:"archived"`
	}
	_ = json.Unmarshal(rrClose.Body.Bytes(), &closeResp)

	hasOpFrame := false
	for _, n := range closeResp.Board.Nodes {
		if n.ID == opFrameResp.Node.ID {
			hasOpFrame = true
		}
		if n.ID == goalID {
			t.Fatal("expected goal removed from canvas on close")
		}
	}
	if !hasOpFrame {
		t.Fatal("operator-created frame must be preserved when closing goal")
	}

	// 9. Reopen archived goal -> restores goal & Orchestrator frames
	rrReopen := doReq(h, http.MethodPost, "/api/workspaces/"+board.ID+"/archives/"+closeResp.Archived.ID+"/reopen", nil)
	if rrReopen.Code != http.StatusOK {
		t.Fatalf("reopen archive failed: %d", rrReopen.Code)
	}
	var reopenedBoard domain.Board
	_ = json.Unmarshal(rrReopen.Body.Bytes(), &reopenedBoard)
	foundGoal := false
	for _, n := range reopenedBoard.Nodes {
		if n.ID == goalID {
			foundGoal = true
		}
	}
	if !foundGoal {
		t.Fatal("expected reopened goal restored onto live canvas")
	}
}
