package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/protocol"
	"github.com/ayyshim/teef/backend/internal/scheduler"
	"github.com/ayyshim/teef/backend/internal/store"
	"github.com/ayyshim/teef/backend/internal/ws"
)

func TestPlanApprovalAndCloseReviewGatingEndToEnd(t *testing.T) {
	st, err := store.New(context.Background(), nil, true)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	hub := ws.NewHub()
	sched := scheduler.New(st, hub, true)
	srv := NewServer(Config{PublicURL: "http://localhost:8080", AuthRequired: false, SimMode: true}, st, hub, sched)
	h := srv.Handler()

	rrWS := doReq(h, http.MethodPost, "/api/workspaces", map[string]any{
		"name": "Gated Flow WS", "starterTeamId": "team-fullstack",
	})
	if rrWS.Code != http.StatusCreated {
		t.Fatalf("create ws: %d %s", rrWS.Code, rrWS.Body.String())
	}
	var wsBoard domain.Board
	_ = json.Unmarshal(rrWS.Body.Bytes(), &wsBoard)
	wsID := wsBoard.ID

	// 1. Orchestrator creates goal -> persisted in 'plan' state with tasks, owners, ETA, and 0 started pods.
	rrCreate := doReq(h, http.MethodPost, "/api/workspaces/"+wsID+"/orchestrator/messages", map[string]any{
		"text": "New goal: Build automated invoice exporter",
	})
	if rrCreate.Code != http.StatusOK {
		t.Fatalf("create goal plan: %d %s", rrCreate.Code, rrCreate.Body.String())
	}
	var createResp struct {
		Board domain.Board `json:"board"`
	}
	_ = json.Unmarshal(rrCreate.Body.Bytes(), &createResp)

	var goalNode *domain.CanvasNode
	for i := range createResp.Board.Nodes {
		n := createResp.Board.Nodes[i]
		if n.Type == "agent" {
			t.Fatalf("no pods may start before Operator approves plan, found pod %+v", n)
		}
		if n.Type == "goal" {
			cp := n
			goalNode = &cp
		}
	}
	if goalNode == nil {
		t.Fatalf("expected goal node in plan state")
	}
	if goalNode.Status != "plan" {
		t.Fatalf("expected goal.Status='plan', got %q", goalNode.Status)
	}
	if goalNode.Plan == nil || len(goalNode.Plan.Tasks) == 0 || goalNode.Plan.EstimatedSeconds <= 0 {
		t.Fatalf("expected persisted plan with tasks and ETA, got %+v", goalNode.Plan)
	}
	for _, pt := range goalNode.Plan.Tasks {
		if pt.Title == "" || pt.OwnerName == "" || pt.EstimatedSeconds <= 0 {
			t.Fatalf("planned task missing title/owner/ETA: %+v", pt)
		}
	}

	// 2. Rejecting with feedback keeps plan open without starting pods.
	rrReject := doReq(h, http.MethodPost, "/api/workspaces/"+wsID+"/goals/"+goalNode.ID+"/reject-plan", map[string]any{
		"note": "Make sure CSV escaping is tested",
	})
	if rrReject.Code != http.StatusOK {
		t.Fatalf("reject-plan failed: %d %s", rrReject.Code, rrReject.Body.String())
	}
	bAfterReject, _ := st.GetBoard(wsID)
	for _, n := range bAfterReject.Nodes {
		if n.Type == "agent" {
			t.Fatalf("reject-plan must not start pods")
		}
		if n.ID == goalNode.ID && (n.Status != "plan" || n.Plan.RejectionNote != "Make sure CSV escaping is tested") {
			t.Fatalf("expected rejection note recorded on plan, got %+v", n)
		}
	}

	// 3. Operator approves plan via endpoint -> pods materialize and start; second approve returns 409.
	rrApprove := doReq(h, http.MethodPost, "/api/workspaces/"+wsID+"/goals/"+goalNode.ID+"/approve-plan", nil)
	if rrApprove.Code != http.StatusOK {
		t.Fatalf("approve-plan failed: %d %s", rrApprove.Code, rrApprove.Body.String())
	}
	var approveResp struct {
		Board       domain.Board        `json:"board"`
		Goal        domain.CanvasNode   `json:"goal"`
		SpawnedPods []domain.CanvasNode `json:"spawnedPods"`
	}
	_ = json.Unmarshal(rrApprove.Body.Bytes(), &approveResp)
	if approveResp.Goal.Status != "orchestrating" || len(approveResp.SpawnedPods) == 0 {
		t.Fatalf("expected orchestrating goal with spawned pods, got status=%q spawned=%d", approveResp.Goal.Status, len(approveResp.SpawnedPods))
	}
	if rrDouble := doReq(h, http.MethodPost, "/api/workspaces/"+wsID+"/goals/"+goalNode.ID+"/approve-plan", nil); rrDouble.Code != http.StatusConflict {
		t.Fatalf("expected 409 on double approve-plan, got %d", rrDouble.Code)
	}

	// 4. Complete all spawned pods -> goal transitions to 'close_review' with 'What Was Done' summary doc.
	bRunning, _ := st.GetBoard(wsID)
	var podIDs []string
	for _, n := range bRunning.Nodes {
		if n.Type == "agent" {
			podIDs = append(podIDs, n.ID)
		}
	}
	for _, pid := range podIDs {
		donePayload, _ := json.Marshal(protocol.JobStatusPayload{
			ResultSummary: "Completed work for pod " + pid,
		})
		sched.HandleDeviceFrame("dev-1", protocol.DeviceFrame{
			Type: protocol.FrameJobCompleted, WorkspaceID: wsID, NodeID: pid, Payload: donePayload,
		})
	}

	bReview, _ := st.GetBoard(wsID)
	var reviewGoal *domain.CanvasNode
	for i := range bReview.Nodes {
		if bReview.Nodes[i].ID == goalNode.ID {
			cp := bReview.Nodes[i]
			reviewGoal = &cp
			break
		}
	}
	if reviewGoal == nil || reviewGoal.Status != "close_review" || reviewGoal.CloseReview == nil {
		t.Fatalf("expected goal in 'close_review' with CloseReview after all pods finish, got %+v", reviewGoal)
	}
	if reviewGoal.CloseReview.Status != "pending_approval" || !strings.Contains(reviewGoal.CloseReview.Summary, "# What Was Done:") {
		t.Fatalf("unexpected CloseReview doc: %+v", reviewGoal.CloseReview)
	}
	foundSummaryDoc := false
	for _, n := range bReview.Nodes {
		if n.ID == reviewGoal.CloseReview.SummaryDocID && n.Type == "diff" {
			foundSummaryDoc = true
		}
	}
	if !foundSummaryDoc {
		t.Fatalf("expected CloseReview summary doc node %q on canvas", reviewGoal.CloseReview.SummaryDocID)
	}

	// 5. Closing without approval is blocked with 409 Conflict; goal remains open.
	rrBlockedClose := doReq(h, http.MethodPost, "/api/workspaces/"+wsID+"/goals/"+goalNode.ID+"/close", nil)
	if rrBlockedClose.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict closing unapproved goal, got %d %s", rrBlockedClose.Code, rrBlockedClose.Body.String())
	}

	// 6. Requesting close changes keeps goal open with feedback.
	rrReqChanges := doReq(h, http.MethodPost, "/api/workspaces/"+wsID+"/goals/"+goalNode.ID+"/request-close-changes", map[string]any{
		"note": "Add benchmark numbers to summary",
	})
	if rrReqChanges.Code != http.StatusOK {
		t.Fatalf("request-close-changes failed: %d %s", rrReqChanges.Code, rrReqChanges.Body.String())
	}
	bAfterChanges, _ := st.GetBoard(wsID)
	for _, n := range bAfterChanges.Nodes {
		if n.ID == goalNode.ID && (n.Status != "orchestrating" || n.CloseReview.Status != "changes_requested") {
			t.Fatalf("expected changes_requested state, got status=%q review=%+v", n.Status, n.CloseReview)
		}
	}

	// 7. Approving close review closes & archives the goal with the summary doc preserved.
	rrApproveClose := doReq(h, http.MethodPost, "/api/workspaces/"+wsID+"/goals/"+goalNode.ID+"/approve-close", nil)
	if rrApproveClose.Code != http.StatusOK {
		t.Fatalf("approve-close failed: %d %s", rrApproveClose.Code, rrApproveClose.Body.String())
	}
	var closeResp struct {
		Board    domain.Board        `json:"board"`
		Archived domain.ArchivedGoal `json:"archived"`
	}
	_ = json.Unmarshal(rrApproveClose.Body.Bytes(), &closeResp)
	if !strings.Contains(closeResp.Archived.SummaryNote, "# What Was Done:") {
		t.Fatalf("expected archived goal SummaryNote to preserve What Was Done doc, got %q", closeResp.Archived.SummaryNote)
	}
	for _, n := range closeResp.Board.Nodes {
		if n.ID == goalNode.ID {
			t.Fatalf("expected goal removed from live canvas after approve-close")
		}
	}
}
