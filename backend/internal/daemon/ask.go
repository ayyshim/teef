package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/ayyshim/teef/backend/internal/mcpserve"
	"github.com/ayyshim/teef/backend/internal/protocol"
)

// AskServerName is the MCP server Claude Code pods use to reach the Operator; the tool shows
// up as mcp__teef__ask_operator.
const AskServerName = "teef"

const askInstructions = `Teef's channel to the Operator, the human who runs this team.
- Call ask_operator when a decision is theirs to make. It puts your question in their Inbox and waits for the answer, then your work continues with it.
- Pass options when the choice is between known alternatives. The Operator can still reply in their own words.
- If it times out, carry on with what you can do safely and say in your Summary what still waits on the Operator. Their answer reaches you later.`

var askToolDefs = []map[string]any{
	{"name": "ask_operator", "description": "Ask the Operator a question through their Inbox and wait for the answer. Use it for decisions that are theirs: unclear requirements or product trade-offs, conflicting instructions, another session working on the same files, irreversible or destructive actions, breaking changes.",
		"inputSchema": mcpserve.Schema(map[string]any{
			"question": mcpserve.StrProp("The question, phrased so it can be answered on its own"),
			"context":  mcpserve.StrProp("What you found and what each answer would mean, briefly"),
			"options": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "maxItems": 6,
				"description": "Short answers the Operator can pick from"},
		}, "question")},
}

// askTools serves ask_operator for the runner's jobs.
type askTools struct{ r *Runner }

func (a askTools) Instructions() string    { return askInstructions }
func (a askTools) Tools() []map[string]any { return askToolDefs }

func (a askTools) Call(ctx context.Context, b mcpserve.Binding, name string, raw json.RawMessage) map[string]any {
	if name != "ask_operator" {
		return mcpserve.TextResult("unknown tool: "+name, true)
	}
	var args struct {
		Question string   `json:"question"`
		Context  string   `json:"context"`
		Options  []string `json:"options"`
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &args); err != nil {
			return mcpserve.TextResult("invalid arguments: "+err.Error(), true)
		}
	}
	question := strings.TrimSpace(args.Question)
	if question == "" {
		return mcpserve.TextResult("question is required", true)
	}
	var options []string
	for _, o := range args.Options {
		if o = strings.TrimSpace(o); o != "" && len(options) < 6 {
			options = append(options, o)
		}
	}
	res, err := a.r.askOperator(ctx, b, question, strings.TrimSpace(args.Context), options)
	if err != nil {
		return mcpserve.TextResult("No answer yet ("+err.Error()+"). The question stays in the Operator's Inbox and their answer will reach you later; carry on with what you can do safely.", true)
	}
	return mcpserve.TextResult(answerText(res), false)
}

// askWaiter is a pending ask_operator call.
type askWaiter struct {
	jobID string
	ch    chan protocol.GateResolvedPayload
}

// askOperator opens an Inbox question for the job's pod and waits for the Operator's answer.
func (r *Runner) askOperator(ctx context.Context, b mcpserve.Binding, question, context string, options []string) (protocol.GateResolvedPayload, error) {
	gateID := "gate-" + uuid.NewString()[:8]
	w := askWaiter{jobID: b.JobID, ch: make(chan protocol.GateResolvedPayload, 1)}
	r.mu.Lock()
	r.askWaiters[gateID] = w
	agent := r.lastJobs[b.JobID].AgentName
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		delete(r.askWaiters, gateID)
		r.mu.Unlock()
	}()

	detail := question
	if context != "" {
		detail += "\n\n" + context
	}
	r.send(protocol.FrameGateRequested, b.JobID, b.WorkspaceID, b.NodeID, protocol.GateRequestedPayload{
		GateID: gateID, AgentName: agent, Kind: "question",
		Title: truncateText(question, 140), Detail: detail, Options: options,
	})
	r.emitLine(b.JobID, b.WorkspaceID, b.NodeID, "warn", "Asked the Operator: "+truncateText(question, 200))
	select {
	case res := <-w.ch:
		return res, nil
	case <-ctx.Done():
		return protocol.GateResolvedPayload{}, fmt.Errorf("stopped waiting: %v", ctx.Err())
	}
}

// answerText is what the agent reads back from an Operator decision.
func answerText(res protocol.GateResolvedPayload) string {
	reply := strings.TrimSpace(res.Resolution)
	var msg string
	switch {
	case res.Action == "deny" && reply != "":
		msg = "The Operator declined: " + reply
	case res.Action == "deny":
		msg = "The Operator declined. Do not go ahead with it; use your judgement for the rest and say what you assumed in your Summary."
	case reply != "":
		msg = "The Operator answered: " + reply
	default:
		msg = "The Operator approved. Go ahead."
	}
	if res.PinToMemory {
		msg += "\n(The decision is saved to Shared Team Memory.)"
	}
	return msg
}

// gateDirective is the follow-up a pod is resumed with when the Operator answers a question
// its run is no longer waiting on.
func gateDirective(res protocol.GateResolvedPayload) string {
	var b strings.Builder
	if q := strings.TrimSpace(res.Question); q != "" {
		fmt.Fprintf(&b, "You asked the Operator: %s\n\n", truncateText(q, 1500))
	}
	b.WriteString(answerText(res))
	b.WriteString("\n\nContinue your task with this answer.")
	return b.String()
}
