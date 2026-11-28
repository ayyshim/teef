package scheduler

import (
	"sort"
	"testing"

	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/ws"
)

// Dispatch prompt context must carry files linked to the pod or its parent goal,
// and nothing unlinked or belonging to another workspace.
func TestBuildDispatchPayloadAttachmentsScopedToGoalAndPod(t *testing.T) {
	st := newTestStore(t, domain.WorkspaceSnapshot{
		Boards: []domain.Board{{
			ID: "ws-a",
			Nodes: []domain.CanvasNode{
				{ID: "goal-1", Type: "goal", Title: "Checkout", SpawnedTaskIDs: []string{"pod-1"}},
				{ID: "goal-2", Type: "goal", Title: "Other"},
				{ID: "pod-1", Type: "agent", Title: "Build", Persona: "Ada"},
			},
			Edges: []domain.CanvasEdge{{ID: "e1", SourceID: "goal-1", TargetID: "pod-1", Kind: "dependency"}},
			Attachments: []domain.Attachment{
				{ID: "att-img", WorkspaceID: "ws-a", GoalID: "goal-1", FileName: "mock.png", MimeType: "image/png", StoragePath: "/x/mock.png"},
				{ID: "att-pdf", WorkspaceID: "ws-a", GoalID: "goal-1", FileName: "brief.pdf", MimeType: "application/pdf", ExtractedText: "brief text"},
				{ID: "att-mid", WorkspaceID: "ws-a", GoalID: "goal-1", PodID: "pod-1", FileName: "mid.txt"},
				{ID: "att-other-goal", WorkspaceID: "ws-a", GoalID: "goal-2", FileName: "nope.txt"},
				{ID: "att-unlinked", WorkspaceID: "ws-a", FileName: "loose.txt"},
				{ID: "att-foreign", WorkspaceID: "ws-b", GoalID: "goal-1", FileName: "leak.txt"},
			},
		}},
	})
	sc := New(st, ws.NewHub(), false)
	var pod domain.CanvasNode
	for _, n := range st.Snapshot().Boards[0].Nodes {
		if n.ID == "pod-1" {
			pod = n
		}
	}

	p := sc.buildDispatchPayload("ws-a", pod)
	var got []string
	for _, a := range p.Attachments {
		got = append(got, a.ID)
	}
	sort.Strings(got)
	want := []string{"att-img", "att-mid", "att-pdf"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("attachments = %v, want %v", got, want)
	}
	for _, a := range p.Attachments {
		if a.ID == "att-pdf" && a.ExtractedText != "brief text" {
			t.Fatalf("pdf extracted text missing: %+v", a)
		}
		if a.ID == "att-img" && a.FilePath != "/x/mock.png" {
			t.Fatalf("image file path missing: %+v", a)
		}
	}
}
