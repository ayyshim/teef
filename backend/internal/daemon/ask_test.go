package daemon

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ayyshim/teef/backend/internal/protocol"
)

type frameLog struct {
	mu     sync.Mutex
	frames []protocol.DeviceFrame
}

func (l *frameLog) add(f protocol.DeviceFrame) {
	l.mu.Lock()
	l.frames = append(l.frames, f)
	l.mu.Unlock()
}

// wait returns the first frame of the given type, failing after a few seconds.
func (l *frameLog) wait(t *testing.T, typ string) protocol.DeviceFrame {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		l.mu.Lock()
		for _, f := range l.frames {
			if f.Type == typ {
				l.mu.Unlock()
				return f
			}
		}
		l.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no %s frame", typ)
	return protocol.DeviceFrame{}
}

// askServer attaches a job to the runner's ask_operator server and returns its URL and token.
func askServer(t *testing.T, r *Runner, jobID string) (string, string) {
	t.Helper()
	raw, err := r.ask.Attach(jobID, "ws-1", "pod-1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.ask.Close)
	var cfg struct {
		MCPServers map[string]struct {
			URL     string            `json:"url"`
			Headers map[string]string `json:"headers"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatal(err)
	}
	srv := cfg.MCPServers[AskServerName]
	return srv.URL, strings.TrimPrefix(srv.Headers["Authorization"], "Bearer ")
}

func callAsk(t *testing.T, url, token, args string) map[string]any {
	t.Helper()
	body := `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"ask_operator","arguments":` + args + `}}`
	req, _ := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(resp.Body)
	var out struct {
		Result map[string]any `json:"result"`
	}
	if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
		t.Fatalf("bad response %s: %v", buf.String(), err)
	}
	return out.Result
}

func resultText(res map[string]any) string {
	content, _ := res["content"].([]any)
	if len(content) == 0 {
		return ""
	}
	block, _ := content[0].(map[string]any)
	s, _ := block["text"].(string)
	return s
}

// ask_operator opens an Inbox question with the options and returns the Operator's answer.
func TestAskOperatorWaitsForTheAnswer(t *testing.T) {
	var log frameLog
	r := NewRunner("dev-test", nil, nil, log.add)
	r.lastJobs["job-1"] = protocol.DispatchJobPayload{JobID: "job-1", AgentName: "Ada"}
	url, token := askServer(t, r, "job-1")

	done := make(chan map[string]any, 1)
	go func() {
		done <- callAsk(t, url, token, `{"question":"Another session edits frontend/. Stop or take over?","context":"It started 10 minutes ago.","options":["Stop"," Take over ",""]}`)
	}()
	f := log.wait(t, protocol.FrameGateRequested)
	var gate protocol.GateRequestedPayload
	_ = json.Unmarshal(f.Payload, &gate)
	if gate.Kind != "question" || gate.AgentName != "Ada" || f.NodeID != "pod-1" || f.JobID != "job-1" {
		t.Fatalf("gate frame = %+v %+v", f, gate)
	}
	if !strings.HasPrefix(gate.Detail, "Another session edits frontend/") || !strings.Contains(gate.Detail, "10 minutes ago") {
		t.Fatalf("gate detail = %q", gate.Detail)
	}
	if strings.Join(gate.Options, "|") != "Stop|Take over" {
		t.Fatalf("gate options = %q", gate.Options)
	}

	r.ResolveGate("job-1", protocol.GateResolvedPayload{GateID: gate.GateID, Action: "answer", Resolution: "Take over", PinToMemory: true})
	select {
	case res := <-done:
		if res["isError"] == true || !strings.Contains(resultText(res), "The Operator answered: Take over") || !strings.Contains(resultText(res), "Shared Team Memory") {
			t.Fatalf("tool result = %v", res)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("ask_operator never returned")
	}
	r.mu.Lock()
	left := len(r.askWaiters)
	r.mu.Unlock()
	if left != 0 {
		t.Fatalf("%d waiters left behind", left)
	}
}

func TestAskOperatorNeedsAQuestion(t *testing.T) {
	r := NewRunner("dev-test", nil, nil, func(protocol.DeviceFrame) {})
	url, token := askServer(t, r, "job-1")
	if res := callAsk(t, url, token, `{"question":"  "}`); res["isError"] != true {
		t.Fatalf("empty question accepted: %v", res)
	}
}

// An answer nothing waits for (the run ended on a question or error) resumes the pod with it;
// a denial resumes nothing.
func TestAnswerToFinishedRunResumesThePod(t *testing.T) {
	dir := t.TempDir()
	sb, err := NewSandbox([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	var log frameLog
	r := NewRunner("dev-test", sb, []CLIAdapter{&rawShellAdapter{}}, log.add)
	// A pod that never started: no session and no cached run, so the hub's task must be kept.
	job := protocol.DispatchJobPayload{JobID: "job-q", WorkspaceID: "ws-1", NodeID: "pod-q", CliRuntime: "raw-shell", WorkingDir: dir, Prompt: "echo original-task"}

	r.ResolveGate("job-q", protocol.GateResolvedPayload{GateID: "inbox-1", Action: "deny", Question: "Push?", ResumeJob: &job})
	time.Sleep(200 * time.Millisecond)
	log.mu.Lock()
	started := len(log.frames)
	log.mu.Unlock()
	if started != 0 {
		t.Fatalf("a denial resumed the pod: %d frames", started)
	}

	r.ResolveGate("job-q", protocol.GateResolvedPayload{GateID: "inbox-2", Action: "answer", Resolution: "Use port 8080", Question: "Which port?", ResumeJob: &job})
	f := log.wait(t, protocol.FrameJobStarted)
	if f.JobID != "job-q" {
		t.Fatalf("resumed the wrong job: %+v", f)
	}
	r.mu.Lock()
	prompt := r.lastJobs["job-q"].Prompt
	r.mu.Unlock()
	for _, want := range []string{"echo original-task", "You asked the Operator: Which port?", "The Operator answered: Use port 8080", "Continue your task"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("resume prompt missing %q:\n%s", want, prompt)
		}
	}
}

func TestSystemPromptOffersAskTool(t *testing.T) {
	with := AssembleSystemPrompt(protocol.DispatchJobPayload{AgentName: "Ada", AskTool: true})
	without := AssembleSystemPrompt(protocol.DispatchJobPayload{AgentName: "Ada"})
	if !strings.Contains(with, "ask_operator tool") || strings.Contains(without, "ask_operator") {
		t.Fatalf("ask tool rule: with=%v without=%v", strings.Contains(with, "ask_operator"), strings.Contains(without, "ask_operator"))
	}
	if !strings.Contains(without, "starting with `QUESTION: `") || !strings.Contains(with, "end your final message with a line starting `QUESTION: `") {
		t.Fatal("QUESTION: fallback missing")
	}
	if strings.Contains(with, "NEVER stop or ask") {
		t.Fatal("prompt still discourages asking")
	}
}
