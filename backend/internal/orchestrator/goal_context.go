package orchestrator

import (
	"fmt"
	"strings"

	"github.com/ayyshim/teef/backend/internal/domain"
)

// goalByRef returns the goal with this id or short id, or nil. Used with the goal a
// message came from (its thread or filter): a message without one is never filed
// under whichever goal happens to be first on the board.
func goalByRef(goals []domain.CanvasNode, goalID string) *domain.CanvasNode {
	if strings.TrimSpace(goalID) == "" {
		return nil
	}
	for i := range goals {
		if goals[i].ID == goalID || (goals[i].ShortID != "" && strings.EqualFold(goals[i].ShortID, goalID)) {
			return &goals[i]
		}
	}
	return nil
}

// targetGoal picks the goal a close or disband acts on: a single @g: mention, else
// the goal the Operator is working in, else the only goal on the board. It returns
// nil when that is ambiguous, so the wrong goal is never closed or cancelled.
func targetGoal(board domain.Board, goals []domain.CanvasNode, ctx *domain.CanvasNode, text string) *domain.CanvasNode {
	var mentioned []EntityMention
	for _, m := range ExtractEntityMentions(text, board) {
		if m.Kind == "goal" {
			mentioned = append(mentioned, m)
		}
	}
	if len(mentioned) > 0 {
		// A named goal must not fall back to another one (e.g. an archived or mistyped id).
		if len(mentioned) == 1 && mentioned[0].Found {
			return goalByRef(goals, mentioned[0].NodeID)
		}
		return nil
	}
	if ctx != nil {
		return ctx
	}
	if len(goals) == 1 {
		return &goals[0]
	}
	return nil
}

// tagMessageWithGoal files an Operator message under the goal it acted on.
func tagMessageWithGoal(msg *domain.ChatMessage, g *domain.CanvasNode) {
	msg.Category = "goal"
	msg.GoalID = g.ID
	msg.GoalTitle = g.Title
}

// whichGoalMessage is the Orchestrator reply for a close/disband with no clear goal.
func whichGoalMessage(goals []domain.CanvasNode, verb string) domain.ChatMessage {
	return domain.ChatMessage{
		ID: uid("chat"), Sender: "orchestrator", Category: "workspace", IntentTag: "Control",
		Timestamp: "Just now", Text: whichGoalReply(goals, verb),
	}
}

// whichGoalReply asks the Operator to name the goal instead of guessing.
func whichGoalReply(goals []domain.CanvasNode, verb string) string {
	if len(goals) == 0 {
		return fmt.Sprintf("There is no goal on the board to %s.", verb)
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "I didn't %s anything because it isn't clear which goal you mean. Reply in that goal's thread or mention it:\n", verb)
	for _, g := range goals {
		ref := g.ID
		if g.ShortID != "" {
			ref = "@g:" + g.ShortID
		}
		fmt.Fprintf(&sb, "- %s %s (%s)\n", ref, g.Title, g.Status)
	}
	return strings.TrimSpace(sb.String())
}
