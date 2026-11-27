package daemon

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os/exec"
	"sync"
	"time"

	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/protocol"
	"github.com/google/uuid"
)

type activeJob struct {
	jobID       string
	workspaceID string
	nodeID      string
	cmd         *exec.Cmd
	stdin       io.WriteCloser
	watcher     *DirWatcher
	cancel      context.CancelFunc
	done        chan struct{}
	gateWaitCh  chan protocol.GateResolvedPayload
	mu          sync.Mutex
	disbanded   bool
}

type Runner struct {
	deviceID string
	sandbox  *Sandbox
	adapters []CLIAdapter
	emit     func(protocol.DeviceFrame)

	mu   sync.Mutex
	jobs map[string]*activeJob // jobID -> activeJob
}

func NewRunner(deviceID string, sb *Sandbox, adapters []CLIAdapter, emit func(protocol.DeviceFrame)) *Runner {
	return &Runner{
		deviceID: deviceID,
		sandbox:  sb,
		adapters: adapters,
		emit:     emit,
		jobs:     make(map[string]*activeJob),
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

func (r *Runner) StartJob(job protocol.DispatchJobPayload) error {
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

	ctx, cancel := context.WithCancel(context.Background())
	cmd, err := adapter.BuildCommand(ctx, workDir, job)
	if err != nil {
		cancel()
		r.send(protocol.FrameJobFailed, job.JobID, job.WorkspaceID, job.NodeID, protocol.JobStatusPayload{Error: err.Error()})
		return err
	}
	return r.launchCmd(ctx, cancel, cmd, adapter, workDir, job)
}

func (r *Runner) launchCmd(ctx context.Context, cancel context.CancelFunc, cmd *exec.Cmd, adapter CLIAdapter, workDir string, job protocol.DispatchJobPayload) error {
	configureProcessGroup(cmd)
	var stdin io.WriteCloser
	var err error
	if !isNonInteractiveCLI(adapter) {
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
		r.send(protocol.FrameDiffProduced, job.JobID, job.WorkspaceID, job.NodeID, diff)
	})

	if err := cmd.Start(); err != nil {
		if dw != nil {
			dw.Close()
		}
		cancel()
		r.send(protocol.FrameJobFailed, job.JobID, job.WorkspaceID, job.NodeID, protocol.JobStatusPayload{Error: err.Error()})
		return err
	}

	aj := &activeJob{
		jobID:       job.JobID,
		workspaceID: job.WorkspaceID,
		nodeID:      job.NodeID,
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

	r.send(protocol.FrameJobStarted, job.JobID, job.WorkspaceID, job.NodeID, protocol.JobStatusPayload{Message: "started in " + workDir})
	r.emitLine(job.JobID, job.WorkspaceID, job.NodeID, "cmd", fmt.Sprintf("$ %s (dir=%s)", cmd.Path, workDir))

	go func() {
		defer close(aj.done)
		defer func() {
			if aj.watcher != nil {
				aj.watcher.Close()
			}
			r.mu.Lock()
			delete(r.jobs, job.JobID)
			r.mu.Unlock()
		}()

		var wg sync.WaitGroup
		scanPipe := func(rdr io.Reader, defaultKind string) {
			defer wg.Done()
			sc := bufio.NewScanner(rdr)
			sc.Buffer(make([]byte, 0, 64*1024), 512*1024)
			for sc.Scan() {
				line := sc.Text()
				ev, ok := adapter.ParseStreamLine(line)
				if !ok {
					continue
				}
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
					// Pause waiting for Hub gate resolution or cancellation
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

		wg.Add(2)
		go scanPipe(stdout, "info")
		go scanPipe(stderr, "warn")
		wg.Wait()

		waitErr := cmd.Wait()
		aj.mu.Lock()
		wasDisbanded := aj.disbanded
		aj.mu.Unlock()

		if wasDisbanded {
			r.send(protocol.FrameJobDisbanded, job.JobID, job.WorkspaceID, job.NodeID, protocol.JobStatusPayload{Message: "process group terminated"})
			return
		}
		if waitErr != nil {
			r.send(protocol.FrameJobFailed, job.JobID, job.WorkspaceID, job.NodeID, protocol.JobStatusPayload{Error: waitErr.Error()})
			return
		}
		r.send(protocol.FrameJobCompleted, job.JobID, job.WorkspaceID, job.NodeID, protocol.JobStatusPayload{Message: "completed"})
	}()

	return nil
}

func (r *Runner) Steer(jobID, directive string) {
	r.mu.Lock()
	aj := r.jobs[jobID]
	r.mu.Unlock()
	if aj == nil {
		return
	}
	r.emitLine(aj.jobID, aj.workspaceID, aj.nodeID, "warn", "Mid-flight steer: "+directive)
	if aj.stdin != nil {
		_, _ = io.WriteString(aj.stdin, directive+"\n")
	}
}

func (r *Runner) ResolveGate(jobID string, payload protocol.GateResolvedPayload) {
	r.mu.Lock()
	aj := r.jobs[jobID]
	r.mu.Unlock()
	if aj == nil {
		return
	}
	select {
	case aj.gateWaitCh <- payload:
	default:
	}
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
