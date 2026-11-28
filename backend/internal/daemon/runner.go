package daemon

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/mcpserve"
	"github.com/ayyshim/teef/backend/internal/protocol"
	"github.com/google/uuid"
)

type activeJob struct {
	jobID       string
	workspaceID string
	nodeID      string
	adapter     CLIAdapter
	cmd         *exec.Cmd
	stdin       io.WriteCloser
	watcher     *DirWatcher
	cancel      context.CancelFunc
	done        chan struct{}
	gateWaitCh  chan protocol.GateResolvedPayload
	mu          sync.Mutex
	disbanded   bool
	steering    bool
}

type fileOwnerEntry struct {
	jobID string
	at    time.Time
}

// BrowserTools gives agent CLIs the managed browser (see browser.MCPServer).
type BrowserTools interface {
	// Attach returns the --mcp-config JSON for a job; a relaunched job keeps its session.
	Attach(jobID, workspaceID, nodeID string) (string, error)
	// Detach ends the job's access and closes its pod's browser.
	Detach(jobID string)
}

// podToolTimeout lets ask_operator and request_help wait for the Operator (Claude Code's
// MCP_TOOL_TIMEOUT, ms).
const podToolTimeout = "3600000"

type Runner struct {
	deviceID string
	sandbox  *Sandbox
	adapters []CLIAdapter
	emit     func(protocol.DeviceFrame)
	browser  BrowserTools
	ask      *mcpserve.Server // ask_operator for Claude Code jobs

	mu         sync.Mutex
	jobs       map[string]*activeJob                  // jobID -> activeJob
	starting   map[string]bool                        // jobIDs being launched, not yet in jobs
	lastJobs   map[string]protocol.DispatchJobPayload // jobID -> most recent payload (for resume/steer)
	sessions   map[string]string                      // jobID -> captured CLI session/conversation ID
	pinned     map[string]string                      // jobID -> system prompt of the session's first run
	seen       map[string]seenContext                 // jobID -> memory and attachments the session already has
	askWaiters map[string]askWaiter                   // gateID -> pending ask_operator call
	fileOwners map[string]fileOwnerEntry              // absPath -> most recent editing job
	diffDedup  map[string]string                      // absPath -> last emitted diff fingerprint
}

func NewRunner(deviceID string, sb *Sandbox, adapters []CLIAdapter, emit func(protocol.DeviceFrame)) *Runner {
	r := &Runner{
		deviceID:   deviceID,
		sandbox:    sb,
		adapters:   adapters,
		emit:       emit,
		jobs:       make(map[string]*activeJob),
		starting:   make(map[string]bool),
		lastJobs:   make(map[string]protocol.DispatchJobPayload),
		sessions:   make(map[string]string),
		pinned:     make(map[string]string),
		seen:       make(map[string]seenContext),
		fileOwners: make(map[string]fileOwnerEntry),
		diffDedup:  make(map[string]string),
		askWaiters: make(map[string]askWaiter),
	}
	r.ask = mcpserve.New(AskServerName, askTools{r})
	return r
}

// SetBrowserTools enables the managed browser for Claude Code jobs.
func (r *Runner) SetBrowserTools(b BrowserTools) { r.browser = b }

// attachTools gives a Claude Code pod its MCP tools: ask_operator always, and the browser when
// this device runs one. Other CLIs run without them.
func (r *Runner) attachTools(cmd *exec.Cmd, adapter CLIAdapter, job protocol.DispatchJobPayload) {
	if adapterBinaryName(adapter) != "claude" || job.NodeID == "" {
		return
	}
	var cfgs []string
	if cfg, err := r.ask.Attach(job.JobID, job.WorkspaceID, job.NodeID); err != nil {
		r.emitLine(job.JobID, job.WorkspaceID, job.NodeID, "warn", "ask_operator unavailable: "+err.Error())
	} else {
		cfgs = append(cfgs, cfg)
	}
	if r.browser != nil {
		if cfg, err := r.browser.Attach(job.JobID, job.WorkspaceID, job.NodeID); err != nil {
			r.emitLine(job.JobID, job.WorkspaceID, job.NodeID, "warn", "browser tools unavailable: "+err.Error())
		} else {
			cfgs = append(cfgs, cfg)
		}
	}
	if len(cfgs) == 0 {
		return
	}
	// --mcp-config takes several values, so it must stay last (the prompt goes in on stdin).
	cmd.Args = append(append(cmd.Args, "--mcp-config"), cfgs...)
	if cmd.Env == nil {
		cmd.Env = os.Environ()
	}
	cmd.Env = append(cmd.Env, "MCP_TOOL_TIMEOUT="+podToolTimeout)
}

func (r *Runner) detachTools(jobID string) {
	r.ask.Detach(jobID)
	if r.browser != nil {
		r.browser.Detach(jobID)
	}
}

func (r *Runner) send(frameType, jobID, wsID, nodeID string, payload any) {
	if r.emit == nil {
		return
	}
	f, err := protocol.NewDeviceFrame(frameType, r.deviceID, jobID, wsID, nodeID, payload)
	if err == nil {
		r.emit(f)
	}
}

func (r *Runner) emitLine(jobID, wsID, nodeID, kind, text string) {
	r.send(protocol.FrameTerminalLine, jobID, wsID, nodeID, protocol.TerminalLinePayload{
		Line: domain.TerminalLine{
			ID:   "tl-" + uuid.NewString()[:8],
			Time: time.Now().Format("15:04:05"),
			Kind: kind,
			Text: text,
		},
	})
}

func (r *Runner) claimFileOwner(workDir, rawPath, jobID string) {
	rawPath = strings.TrimSpace(rawPath)
	if rawPath == "" {
		return
	}
	abs := rawPath
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(workDir, abs)
	}
	abs = filepath.Clean(abs)
	r.mu.Lock()
	r.fileOwners[abs] = fileOwnerEntry{jobID: jobID, at: time.Now()}
	r.mu.Unlock()
}

func diffFingerprint(lines []domain.DiffLine) string {
	h := sha256.New()
	for _, l := range lines {
		_, _ = fmt.Fprintf(h, "%s:%d:%s\n", l.Type, l.LineNumber, l.Content)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (r *Runner) shouldEmitDiff(jobID, workDir string, diff protocol.DiffProducedPayload) bool {
	abs := filepath.Clean(filepath.Join(workDir, diff.FilePath))
	fp := diffFingerprint(diff.Lines)
	r.mu.Lock()
	defer r.mu.Unlock()
	// If another live job explicitly edited this exact file via a tool call recently, attribute it only to that job.
	if owner, ok := r.fileOwners[abs]; ok && owner.jobID != jobID && time.Since(owner.at) < 20*time.Second {
		if _, alive := r.jobs[owner.jobID]; alive {
			return false
		}
	}
	// Deduplicate identical diffs when multiple concurrent pods watch the same directory.
	if r.diffDedup[abs] == fp {
		return false
	}
	r.diffDedup[abs] = fp
	return true
}

func (r *Runner) StartJob(job protocol.DispatchJobPayload) error {
	// The hub re-dispatches paused pods when the tunnel reconnects, but their CLI kept running
	// here: report the live job instead of starting a second copy of it.
	r.mu.Lock()
	if r.jobs[job.JobID] != nil || r.starting[job.JobID] {
		r.mu.Unlock()
		r.send(protocol.FrameJobStarted, job.JobID, job.WorkspaceID, job.NodeID, protocol.JobStatusPayload{
			Message: "already running on this device; duplicate dispatch ignored",
		})
		return nil
	}
	r.starting[job.JobID] = true
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		delete(r.starting, job.JobID)
		r.mu.Unlock()
	}()

	workDir, err := r.sandbox.Validate(job.WorkingDir)
	if err != nil {
		msg := fmt.Sprintf("sandbox rejected directory: %v — run `teefd share %s` on this device to authorize access", err, job.WorkingDir)
		r.send(protocol.FrameJobFailed, job.JobID, job.WorkspaceID, job.NodeID, protocol.JobStatusPayload{
			Error: msg,
		})
		return err
	}

	adapter := FindAdapter(r.adapters, job.CliRuntime)
	if adapter == nil {
		err := fmt.Errorf("no installed CLI adapter for %q", job.CliRuntime)
		r.send(protocol.FrameJobFailed, job.JobID, job.WorkspaceID, job.NodeID, protocol.JobStatusPayload{Error: err.Error()})
		return err
	}

	job.BrowserTools = r.browser != nil && adapterBinaryName(adapter) == "claude" && job.NodeID != ""
	job.AskTool = adapterBinaryName(adapter) == "claude" && job.NodeID != ""
	r.mu.Lock()
	r.lastJobs[job.JobID] = job
	if job.SessionID != "" {
		r.sessions[job.JobID] = job.SessionID
	}
	r.pinContext(&job)
	r.mu.Unlock()

	ctx, cancel := context.WithCancel(context.Background())
	cmd, err := adapter.BuildCommand(ctx, workDir, job)
	if err != nil {
		cancel()
		r.send(protocol.FrameJobFailed, job.JobID, job.WorkspaceID, job.NodeID, protocol.JobStatusPayload{Error: err.Error()})
		return err
	}
	return r.launchCmd(ctx, cancel, cmd, adapter, workDir, job)
}

// seenContext is what a CLI session has already been given.
type seenContext struct {
	memory      map[string]bool // trimmed Shared Team Memory entries
	attachments map[string]bool // attachment IDs
}

// pinContext keeps a resumed session on the system prompt of its first run and drops the
// memory entries and attachments it already has, so a follow-up does not re-send them and
// the cached transcript stays reusable. A fresh session, or a resume this daemon has no
// record of (it restarted), starts a new record. Callers hold r.mu.
func (r *Runner) pinContext(job *protocol.DispatchJobPayload) {
	seen, known := r.seen[job.JobID]
	if job.SessionID != "" && known {
		job.PinnedSystemPrompt = r.pinned[job.JobID]
		var memory []string
		for _, m := range job.SharedMemory {
			if !seen.memory[strings.TrimSpace(m)] {
				memory = append(memory, m)
			}
		}
		job.SharedMemory = memory
		var atts []protocol.AttachmentContext
		for _, a := range job.Attachments {
			if !seen.attachments[a.ID] {
				atts = append(atts, a)
			}
		}
		job.Attachments = atts
	} else {
		seen = seenContext{memory: map[string]bool{}, attachments: map[string]bool{}}
		r.seen[job.JobID] = seen
		r.pinned[job.JobID] = AssembleSystemPrompt(*job)
		job.PinnedSystemPrompt = r.pinned[job.JobID]
	}
	for _, m := range job.SharedMemory {
		seen.memory[strings.TrimSpace(m)] = true
	}
	for _, a := range job.Attachments {
		seen.attachments[a.ID] = true
	}
}

func (r *Runner) launchCmd(ctx context.Context, cancel context.CancelFunc, cmd *exec.Cmd, adapter CLIAdapter, workDir string, job protocol.DispatchJobPayload) error {
	configureProcessGroup(cmd)
	var stdin io.WriteCloser
	var err error
	if !isNonInteractiveCLI(adapter) && cmd.Stdin == nil {
		stdin, err = cmd.StdinPipe()
		if err != nil {
			cancel()
			return err
		}
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		cancel()
		return err
	}

	dw, _ := StartDirWatcher(workDir, func(diff protocol.DiffProducedPayload) {
		if r.shouldEmitDiff(job.JobID, workDir, diff) {
			r.send(protocol.FrameDiffProduced, job.JobID, job.WorkspaceID, job.NodeID, diff)
		}
	})

	r.attachTools(cmd, adapter, job)
	if err := cmd.Start(); err != nil {
		if dw != nil {
			dw.Close()
		}
		r.detachTools(job.JobID)
		cancel()
		r.send(protocol.FrameJobFailed, job.JobID, job.WorkspaceID, job.NodeID, protocol.JobStatusPayload{Error: err.Error()})
		return err
	}

	aj := &activeJob{
		jobID:       job.JobID,
		workspaceID: job.WorkspaceID,
		nodeID:      job.NodeID,
		adapter:     adapter,
		cmd:         cmd,
		stdin:       stdin,
		watcher:     dw,
		cancel:      cancel,
		done:        make(chan struct{}),
		gateWaitCh:  make(chan protocol.GateResolvedPayload, 1),
	}

	r.mu.Lock()
	r.jobs[job.JobID] = aj
	r.mu.Unlock()

	startMsg := "started in " + workDir
	if job.SessionID != "" {
		startMsg = "resumed session " + shortID(job.SessionID) + " in " + workDir
	}
	r.send(protocol.FrameJobStarted, job.JobID, job.WorkspaceID, job.NodeID, protocol.JobStatusPayload{
		Message:   startMsg,
		SessionID: job.SessionID,
	})
	r.emitLine(job.JobID, job.WorkspaceID, job.NodeID, "cmd", fmt.Sprintf("$ %s (dir=%s)", filepath.Base(cmd.Path), workDir))

	binName := adapterBinaryName(adapter)

	go func() {
		defer close(aj.done)
		defer func() {
			if aj.watcher != nil {
				aj.watcher.Close()
			}
			r.mu.Lock()
			if r.jobs[job.JobID] == aj {
				delete(r.jobs, job.JobID)
			}
			r.mu.Unlock()
		}()

		var parseMu sync.Mutex
		parserState := &StreamParserState{SessionID: job.SessionID}
		lastHeartbeatSent := time.Now()
		lastLineEmitted := time.Now()
		lastHintEmitted := time.Time{}

		var wg sync.WaitGroup
		scanPipe := func(rdr io.Reader, defaultKind string) {
			defer wg.Done()
			sc := bufio.NewScanner(rdr)
			sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
			for sc.Scan() {
				line := sc.Text()
				parseMu.Lock()
				upd := ParseCLILine(binName, line, parserState, adapter.ParseStreamLine)
				var autoSteps []int
				if len(job.Steps) >= 2 && parserState.SawReadOrSearch && !parserState.EmittedAutoStep1 {
					parserState.EmittedAutoStep1 = true
					autoSteps = append(autoSteps, 0)
				}
				if len(job.Steps) >= 3 && parserState.SawWriteOrExec && !parserState.EmittedAutoStep2 {
					parserState.EmittedAutoStep2 = true
					autoSteps = append(autoSteps, 1)
				}
				now := time.Now()
				shouldHeartbeat := false
				hintToEmit := ""
				if upd.Activity && len(upd.Events) == 0 && now.Sub(lastHeartbeatSent) >= 10*time.Second {
					lastHeartbeatSent = now
					shouldHeartbeat = true
				}
				if upd.ActivityHint != "" && len(upd.Events) == 0 && now.Sub(lastLineEmitted) >= 20*time.Second && now.Sub(lastHintEmitted) >= 30*time.Second {
					lastLineEmitted = now
					lastHintEmitted = now
					hintToEmit = upd.ActivityHint
				}
				if len(upd.Events) > 0 {
					lastLineEmitted = now
					lastHeartbeatSent = now
				}
				parseMu.Unlock()

				if shouldHeartbeat {
					r.send(protocol.FrameJobStarted, job.JobID, job.WorkspaceID, job.NodeID, protocol.JobStatusPayload{})
				}
				if hintToEmit != "" {
					r.emitLine(job.JobID, job.WorkspaceID, job.NodeID, "info", hintToEmit)
				}

				if upd.SessionID != "" {
					r.mu.Lock()
					r.sessions[job.JobID] = upd.SessionID
					r.mu.Unlock()
					r.send(protocol.FrameJobStarted, job.JobID, job.WorkspaceID, job.NodeID, protocol.JobStatusPayload{
						SessionID: upd.SessionID,
					})
				}
				for _, p := range upd.TouchedPaths {
					r.claimFileOwner(workDir, p, job.JobID)
				}
				for _, idx := range append(upd.CompletedSteps, autoSteps...) {
					if idx >= 0 && idx < len(job.Steps) {
						r.send(protocol.FrameStepProgress, job.JobID, job.WorkspaceID, job.NodeID, protocol.StepProgressPayload{
							StepIndex: idx,
							Done:      true,
						})
					}
				}
				for _, ev := range upd.Events {
					if ev.Kind == "gate_permission" || ev.Kind == "gate_question" {
						gateID := "gate-" + uuid.NewString()[:8]
						kind := "permission"
						if ev.Kind == "gate_question" {
							kind = "question"
						}
						r.send(protocol.FrameGateRequested, job.JobID, job.WorkspaceID, job.NodeID, protocol.GateRequestedPayload{
							GateID:         gateID,
							AgentName:      job.AgentName,
							Kind:           kind,
							Title:          fmt.Sprintf("%s needs input", job.AgentName),
							Detail:         ev.Text,
							CommandPreview: ev.CommandPreview,
						})
						if aj.stdin == nil {
							// Nothing reads an answer mid-run; ResolveGate resumes the pod with it.
							continue
						}
						select {
						case res := <-aj.gateWaitCh:
							reply := "y\n"
							if res.Action == "deny" {
								reply = "n\n"
							} else if res.Action == "answer" && res.Resolution != "" {
								reply = res.Resolution + "\n"
							}
							if aj.stdin != nil {
								_, _ = io.WriteString(aj.stdin, reply)
							}
						case <-ctx.Done():
							return
						}
						continue
					}
					k := ev.Kind
					if k == "" {
						k = defaultKind
					}
					r.emitLine(job.JobID, job.WorkspaceID, job.NodeID, k, ev.Text)
				}
			}
		}

		wg.Add(2)
		go scanPipe(stdout, "info")
		go scanPipe(stderr, "warn")
		wg.Wait()

		waitErr := cmd.Wait()
		aj.mu.Lock()
		wasDisbanded := aj.disbanded
		wasSteering := aj.steering
		aj.mu.Unlock()

		if wasSteering {
			return
		}
		r.detachTools(job.JobID)
		if wasDisbanded {
			r.send(protocol.FrameJobDisbanded, job.JobID, job.WorkspaceID, job.NodeID, protocol.JobStatusPayload{Message: "process group terminated"})
			return
		}

		parseMu.Lock()
		finalSession := parserState.SessionID
		finalSummary := parserState.ResultSummary
		if finalSummary == "" {
			finalSummary = parserState.LastAssistantText
		}
		resIsErr := parserState.ResultIsError
		resErrText := parserState.ResultError
		denials := append([]string{}, parserState.PermissionDenials...)
		usage := parserState.Usage
		parseMu.Unlock()

		if waitErr != nil || resIsErr {
			errMsg := resErrText
			if errMsg == "" && waitErr != nil {
				errMsg = waitErr.Error()
			}
			r.send(protocol.FrameJobFailed, job.JobID, job.WorkspaceID, job.NodeID, protocol.JobStatusPayload{
				Error:     errMsg,
				SessionID: finalSession,
				Usage:     usage,
			})
			return
		}
		r.send(protocol.FrameJobCompleted, job.JobID, job.WorkspaceID, job.NodeID, protocol.JobStatusPayload{
			Message:           "completed",
			SessionID:         finalSession,
			ResultSummary:     finalSummary,
			PermissionDenials: denials,
			Usage:             usage,
		})
	}()

	return nil
}

// Steer delivers a mid-flight or post-completion directive via live stdin (interactive CLIs) or CLI session resume.
func (r *Runner) Steer(jobID string, payload protocol.SteerPodPayload) {
	directive := strings.TrimSpace(payload.Directive)
	if directive == "" {
		return
	}

	r.mu.Lock()
	aj := r.jobs[jobID]
	cachedJob, hasCached := r.lastJobs[jobID]
	cachedSess := r.sessions[jobID]
	r.mu.Unlock()

	// Interactive CLI with live stdin pipe
	if aj != nil && aj.stdin != nil {
		r.emitLine(aj.jobID, aj.workspaceID, aj.nodeID, "warn", "Mid-flight steer: "+directive)
		_, _ = io.WriteString(aj.stdin, directive+"\n")
		return
	}

	// Build resume job from payload (preferred) or cached job
	var resumeJob protocol.DispatchJobPayload
	switch {
	case payload.ResumeJob != nil:
		resumeJob = *payload.ResumeJob
	case hasCached:
		resumeJob = cachedJob
	default:
		if aj != nil {
			r.emitLine(aj.jobID, aj.workspaceID, aj.nodeID, "warn", "Mid-flight steer logged (no resume context): "+directive)
		}
		return
	}
	if resumeJob.JobID == "" {
		resumeJob.JobID = jobID
	}
	if len(payload.SharedMemory) > 0 {
		resumeJob.SharedMemory = payload.SharedMemory
	}

	// If currently running a non-interactive CLI turn, interrupt cleanly before resuming session
	if aj != nil {
		r.emitLine(aj.jobID, aj.workspaceID, aj.nodeID, "warn", "Mid-flight steer (re-engaging session): "+directive)
		aj.mu.Lock()
		aj.steering = true
		aj.mu.Unlock()
		aj.cancel()
		terminateProcessGroup(aj.cmd, aj.done)
		<-aj.done
		// Refresh captured session ID after process drains
		r.mu.Lock()
		if latest := r.sessions[jobID]; latest != "" {
			cachedSess = latest
		}
		r.mu.Unlock()
	} else {
		r.emitLine(resumeJob.JobID, resumeJob.WorkspaceID, resumeJob.NodeID, "warn", "Resuming pod with directive: "+directive)
	}

	sessionID := cachedSess
	if sessionID == "" {
		sessionID = strings.TrimSpace(resumeJob.SessionID)
	}

	adapter := FindAdapter(r.adapters, resumeJob.CliRuntime)
	canResume := sessionID != "" && adapter != nil && supportsSessionResume(adapterBinaryName(adapter))
	if canResume {
		resumeJob.SessionID = sessionID
		resumeJob.Prompt = directive
	} else {
		resumeJob.SessionID = ""
		// A fresh run needs the task itself: the last run's prompt, or the task the hub sent
		// (a pod that never started, or a daemon that restarted, has no cached run).
		base := strings.TrimSpace(resumeJob.Prompt)
		if hasCached && strings.TrimSpace(cachedJob.Prompt) != "" {
			base = strings.TrimSpace(cachedJob.Prompt)
		}
		if base != "" && !strings.Contains(base, directive) {
			resumeJob.Prompt = base + "\n\nOperator Steering / Revision Directive:\n" + directive
		} else {
			resumeJob.Prompt = directive
		}
	}

	_ = r.StartJob(resumeJob)
}

// ResolveGate delivers the Operator's decision to the ask_operator call or CLI prompt waiting
// for it. When nothing waits any more (the run ended on a question or an error, or the call
// timed out), it resumes the pod with the answer instead; a denial resumes nothing.
func (r *Runner) ResolveGate(jobID string, payload protocol.GateResolvedPayload) {
	r.mu.Lock()
	w, asking := r.askWaiters[payload.GateID]
	aj := r.jobs[jobID]
	r.mu.Unlock()
	if asking {
		select {
		case w.ch <- payload:
		default:
		}
		return
	}
	if aj != nil && aj.stdin != nil {
		select {
		case aj.gateWaitCh <- payload:
		default:
		}
		return
	}
	if payload.Action == "deny" {
		return
	}
	go r.Steer(jobID, protocol.SteerPodPayload{Directive: gateDirective(payload), ResumeJob: payload.ResumeJob})
}

// Cancel terminates the job's entire OS process group (SIGTERM -> 3s -> SIGKILL).
func (r *Runner) Cancel(jobID, reason string) bool {
	r.mu.Lock()
	aj := r.jobs[jobID]
	r.mu.Unlock()
	if aj == nil {
		return false
	}
	aj.mu.Lock()
	aj.disbanded = true
	aj.mu.Unlock()

	r.emitLine(aj.jobID, aj.workspaceID, aj.nodeID, "warn", "Disbanding pod: "+reason)
	aj.cancel()
	terminateProcessGroup(aj.cmd, aj.done)
	<-aj.done
	return true
}

func (r *Runner) CancelAll(reason string) {
	r.mu.Lock()
	ids := make([]string, 0, len(r.jobs))
	for id := range r.jobs {
		ids = append(ids, id)
	}
	r.mu.Unlock()
	for _, id := range ids {
		r.Cancel(id, reason)
	}
}

func shortID(id string) string {
	if len(id) <= 8 {
		return id
	}
	return id[:8]
}
