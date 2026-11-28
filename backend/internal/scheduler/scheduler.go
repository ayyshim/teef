package scheduler

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/notify"
	"github.com/ayyshim/teef/backend/internal/orchestrator"
	"github.com/ayyshim/teef/backend/internal/protocol"
	"github.com/ayyshim/teef/backend/internal/store"
	"github.com/ayyshim/teef/backend/internal/ws"
	"github.com/google/uuid"
)

const (
	podStuckThreshold  = 300 * time.Second
	orphanCancelRetry  = 30 * time.Second
	orphanCancelMaxAge = 10 * time.Minute
)

type Scheduler struct {
	store   *store.Store
	hub     *ws.Hub
	simMode bool

	actMu           sync.Mutex
	podLastActivity map[string]time.Time

	browser browserRelay

	orphanMu      sync.Mutex
	orphanCancels map[string]time.Time // jobID -> last cancel sent
}

func New(st *store.Store, hub *ws.Hub, simMode bool) *Scheduler {
	sc := &Scheduler{
		store:           st,
		hub:             hub,
		simMode:         simMode,
		podLastActivity: make(map[string]time.Time),
		orphanCancels:   make(map[string]time.Time),
	}
	hub.SetDeviceHandlers(ws.DeviceHandlers{
		OnFrame:      sc.HandleDeviceFrame,
		OnDisconnect: sc.HandleDeviceDisconnect,
	})
	return sc
}

func (s *Scheduler) touchPod(nodeID string) {
	if nodeID == "" {
		return
	}
	s.actMu.Lock()
	s.podLastActivity[nodeID] = time.Now()
	s.actMu.Unlock()
}

func (s *Scheduler) clearPodActivity(nodeID string) {
	s.actMu.Lock()
	delete(s.podLastActivity, nodeID)
	s.actMu.Unlock()
}

func (s *Scheduler) lastPodActivity(nodeID string) (time.Time, bool) {
	s.actMu.Lock()
	ts, ok := s.podLastActivity[nodeID]
	s.actMu.Unlock()
	return ts, ok
}

func uid(prefix string) string {
	return prefix + "-" + uuid.NewString()[:8]
}

func (s *Scheduler) broadcastDeviceStatusScoped() {
	s.hub.BroadcastScoped(protocol.EventDeviceStatus, func(wsID string) (any, bool) {
		snap, err := s.store.SnapshotForWorkspace(wsID)
		if err != nil {
			return nil, false
		}
		return snap, true
	})
}

func hasPodOnBoard(b *domain.Board, nodeID string) bool {
	if nodeID == "" {
		return false
	}
	for _, n := range b.Nodes {
		if n.ID == nodeID && n.Type == "agent" {
			return true
		}
	}
	return false
}

// buildDispatchPayload assembles the full structured task brief (goal, guardrails, steps, siblings, handoffs, session).
func (s *Scheduler) buildDispatchPayload(workspaceID string, pod domain.CanvasNode) protocol.DispatchJobPayload {
	snap, err := s.store.SnapshotForWorkspace(workspaceID)
	if err != nil {
		return protocol.DispatchJobPayload{
			JobID:       "job-" + pod.ID,
			WorkspaceID: workspaceID,
			NodeID:      pod.ID,
		}
	}
	var board domain.Board
	for _, b := range snap.Boards {
		if b.ID == workspaceID {
			board = b
			break
		}
	}

	var personaInstr string
	for _, p := range snap.Personas {
		if p.ID == pod.PersonaID {
			personaInstr = p.Instructions
			break
		}
	}
	skillSet := make(map[string]bool)
	for _, id := range pod.EquippedSkillIDs {
		skillSet[id] = true
	}
	var checklists, allowedTools []string
	for _, sk := range snap.Skills {
		if skillSet[sk.ID] {
			checklists = append(checklists, sk.ChecklistSteps...)
			allowedTools = append(allowedTools, sk.AllowedTools...)
		}
	}
	var sharedMem []string
	for _, n := range board.Nodes {
		if n.Type == "memory" {
			for _, e := range n.Entries {
				sharedMem = append(sharedMem, fmt.Sprintf("[%s] %s", e.Category, e.Text))
			}
		}
	}

	autonomy := "ask_risky"
	var teamGuardrails []string
	for _, t := range snap.TeamsForWorkspace(workspaceID) {
		if t.ID == board.ActiveTeamID && len(teamGuardrails) == 0 {
			teamGuardrails = append(teamGuardrails, t.Guardrails...)
		}
		for _, m := range t.Members {
			if m.ID == pod.MemberID {
				if m.Autonomy != "" {
					autonomy = m.Autonomy
				}
				if m.CustomInstructions != "" {
					personaInstr = strings.TrimSpace(personaInstr + "\n" + m.CustomInstructions)
				}
				if len(t.Guardrails) > 0 {
					teamGuardrails = append([]string{}, t.Guardrails...)
				}
			}
		}
	}

	nodeMap := make(map[string]domain.CanvasNode, len(board.Nodes))
	for _, n := range board.Nodes {
		nodeMap[n.ID] = n
	}

	// Find parent Goal and sibling pods in the same goal
	var parentGoal *domain.CanvasNode
	for i := range board.Nodes {
		g := &board.Nodes[i]
		if g.Type != "goal" {
			continue
		}
		for _, tid := range g.SpawnedTaskIDs {
			if tid == pod.ID {
				parentGoal = g
				break
			}
		}
		if parentGoal != nil {
			break
		}
	}
	if parentGoal == nil {
		for _, e := range board.Edges {
			if e.TargetID == pod.ID {
				if src, ok := nodeMap[e.SourceID]; ok && src.Type == "goal" {
					g := src
					parentGoal = &g
					break
				}
			}
		}
	}

	var goalTitle, goalPrompt, targetBranch string
	var siblingTasks []string
	if parentGoal != nil {
		goalTitle = parentGoal.Title
		goalPrompt = parentGoal.Prompt
		targetBranch = parentGoal.TargetBranch
		for _, tid := range parentGoal.SpawnedTaskIDs {
			if tid == pod.ID {
				continue
			}
			if sib, ok := nodeMap[tid]; ok && sib.Type == "agent" {
				line := fmt.Sprintf("%s (%s): %s [status=%s]", sib.Persona, sib.RoleLabel, sib.Title, sib.Status)
				if len(sib.OwnedPaths) > 0 {
					line += fmt.Sprintf(" — owns: %s", strings.Join(sib.OwnedPaths, ", "))
				}
				siblingTasks = append(siblingTasks, line)
			}
		}
	}

	// Collect completed upstream dependency handoffs (summaries + touched diffs)
	var upstreamHandoffs []string
	seenUpstream := make(map[string]bool)
	for _, e := range board.Edges {
		if e.TargetID != pod.ID || e.Kind != "dependency" || seenUpstream[e.SourceID] {
			continue
		}
		src, ok := nodeMap[e.SourceID]
		if !ok || src.Type != "agent" || (src.Status != "done" && src.Status != "approved") {
			continue
		}
		seenUpstream[e.SourceID] = true
		seenFiles := make(map[string]bool)
		var diffPaths []string
		for _, f := range src.ModifiedFiles {
			if f != "" && !seenFiles[f] {
				seenFiles[f] = true
				diffPaths = append(diffPaths, f)
			}
		}
		for _, n := range board.Nodes {
			if n.Type == "diff" && n.SourceAgentID == src.ID && n.FilePath != "" && !seenFiles[n.FilePath] {
				seenFiles[n.FilePath] = true
				diffPaths = append(diffPaths, n.FilePath)
			}
		}
		summary := strings.TrimSpace(src.ResultSummary)
		if summary == "" && len(src.Logs) > 0 {
			summary = strings.Join(src.Logs, " | ")
		}
		if len(summary) > 1500 {
			summary = summary[:1500] + "…"
		}
		entry := fmt.Sprintf("%s (%s — %s)", src.Persona, src.RoleLabel, src.Title)
		if len(diffPaths) > 0 {
			entry += fmt.Sprintf(" [files: %s]", strings.Join(diffPaths, ", "))
		}
		if summary != "" {
			entry += ": " + summary
		}
		upstreamHandoffs = append(upstreamHandoffs, entry)
	}

	var stepLabels []string
	for _, st := range pod.Steps {
		if lbl := strings.TrimSpace(st.Label); lbl != "" {
			stepLabels = append(stepLabels, lbl)
		}
	}

	var attachments []protocol.AttachmentContext
	seenAtt := make(map[string]bool)
	for _, a := range board.Attachments {
		if a.WorkspaceID != "" && a.WorkspaceID != workspaceID {
			continue
		}
		if seenAtt[a.ID] {
			continue
		}
		linked := (a.PodID != "" && a.PodID == pod.ID) ||
			(parentGoal != nil && a.GoalID != "" && a.GoalID == parentGoal.ID)
		if !linked {
			continue
		}
		seenAtt[a.ID] = true
		attachments = append(attachments, protocol.AttachmentContext{
			ID:            a.ID,
			ShortID:       a.ShortID,
			FileName:      a.FileName,
			MimeType:      a.MimeType,
			SizeBytes:     a.SizeBytes,
			FilePath:      a.StoragePath,
			ExtractedText: a.ExtractedText,
		})
	}

	return protocol.DispatchJobPayload{
		JobID:               "job-" + pod.ID,
		WorkspaceID:         workspaceID,
		NodeID:              pod.ID,
		AgentName:           pod.Persona,
		Role:                pod.RoleLabel,
		CliRuntime:          pod.CliRuntime,
		Model:               pod.Model,
		EffortLevel:         pod.EffortLevel,
		Autonomy:            autonomy,
		WorkingDir:          pod.WorkingDir,
		Title:               pod.Title,
		Prompt:              pod.Summary,
		GoalTitle:           goalTitle,
		GoalPrompt:          goalPrompt,
		TargetBranch:        targetBranch,
		PersonaInstructions: personaInstr,
		TeamGuardrails:      teamGuardrails,
		SkillChecklists:     checklists,
		AllowedTools:        allowedTools,
		SharedMemory:        sharedMem,
		Steps:               stepLabels,
		OwnedPaths:          append([]string{}, pod.OwnedPaths...),
		SiblingTasks:        siblingTasks,
		UpstreamHandoffs:    upstreamHandoffs,
		Attachments:         attachments,
		SessionID:           pod.SessionID,
	}
}

// DispatchPod sends a real DISPATCH_JOB frame to the target connected teefd daemon if online.
func (s *Scheduler) DispatchPod(workspaceID string, pod domain.CanvasNode) bool {
	if pod.DeviceID == "" || !s.hub.IsDeviceConnected(pod.DeviceID) {
		return false
	}
	payload := s.buildDispatchPayload(workspaceID, pod)
	frame, err := protocol.NewDeviceFrame(protocol.FrameDispatchJob, pod.DeviceID, payload.JobID, workspaceID, pod.ID, payload)
	if err != nil {
		return false
	}
	if ok := s.hub.SendToDevice(pod.DeviceID, frame); ok {
		s.touchPod(pod.ID)
		return true
	}
	return false
}

func (s *Scheduler) SteerPod(workspaceID string, pod domain.CanvasNode, directive string) {
	if pod.DeviceID == "" || !s.hub.IsDeviceConnected(pod.DeviceID) {
		return
	}
	// The resume job keeps the pod's task: teefd sends only the directive into a resumed
	// session, but needs the task to start a pod again that has no session.
	resumeJob := s.buildDispatchPayload(workspaceID, pod)
	frame, err := protocol.NewDeviceFrame(
		protocol.FrameSteerPod, pod.DeviceID, "job-"+pod.ID, workspaceID, pod.ID,
		protocol.SteerPodPayload{
			Directive:    directive,
			SharedMemory: resumeJob.SharedMemory,
			ResumeJob:    &resumeJob,
		},
	)
	if err == nil {
		if s.hub.SendToDevice(pod.DeviceID, frame) {
			s.touchPod(pod.ID)
		}
	}
}

func (s *Scheduler) CancelPod(workspaceID string, pod domain.CanvasNode, reason string) {
	if pod.DeviceID == "" || !s.hub.IsDeviceConnected(pod.DeviceID) {
		return
	}
	frame, err := protocol.NewDeviceFrame(
		protocol.FrameCancelExecution, pod.DeviceID, "job-"+pod.ID, workspaceID, pod.ID,
		protocol.CancelExecutionPayload{Reason: reason},
	)
	if err == nil {
		s.hub.SendToDevice(pod.DeviceID, frame)
	}
}

// openGate puts a pod's question or permission request in the Inbox and marks the pod as
// waiting on the Operator. onPod, when set, updates the pod in the same board change.
func (s *Scheduler) openGate(workspaceID, nodeID string, p protocol.GateRequestedPayload, onPod func(*domain.CanvasNode)) {
	if p.GateID == "" {
		p.GateID = uid("inbox")
	}
	updated, err := s.store.MutateBoard(workspaceID, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
		if !hasPodOnBoard(b, nodeID) {
			return store.ErrNotFound
		}
		agentName := p.AgentName
		var targetPod *domain.CanvasNode
		for i := range b.Nodes {
			if b.Nodes[i].ID == nodeID && b.Nodes[i].Type == "agent" {
				if onPod != nil {
					onPod(&b.Nodes[i])
				}
				b.Nodes[i].Status = "needs_you"
				b.Nodes[i].PendingGateID = p.GateID
				b.Nodes[i].WaitingOn = "Waiting on Operator: " + p.Title
				if agentName == "" {
					agentName = b.Nodes[i].Persona
				}
				cp := b.Nodes[i]
				targetPod = &cp
			}
		}
		b.InboxItems = append([]domain.InboxItem{{
			ID: p.GateID, NodeID: nodeID, AgentName: agentName, Kind: p.Kind,
			Title: p.Title, Detail: p.Detail, CommandPreview: p.CommandPreview,
			Options: p.Options, Status: "open", CreatedAt: "Just now",
		}}, b.InboxItems...)
		syncWaitingReasons(b)
		emitPodGateNotice(b, targetPod, p.Title, p.Detail, p.CommandPreview)
		return nil
	})
	if err != nil {
		return
	}
	s.hub.Broadcast(workspaceID, protocol.EventGateOpened, updated)
	st := s.store.GetSettings()
	notify.PostDiscordAsync(st.Discord, notify.DiscordNotice{
		EventKind:     "gate",
		InstanceTitle: st.InstanceTitle,
		Workspace:     updated.Name,
		Actor:         p.AgentName,
		Title:         "Needs You: " + p.Title,
		Description:   p.Detail,
	})
}

// RelayGateResolution sends the Operator's decision to the pod's device, with the question
// and the pod's current context so teefd can resume the pod when its run no longer waits.
func (s *Scheduler) RelayGateResolution(workspaceID string, nodeID, gateID, action, resolution, question string, pinToMemory bool) {
	board, ok := s.store.GetBoard(workspaceID)
	if !ok {
		return
	}
	for _, n := range board.Nodes {
		if n.ID == nodeID && n.Type == "agent" && n.DeviceID != "" {
			resume := s.buildDispatchPayload(workspaceID, n)
			frame, err := protocol.NewDeviceFrame(
				protocol.FrameGateResolved, n.DeviceID, "job-"+n.ID, workspaceID, n.ID,
				protocol.GateResolvedPayload{
					GateID:      gateID,
					Action:      action,
					Resolution:  resolution,
					PinToMemory: pinToMemory,
					Question:    question,
					ResumeJob:   &resume,
				},
			)
			if err == nil {
				s.hub.SendToDevice(n.DeviceID, frame)
			}
			return
		}
	}
}

// HandleDeviceFrame handles inbound frames from real connected teefd daemons.
// cancelIfOrphaned stops a device job whose pod is no longer on its board (goal
// closed, disbanded or cleared). Its frames would otherwise be dropped while the CLI
// session keeps editing the shared worktree unseen. Cancels are sent at most once
// per orphanCancelRetry, because teefd echoes each cancel back as a terminal line.
func (s *Scheduler) cancelIfOrphaned(deviceID string, frame protocol.DeviceFrame) bool {
	switch frame.Type {
	case protocol.FrameJobStarted, protocol.FrameTerminalLine, protocol.FrameStepProgress,
		protocol.FrameGateRequested, protocol.FrameDiffProduced:
	default:
		return false
	}
	if frame.WorkspaceID == "" || frame.NodeID == "" || frame.JobID == "" {
		return false
	}
	if s.store.HasPod(frame.WorkspaceID, frame.NodeID) {
		return false
	}
	now := time.Now()
	s.orphanMu.Lock()
	if last, ok := s.orphanCancels[frame.JobID]; ok && now.Sub(last) < orphanCancelRetry {
		s.orphanMu.Unlock()
		return true
	}
	for id, ts := range s.orphanCancels {
		if now.Sub(ts) > orphanCancelMaxAge {
			delete(s.orphanCancels, id)
		}
	}
	s.orphanCancels[frame.JobID] = now
	s.orphanMu.Unlock()

	log.Printf("[scheduler] cancelling orphaned job %s: pod %s is no longer on workspace %s", frame.JobID, frame.NodeID, frame.WorkspaceID)
	cancel, err := protocol.NewDeviceFrame(
		protocol.FrameCancelExecution, deviceID, frame.JobID, frame.WorkspaceID, frame.NodeID,
		protocol.CancelExecutionPayload{Reason: "Pod is no longer on the board"},
	)
	if err == nil {
		s.hub.SendToDevice(deviceID, cancel)
	}
	return true
}

func (s *Scheduler) HandleDeviceFrame(deviceID string, frame protocol.DeviceFrame) {
	if s.cancelIfOrphaned(deviceID, frame) {
		return
	}
	switch frame.Type {
	case protocol.FrameBrowserState:
		var st protocol.BrowserStatus
		if json.Unmarshal(frame.Payload, &st) == nil {
			s.onBrowserState(deviceID, frame.WorkspaceID, frame.NodeID, st)
		}
	case protocol.FrameBrowserFrame:
		var f protocol.BrowserFramePayload
		if json.Unmarshal(frame.Payload, &f) == nil {
			s.onBrowserFrame(frame.WorkspaceID, frame.NodeID, f)
		}
	case protocol.FrameDeviceHello, protocol.FrameDeviceHeartbeat:
		var hello protocol.DeviceHelloPayload
		if err := json.Unmarshal(frame.Payload, &hello); err != nil {
			return
		}
		var resumedPods []struct {
			wsID string
			pod  domain.CanvasNode
		}
		_ = s.store.Mutate(func(snap *domain.WorkspaceSnapshot) error {
			for i := range snap.Devices {
				if snap.Devices[i].ID == deviceID {
					if hello.Name != "" {
						snap.Devices[i].Name = hello.Name
					}
					if hello.Hostname != "" {
						snap.Devices[i].Hostname = hello.Hostname
					}
					if hello.OS != "" {
						snap.Devices[i].OS = hello.OS
					}
					if hello.Location != "" {
						snap.Devices[i].Location = hello.Location
					}
					if len(hello.InstalledClis) > 0 {
						snap.Devices[i].InstalledClis = hello.InstalledClis
					}
					if len(hello.InstalledModels) > 0 {
						snap.Devices[i].InstalledModels = hello.InstalledModels
					}
					if hello.Directories != nil {
						snap.Devices[i].Directories = hello.Directories
					}
					snap.Devices[i].Status = "online"
					snap.Devices[i].LastSeen = "Connected now"
				}
			}
			// Auto-resume pods paused due to offline device disconnect
			if frame.Type == protocol.FrameDeviceHello {
				devName := hello.Name
				if devName == "" {
					devName = deviceID
				}
				for bi := range snap.Boards {
					b := &snap.Boards[bi]
					var boardResumed []domain.CanvasNode
					for ni := range b.Nodes {
						if b.Nodes[ni].Type == "agent" && b.Nodes[ni].DeviceID == deviceID && b.Nodes[ni].Status == "paused" {
							b.Nodes[ni].Status = "running"
							b.Nodes[ni].WaitingOn = ""
							b.Nodes[ni].Logs = append(b.Nodes[ni].Logs, "Device reconnected — resuming execution")
							resumedPods = append(resumedPods, struct {
								wsID string
								pod  domain.CanvasNode
							}{b.ID, b.Nodes[ni]})
							boardResumed = append(boardResumed, b.Nodes[ni])
						}
					}
					if len(boardResumed) > 0 {
						emitDeviceStateNotice(b, devName, true, boardResumed)
					}
					for ii := range b.InboxItems {
						if b.InboxItems[ii].Status == "open" && strings.HasPrefix(b.InboxItems[ii].Title, "Device offline:") {
							b.InboxItems[ii].Status = "resolved"
							b.InboxItems[ii].Resolution = "Device reconnected"
						}
					}
				}
			}
			return nil
		})
		s.broadcastDeviceStatusScoped()
		for _, r := range resumedPods {
			s.DispatchPod(r.wsID, r.pod)
		}

	case protocol.FrameJobStarted:
		if frame.WorkspaceID == "" || frame.NodeID == "" {
			return
		}
		var p protocol.JobStatusPayload
		_ = json.Unmarshal(frame.Payload, &p)
		s.touchPod(frame.NodeID)
		updated, err := s.store.MutateBoard(frame.WorkspaceID, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
			if !hasPodOnBoard(b, frame.NodeID) {
				return store.ErrNotFound
			}
			for i := range b.Nodes {
				if b.Nodes[i].ID == frame.NodeID && b.Nodes[i].Type == "agent" {
					if b.Nodes[i].Status != "revising" {
						b.Nodes[i].Status = "running"
					}
					b.Nodes[i].ErrorMessage = ""
					b.Nodes[i].WaitingOn = ""
					b.Nodes[i].LastActivityAt = time.Now().Format("15:04:05")
					if p.SessionID != "" {
						b.Nodes[i].SessionID = p.SessionID
					}
					if len(b.Nodes[i].Steps) > 0 && !b.Nodes[i].Steps[0].Done && p.Message != "" {
						b.Nodes[i].Steps[0].Done = true
					}
					if p.Message != "" {
						b.Nodes[i].Logs = append(b.Nodes[i].Logs, p.Message)
						if strings.HasPrefix(p.Message, "resumed session") {
							emitPodResumedNotice(b, b.Nodes[i], p.Message)
						}
					}
				}
			}
			syncWaitingReasons(b)
			return nil
		})
		if err == nil {
			s.hub.Broadcast(frame.WorkspaceID, protocol.EventNodeUpsert, updated)
		}

	case protocol.FrameTerminalLine:
		if frame.WorkspaceID == "" || frame.NodeID == "" {
			return
		}
		var p protocol.TerminalLinePayload
		if err := json.Unmarshal(frame.Payload, &p); err != nil {
			return
		}
		s.touchPod(frame.NodeID)
		updated, err := s.store.MutateBoard(frame.WorkspaceID, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
			if !hasPodOnBoard(b, frame.NodeID) {
				return store.ErrNotFound
			}
			for i := range b.Nodes {
				if b.Nodes[i].ID == frame.NodeID && b.Nodes[i].Type == "agent" {
					if b.Nodes[i].Status == "stuck" {
						b.Nodes[i].Status = "running"
						b.Nodes[i].WaitingOn = ""
					}
					b.Nodes[i].LastActivityAt = time.Now().Format("15:04:05")
					b.Nodes[i].TerminalLines = append(b.Nodes[i].TerminalLines, p.Line)
					if len(b.Nodes[i].TerminalLines) > 80 {
						b.Nodes[i].TerminalLines = b.Nodes[i].TerminalLines[len(b.Nodes[i].TerminalLines)-80:]
					}
					b.Nodes[i].Logs = append(b.Nodes[i].Logs, p.Line.Text)
					if len(b.Nodes[i].Logs) > 8 {
						b.Nodes[i].Logs = b.Nodes[i].Logs[len(b.Nodes[i].Logs)-8:]
					}
				}
			}
			return nil
		})
		if err == nil {
			s.hub.Broadcast(frame.WorkspaceID, protocol.EventTerminalLine, map[string]any{
				"nodeId": frame.NodeID, "line": p.Line, "board": updated,
			})
		}

	case protocol.FrameStepProgress:
		if frame.WorkspaceID == "" || frame.NodeID == "" {
			return
		}
		var p protocol.StepProgressPayload
		if err := json.Unmarshal(frame.Payload, &p); err != nil {
			return
		}
		s.touchPod(frame.NodeID)
		updated, err := s.store.MutateBoard(frame.WorkspaceID, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
			if !hasPodOnBoard(b, frame.NodeID) {
				return store.ErrNotFound
			}
			for i := range b.Nodes {
				if b.Nodes[i].ID == frame.NodeID && b.Nodes[i].Type == "agent" {
					if b.Nodes[i].Status == "stuck" {
						b.Nodes[i].Status = "running"
						b.Nodes[i].WaitingOn = ""
					}
					b.Nodes[i].LastActivityAt = time.Now().Format("15:04:05")
					if p.StepIndex >= 0 && p.StepIndex < len(b.Nodes[i].Steps) {
						b.Nodes[i].Steps[p.StepIndex].Done = p.Done
					} else if p.Label != "" {
						b.Nodes[i].Steps = append(b.Nodes[i].Steps, domain.AgentStep{ID: uid("st"), Label: p.Label, Done: p.Done})
					}
				}
			}
			return nil
		})
		if err == nil {
			s.hub.Broadcast(frame.WorkspaceID, protocol.EventNodeUpsert, updated)
		}

	case protocol.FrameGateRequested:
		if frame.WorkspaceID == "" || frame.NodeID == "" {
			return
		}
		var p protocol.GateRequestedPayload
		if err := json.Unmarshal(frame.Payload, &p); err != nil {
			return
		}
		s.touchPod(frame.NodeID)
		s.openGate(frame.WorkspaceID, frame.NodeID, p, nil)

	case protocol.FrameDiffProduced:
		if frame.WorkspaceID == "" || frame.NodeID == "" {
			return
		}
		var p protocol.DiffProducedPayload
		if err := json.Unmarshal(frame.Payload, &p); err != nil {
			return
		}
		updated, err := s.store.MutateBoard(frame.WorkspaceID, func(b *domain.Board, snap *domain.WorkspaceSnapshot) error {
			if !hasPodOnBoard(b, frame.NodeID) {
				return store.ErrNotFound
			}
			var srcAgent *domain.CanvasNode
			for i := range b.Nodes {
				if b.Nodes[i].ID == frame.NodeID && b.Nodes[i].Type == "agent" {
					srcAgent = &b.Nodes[i]
					alreadyTracked := false
					for _, mf := range b.Nodes[i].ModifiedFiles {
						if mf == p.FilePath {
							alreadyTracked = true
							break
						}
					}
					if !alreadyTracked && p.FilePath != "" {
						b.Nodes[i].ModifiedFiles = append(b.Nodes[i].ModifiedFiles, p.FilePath)
					}
					b.Nodes[i].FilesTouched = len(b.Nodes[i].ModifiedFiles)
					if b.Nodes[i].FilesTouched == 0 {
						b.Nodes[i].FilesTouched = 1
					}
					break
				}
			}

			// Keep canvas clean: only show artifacts, documentation, plans, specs, or reviews as canvas cards.
			// Regular code edits stay tracked cleanly on the pod's ModifiedFiles without requiring per-file approval.
			artifactKind, showOnCanvas := classifyCanvasArtifact(p.FilePath)
			if !showOnCanvas {
				return nil
			}

			devName := ""
			for _, d := range snap.Devices {
				if d.ID == deviceID {
					devName = d.Name
					break
				}
			}
			summary := fmt.Sprintf("%s · %s", artifactKind, p.FilePath)
			// Update existing artifact card for same source+filePath or create a new one (ready immediately, no approval gate)
			for i := range b.Nodes {
				if b.Nodes[i].Type == "diff" && b.Nodes[i].SourceAgentID == frame.NodeID && b.Nodes[i].FilePath == p.FilePath {
					b.Nodes[i].Lines = p.Lines
					b.Nodes[i].Summary = summary
					if b.Nodes[i].ReviewStatus != "changes_requested" {
						b.Nodes[i].ReviewStatus = "approved"
					}
					return nil
				}
			}
			diffID := uid("diff")
			x, y := 1054.0, 132.0
			author := "Agent"
			if srcAgent != nil {
				x = srcAgent.X + srcAgent.Width + 60
				y = srcAgent.Y
				author = srcAgent.Persona
			}
			b.Nodes = append(b.Nodes, domain.CanvasNode{
				ID: diffID, Type: "diff", FilePath: p.FilePath, Language: p.Language, Summary: summary,
				AuthorAgent: author, DeviceName: devName, WorkingDir: p.WorkingDir, SourceAgentID: frame.NodeID,
				ReviewStatus: "approved", X: x, Y: y, Width: 392, Height: 320, ZIndex: 12,
				Lines: p.Lines, Comments: []domain.DiffComment{},
			})
			b.Edges = append(b.Edges, domain.CanvasEdge{
				ID: uid("edge"), SourceID: frame.NodeID, TargetID: diffID, Kind: "produces", Label: artifactKind,
			})
			b.Activities = append([]domain.ActivityItem{{
				ID: uid("act"), Actor: author, Action: fmt.Sprintf("produced %s %s", strings.ToLower(artifactKind), p.FilePath),
				Detail: summary, NodeID: diffID, Timestamp: "Just now", Kind: "diff",
			}}, b.Activities...)
			emitPodArtifactCreatedNotice(b, srcAgent, diffID, artifactKind, p.FilePath, p.Lines)
			return nil
		})
		if err == nil {
			s.hub.Broadcast(frame.WorkspaceID, protocol.EventNodeUpsert, updated)
		}

	case protocol.FrameJobCompleted:
		if frame.WorkspaceID == "" || frame.NodeID == "" {
			return
		}
		s.clearPodActivity(frame.NodeID)
		var p protocol.JobStatusPayload
		_ = json.Unmarshal(frame.Payload, &p)
		// A run that ends on a question waits for the Operator instead of completing: its
		// dependents stay queued, and the answer resumes the session.
		if q := pendingQuestion(p.ResultSummary); q != "" {
			s.openGate(frame.WorkspaceID, frame.NodeID, protocol.GateRequestedPayload{
				Kind: "question", Title: questionTitle(q), Detail: q,
			}, func(n *domain.CanvasNode) {
				if p.SessionID != "" {
					n.SessionID = p.SessionID
				}
				n.ResultSummary = capSummary(p.ResultSummary)
				n.LastActivityAt = time.Now().Format("15:04:05")
				n.Logs = append(n.Logs, "Run ended on a question for the Operator")
				addPodUsage(n, p.Usage)
			})
			return
		}
		var spawned []domain.CanvasNode
		updated, err := s.store.MutateBoard(frame.WorkspaceID, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
			if !hasPodOnBoard(b, frame.NodeID) {
				return store.ErrNotFound
			}
			wasOrchestrating := make(map[string]bool)
			for _, n := range b.Nodes {
				if n.Type == "goal" && n.Status == "orchestrating" {
					wasOrchestrating[n.ID] = true
				}
			}
			var completedPod *domain.CanvasNode
			for i := range b.Nodes {
				if b.Nodes[i].ID == frame.NodeID && b.Nodes[i].Type == "agent" {
					b.Nodes[i].Status = "done"
					b.Nodes[i].WaitingOn = ""
					b.Nodes[i].ErrorMessage = ""
					b.Nodes[i].LastActivityAt = time.Now().Format("15:04:05")
					if p.SessionID != "" {
						b.Nodes[i].SessionID = p.SessionID
					}
					addPodUsage(&b.Nodes[i], p.Usage)
					if summary := strings.TrimSpace(p.ResultSummary); summary != "" {
						if len(summary) > 4000 {
							summary = summary[:4000] + "…"
						}
						b.Nodes[i].ResultSummary = summary
					}
					for si := range b.Nodes[i].Steps {
						b.Nodes[i].Steps[si].Done = true
					}
					if len(p.PermissionDenials) > 0 {
						warnTxt := "Permission denials reported: " + strings.Join(p.PermissionDenials, "; ")
						b.Nodes[i].Logs = append(b.Nodes[i].Logs, warnTxt)
						b.Nodes[i].TerminalLines = append(b.Nodes[i].TerminalLines, domain.TerminalLine{
							ID: uid("tl"), Time: time.Now().Format("15:04:05"), Kind: "warn", Text: warnTxt,
						})
					}
					if b.Nodes[i].ResultSummary != "" {
						firstLine := strings.Split(b.Nodes[i].ResultSummary, "\n")[0]
						if len(firstLine) > 140 {
							firstLine = firstLine[:140] + "…"
						}
						b.Nodes[i].Logs = append(b.Nodes[i].Logs, "Completed: "+firstLine)
					} else {
						b.Nodes[i].Logs = append(b.Nodes[i].Logs, "Job completed on client device")
					}
					cp := b.Nodes[i]
					completedPod = &cp
				}
			}
			spawned = unblockReadyPods(b)
			syncWaitingReasons(b)
			var newlyCompletedGoals []domain.CanvasNode
			for _, n := range b.Nodes {
				if n.Type == "goal" && (n.Status == "close_review" || n.Status == "complete") && wasOrchestrating[n.ID] {
					newlyCompletedGoals = append(newlyCompletedGoals, n)
				}
			}
			if completedPod != nil {
				emitPodCompletedNotices(b, *completedPod, spawned, newlyCompletedGoals)
			}
			return nil
		})
		if err == nil {
			s.hub.Broadcast(frame.WorkspaceID, protocol.EventNodeUpsert, updated)
			for _, pod := range spawned {
				s.DispatchPod(frame.WorkspaceID, pod)
			}
		}

	case protocol.FrameJobFailed:
		if frame.WorkspaceID == "" || frame.NodeID == "" {
			return
		}
		s.clearPodActivity(frame.NodeID)
		var p protocol.JobStatusPayload
		_ = json.Unmarshal(frame.Payload, &p)
		errText := strings.TrimSpace(p.Error)
		if errText == "" {
			errText = "Agent CLI exited with an error"
		}
		updated, err := s.store.MutateBoard(frame.WorkspaceID, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
			if !hasPodOnBoard(b, frame.NodeID) {
				return store.ErrNotFound
			}
			for i := range b.Nodes {
				if b.Nodes[i].ID == frame.NodeID && b.Nodes[i].Type == "agent" {
					gateID := uid("inbox")
					b.Nodes[i].Status = "error"
					b.Nodes[i].PendingGateID = gateID
					b.Nodes[i].ErrorMessage = errText
					b.Nodes[i].WaitingOn = "Error encountered — inspect session or resolve in Inbox"
					if p.SessionID != "" {
						b.Nodes[i].SessionID = p.SessionID
					}
					addPodUsage(&b.Nodes[i], p.Usage)
					b.Nodes[i].Logs = append(b.Nodes[i].Logs, "Execution error: "+errText)
					b.Nodes[i].TerminalLines = append(b.Nodes[i].TerminalLines, domain.TerminalLine{
						ID: uid("tl"), Time: time.Now().Format("15:04:05"), Kind: "warn",
						Text: "ERROR: " + errText,
					})
					b.InboxItems = append([]domain.InboxItem{{
						ID: gateID, NodeID: b.Nodes[i].ID, AgentName: b.Nodes[i].Persona,
						Kind: "question", Title: "Execution error on " + b.Nodes[i].DeviceName,
						Detail: errText, Status: "open", CreatedAt: "Just now",
					}}, b.InboxItems...)
					emitPodFailedNotice(b, b.Nodes[i], errText)
				}
			}
			syncWaitingReasons(b)
			return nil
		})
		if err == nil {
			s.hub.Broadcast(frame.WorkspaceID, protocol.EventGateOpened, updated)
			st := s.store.GetSettings()
			notify.PostDiscordAsync(st.Discord, notify.DiscordNotice{
				EventKind:     "gate",
				InstanceTitle: st.InstanceTitle,
				Workspace:     updated.Name,
				Actor:         deviceID,
				Title:         "Pod execution failed",
				Description:   p.Error,
			})
		}

	case protocol.FrameJobDisbanded:
		log.Printf("[scheduler] daemon %s confirmed disband of %s", deviceID, frame.NodeID)
	}
}

// HandleDeviceDisconnect pauses active pods for the disconnected device and creates an offline gate.
func (s *Scheduler) HandleDeviceDisconnect(deviceID string) {
	s.browserDeviceGone(deviceID)
	_ = s.store.Mutate(func(snap *domain.WorkspaceSnapshot) error {
		devName := deviceID
		for i := range snap.Devices {
			if snap.Devices[i].ID == deviceID {
				snap.Devices[i].Status = "offline"
				snap.Devices[i].LastSeen = "Disconnected"
				devName = snap.Devices[i].Name
			}
		}
		for bi := range snap.Boards {
			b := &snap.Boards[bi]
			var paused []domain.CanvasNode
			for ni := range b.Nodes {
				if b.Nodes[ni].Type == "agent" && b.Nodes[ni].DeviceID == deviceID &&
					(b.Nodes[ni].Status == "running" || b.Nodes[ni].Status == "revising" || b.Nodes[ni].Status == "stuck") {
					gateID := uid("inbox")
					b.Nodes[ni].Status = "paused"
					b.Nodes[ni].PendingGateID = gateID
					b.Nodes[ni].WaitingOn = "Waiting on device: " + devName + " (Offline)"
					b.Nodes[ni].Logs = append(b.Nodes[ni].Logs, "Paused: client device disconnected")
					b.InboxItems = append([]domain.InboxItem{{
						ID: gateID, NodeID: b.Nodes[ni].ID, AgentName: b.Nodes[ni].Persona,
						Kind: "permission", Title: "Device offline: " + devName,
						Detail: fmt.Sprintf("%s disconnected mid-task. Reconnect `teefd` to auto-resume, or steer to another device.", devName),
						Status: "open", CreatedAt: "Just now",
					}}, b.InboxItems...)
					paused = append(paused, b.Nodes[ni])
				}
			}
			if len(paused) > 0 {
				emitDeviceStateNotice(b, devName, false, paused)
			}
		}
		return nil
	})
	s.broadcastDeviceStatusScoped()
	st := s.store.GetSettings()
	notify.PostDiscordAsync(st.Discord, notify.DiscordNotice{
		EventKind:     "device",
		InstanceTitle: st.InstanceTitle,
		Actor:         deviceID,
		Title:         "Client device disconnected",
		Description:   "Active pods on this machine were paused with a Needs You gate until reconnect.",
	})
}

// addPodUsage adds a finished run's reported usage to the pod's running totals.
func addPodUsage(n *domain.CanvasNode, run *domain.PodUsage) {
	if run == nil {
		return
	}
	if n.Usage == nil {
		n.Usage = &domain.PodUsage{}
	}
	n.Usage.AddRun(*run)
}

// EvaluateUnblocked checks queued pods whose upstream edges are all complete/approved and launches them.
func (s *Scheduler) EvaluateUnblocked(workspaceID string) {
	var unblocked []domain.CanvasNode
	updated, err := s.store.MutateBoard(workspaceID, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
		unblocked = unblockReadyPods(b)
		syncWaitingReasons(b)
		return nil
	})
	if err == nil && len(unblocked) > 0 {
		s.hub.Broadcast(workspaceID, protocol.EventNodeUpsert, updated)
		for _, pod := range unblocked {
			s.DispatchPod(workspaceID, pod)
		}
	}
}

func syncWaitingReasons(b *domain.Board) bool {
	changed := false
	nodeMap := make(map[string]domain.CanvasNode, len(b.Nodes))
	for _, n := range b.Nodes {
		nodeMap[n.ID] = n
	}
	for i := range b.Nodes {
		n := &b.Nodes[i]
		if n.Type != "agent" {
			continue
		}
		if n.Status == "queued" {
			var blockers []string
			for _, e := range b.Edges {
				if e.TargetID != n.ID || e.Kind != "dependency" {
					continue
				}
				src, ok := nodeMap[e.SourceID]
				if !ok {
					continue
				}
				switch src.Type {
				case "agent":
					if src.Status != "done" && src.Status != "approved" {
						blockers = append(blockers, fmt.Sprintf("%s (%s)", src.Persona, strings.ReplaceAll(src.Status, "_", " ")))
					}
				case "diff":
					if src.ReviewStatus != "approved" {
						parts := strings.Split(src.FilePath, "/")
						blockers = append(blockers, "diff approval: "+parts[len(parts)-1])
					}
				}
			}
			nextWait := ""
			if len(blockers) > 0 {
				nextWait = "Waiting on " + strings.Join(blockers, ", ")
			}
			if n.WaitingOn != nextWait {
				n.WaitingOn = nextWait
				changed = true
			}
		} else if n.Status == "done" || n.Status == "approved" {
			if n.WaitingOn != "" || n.ErrorMessage != "" {
				n.WaitingOn = ""
				n.ErrorMessage = ""
				changed = true
			}
		}
	}
	return changed
}

// StartHealthLoop monitors real active pods for elapsed runtime, stall/stuck detection, and waiting reasons.
func (s *Scheduler) StartHealthLoop(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.checkPodHealth()
			}
		}
	}()
}

func (s *Scheduler) checkPodHealth() {
	now := time.Now()
	snap := s.store.Snapshot()
	for _, b := range snap.Boards {
		hasActive := false
		for _, n := range b.Nodes {
			if n.Type == "agent" && (n.Status == "running" || n.Status == "revising" || n.Status == "stuck" || n.Status == "queued") {
				hasActive = true
				break
			}
		}
		if !hasActive {
			continue
		}
		changed := false
		updated, err := s.store.MutateBoard(b.ID, func(board *domain.Board, _ *domain.WorkspaceSnapshot) error {
			for i := range board.Nodes {
				n := &board.Nodes[i]
				if n.Type != "agent" {
					continue
				}
				if n.Status == "running" || n.Status == "revising" || n.Status == "stuck" {
					// Skip simulated pods (handled by StartSimLoop)
					if s.simMode && (n.DeviceID == "" || !s.hub.IsDeviceConnected(n.DeviceID)) {
						continue
					}
					n.ElapsedSeconds += 5
					changed = true

					// A pod waiting on the operator in its browser is quiet, not stuck.
					if s.browserHoldsPod(board.ID, n.ID) {
						s.touchPod(n.ID)
					}
					lastAct, ok := s.lastPodActivity(n.ID)
					if !ok {
						s.touchPod(n.ID)
						lastAct = now
					}
					silentFor := now.Sub(lastAct)
					if silentFor >= podStuckThreshold {
						mins := int(silentFor.Minutes())
						secs := int(silentFor.Seconds()) % 60
						waitText := fmt.Sprintf("Stuck? No output for %dm %02ds — inspect session or steer", mins, secs)
						newlyStuck := n.Status != "stuck"
						if newlyStuck || n.WaitingOn != waitText {
							n.Status = "stuck"
							n.WaitingOn = waitText
							changed = true
						}
						if newlyStuck {
							emitPodStuckNotice(board, *n, silentFor)
						}
					}
				}
			}
			if syncWaitingReasons(board) {
				changed = true
			}
			return nil
		})
		if err == nil && changed {
			s.hub.Broadcast(b.ID, protocol.EventHeatmapTick, updated)
		}
	}
}

func unblockReadyPods(b *domain.Board) []domain.CanvasNode {
	nodeMap := make(map[string]domain.CanvasNode, len(b.Nodes))
	for _, n := range b.Nodes {
		nodeMap[n.ID] = n
	}
	var started []domain.CanvasNode
	for i := range b.Nodes {
		n := &b.Nodes[i]
		if n.Type != "agent" || n.Status != "queued" {
			continue
		}
		incoming := 0
		ready := true
		for _, e := range b.Edges {
			if e.TargetID != n.ID || e.Kind != "dependency" {
				continue
			}
			incoming++
			src, ok := nodeMap[e.SourceID]
			if !ok {
				continue
			}
			switch src.Type {
			case "agent":
				if src.Status != "done" && src.Status != "approved" {
					ready = false
				}
			case "diff":
				if src.ReviewStatus != "approved" {
					ready = false
				}
			case "goal":
				if src.Status != "orchestrating" && src.Status != "complete" {
					ready = false
				}
			}
		}
		if incoming > 0 && ready {
			n.Status = "running"
			n.WaitingOn = ""
			n.Logs = append(n.Logs, "Upstream gates cleared — starting execution...")
			n.TerminalLines = append(n.TerminalLines, domain.TerminalLine{
				ID: uid("tl"), Time: time.Now().Format("15:04:05"), Kind: "cmd",
				Text: fmt.Sprintf("[%s] Upstream handoffs ready — dispatching %s (%s)", n.DeviceName, n.CliRuntime, n.EffortLevel),
			})
			b.Activities = append([]domain.ActivityItem{{
				ID: uid("act"), Actor: n.Persona, Action: "started via Orchestrator handoff",
				Detail: n.Title, NodeID: n.ID, Timestamp: "Just now", Kind: "handoff",
			}}, b.Activities...)
			started = append(started, *n)
		}
	}

	// Move parent goals into 'close_review' and generate a 'What Was Done' summary doc when all spawned tasks are done.
	var readyToReviewGoalIDs []string
	for i := range b.Nodes {
		g := &b.Nodes[i]
		if g.Type != "goal" || g.Status != "orchestrating" || len(g.SpawnedTaskIDs) == 0 {
			continue
		}
		allDone := true
		for _, cid := range g.SpawnedTaskIDs {
			c, ok := nodeMap[cid]
			if !ok || c.Type != "agent" || (c.Status != "done" && c.Status != "approved") {
				allDone = false
				break
			}
		}
		if allDone {
			readyToReviewGoalIDs = append(readyToReviewGoalIDs, g.ID)
		}
	}
	for _, gid := range readyToReviewGoalIDs {
		orchestrator.BuildCloseReview(b, gid)
	}
	return started
}

// StartSimLoop advances simulated virtual pods when --sim mode is active (skips real connected daemons).
func (s *Scheduler) StartSimLoop(ctx context.Context) {
	if !s.simMode {
		return
	}
	go func() {
		ticker := time.NewTicker(3 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.stepSimulatedBoards()
			}
		}
	}()
}

func (s *Scheduler) stepSimulatedBoards() {
	snap := s.store.Snapshot()
	for _, b := range snap.Boards {
		if !b.SimulationRunning {
			continue
		}
		changed := false
		updated, err := s.store.MutateBoard(b.ID, func(board *domain.Board, _ *domain.WorkspaceSnapshot) error {
			for i := range board.Nodes {
				n := &board.Nodes[i]
				if n.Type != "agent" || (n.Status != "running" && n.Status != "revising") {
					continue
				}
				// Skip pods owned by a real connected teefd daemon
				if n.DeviceID != "" && s.hub.IsDeviceConnected(n.DeviceID) {
					continue
				}
				changed = true
				n.ElapsedSeconds += 3
				nextIdx := -1
				for si, st := range n.Steps {
					if !st.Done {
						nextIdx = si
						break
					}
				}
				if nextIdx != -1 && n.ElapsedSeconds%6 < 3 {
					n.Steps[nextIdx].Done = true
					stepLabel := n.Steps[nextIdx].Label
					allDone := true
					for _, st := range n.Steps {
						if !st.Done {
							allDone = false
							break
						}
					}
					kind := "patch"
					msg := "Completed step: " + stepLabel
					if allDone {
						kind = "ok"
						msg = "Verified & completed: " + stepLabel
						n.Status = "done"
						board.Activities = append([]domain.ActivityItem{{
							ID: uid("act"), Actor: n.Persona, Action: "finished task execution",
							Detail: fmt.Sprintf("%s — all %d steps verified.", n.Title, len(n.Steps)),
							NodeID: n.ID, Timestamp: "Just now", Kind: "handoff",
						}}, board.Activities...)
					}
					n.Logs = append(n.Logs, msg)
					if len(n.Logs) > 5 {
						n.Logs = n.Logs[len(n.Logs)-5:]
					}
					n.TerminalLines = append(n.TerminalLines, domain.TerminalLine{
						ID: uid("tl"), Time: time.Now().Format("15:04:05"), Kind: kind, Text: msg,
					})
					if len(n.TerminalLines) > 16 {
						n.TerminalLines = n.TerminalLines[len(n.TerminalLines)-16:]
					}
				}
			}
			if len(unblockReadyPods(board)) > 0 {
				changed = true
			}
			return nil
		})
		if err == nil && changed {
			s.hub.Broadcast(b.ID, protocol.EventHeatmapTick, updated)
		}
	}
}
