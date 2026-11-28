package daemon

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/protocol"
)

var reStepDoneMarker = regexp.MustCompile(`(?i)\[STEP\s+(\d+)\s+DONE\]`)

// AssembleSystemPrompt builds the role/guardrails/memory/protocol layer (passed via --append-system-prompt when supported).
func AssembleSystemPrompt(job protocol.DispatchJobPayload) string {
	var b strings.Builder
	if job.AgentName != "" || job.Role != "" || job.PersonaInstructions != "" {
		fmt.Fprintf(&b, "You are %s (%s) executing a task orchestrated by Teef.\n", nonEmpty(job.AgentName, "Agent"), nonEmpty(job.Role, "Engineer"))
		if job.PersonaInstructions != "" {
			b.WriteString(strings.TrimSpace(job.PersonaInstructions) + "\n")
		}
	}
	if len(job.TeamGuardrails) > 0 {
		b.WriteString("\nTeam Guardrails:\n")
		for _, g := range job.TeamGuardrails {
			if s := strings.TrimSpace(g); s != "" {
				fmt.Fprintf(&b, "- %s\n", s)
			}
		}
	}
	if len(job.SharedMemory) > 0 {
		b.WriteString("\nShared Team Memory (MUST honor):\n")
		for _, m := range job.SharedMemory {
			if s := strings.TrimSpace(m); s != "" {
				fmt.Fprintf(&b, "- %s\n", s)
			}
		}
	}
	b.WriteString("\nTeef Execution Protocol:\n")
	b.WriteString("- Work directly and autonomously in the assigned working directory.\n")
	switch strings.ToLower(strings.TrimSpace(job.Autonomy)) {
	case "ask_all":
		b.WriteString("- Autonomy (Plan Only): Inspect the codebase and propose changes without mutating files.\n")
	case "full_auto":
		b.WriteString("- Autonomy (Full Auto): You are authorized to read/edit files and run local builds, tests, and shell commands end-to-end without stopping for routine approvals.\n")
	default:
		b.WriteString("- Autonomy (Autonomous Execution, Escalate Important Decisions Only): You are ALREADY authorized to read/write files and run local build, lint, test, and inspection commands inside this workspace — never stop or ask permission for normal file edits or local shell commands.\n")
	}
	const decisions = "unclear requirements or product trade-offs, conflicting instructions, another session or agent working on the same files, irreversible or destructive actions (git push, deleting data or secrets, production deploys), or breaking API or architecture changes"
	if job.AskTool {
		b.WriteString("- Ask the Operator with the ask_operator tool when a decision is theirs: " + decisions + ". It puts your question in their Inbox and waits for the answer, and your work continues afterwards. Don't guess on these, and don't ask about routine edits, builds or tests.\n")
	} else {
		b.WriteString("- Ask the Operator when a decision is theirs: " + decisions + ". Write the question on its own line starting with `QUESTION: `. Don't ask about routine edits, builds or tests.\n")
	}
	b.WriteString("- If you finish while a decision is still open, end your final message with a line starting `QUESTION: `. Teef puts it in the Operator's Inbox and resumes you with the answer.\n")
	b.WriteString("- If Owned File Scope or Sibling Agents are listed, strictly respect file boundaries and do not edit files owned by sibling agents.\n")
	b.WriteString("- When planned steps are listed, emit a brief `[STEP N DONE]` marker (1-based) as you complete each milestone.\n")
	b.WriteString("- End with a crisp Summary covering: what changed, files modified, verification run, and any handoff notes for teammates.\n")
	if job.BrowserTools {
		b.WriteString("- Browser: for any web browsing, checking a running web app, or screenshots, use the teef-browser tools (the Operator watches this browser live and can take over). This applies even when the task names Playwright, Puppeteer, Selenium or Chrome: do not install or launch another browser for that work. Save screenshots with the screenshot tool's path, set sizes with its viewport tool, and call request_help when a human is needed. Writing or running the project's own automated test suite is the only exception. If a teef-browser tool truly cannot do a step, say why in your Summary.\n")
	}
	return strings.TrimSpace(b.String())
}

// AssembleTaskPrompt builds the structured task brief (goal, task, steps, scope, siblings, upstream handoffs, checklists).
func AssembleTaskPrompt(job protocol.DispatchJobPayload) string {
	// Resuming an existing CLI session (mid-flight steer or diff revision): send focused follow-up only.
	if strings.TrimSpace(job.SessionID) != "" {
		var b strings.Builder
		b.WriteString("Operator Follow-Up / Steering Directive:\n")
		b.WriteString(strings.TrimSpace(job.Prompt))
		if len(job.SharedMemory) > 0 {
			b.WriteString("\n\nNew Shared Team Memory (MUST honor):\n")
			for _, m := range job.SharedMemory {
				fmt.Fprintf(&b, "- %s\n", m)
			}
		}
		appendAttachmentsToPrompt(&b, job.Attachments)
		b.WriteString("\n\nApply this directive in the current workspace, verify your changes, and end with a concise summary.")
		return b.String()
	}

	var b strings.Builder
	if job.GoalTitle != "" {
		fmt.Fprintf(&b, "Parent Goal: %s\n", job.GoalTitle)
		if job.GoalPrompt != "" && strings.TrimSpace(job.GoalPrompt) != strings.TrimSpace(job.Prompt) {
			gp := strings.TrimSpace(job.GoalPrompt)
			if len(gp) > 600 {
				gp = gp[:600] + "…"
			}
			fmt.Fprintf(&b, "Goal Context: %s\n", gp)
		}
		if job.TargetBranch != "" {
			fmt.Fprintf(&b, "Target Workstream: %s\n", job.TargetBranch)
		}
		b.WriteString("\n")
	}

	fmt.Fprintf(&b, "Task: %s\n", job.Title)
	if job.Prompt != "" {
		fmt.Fprintf(&b, "Instructions:\n%s\n", strings.TrimSpace(job.Prompt))
	}
	if len(job.OwnedPaths) > 0 {
		b.WriteString("\nOwned File Scope (focus edits here):\n")
		for _, p := range job.OwnedPaths {
			fmt.Fprintf(&b, "- %s\n", p)
		}
	}
	if len(job.Steps) > 0 {
		b.WriteString("\nPlanned Milestones:\n")
		for i, st := range job.Steps {
			fmt.Fprintf(&b, "%d. %s\n", i+1, st)
		}
	}
	if len(job.SiblingTasks) > 0 {
		b.WriteString("\nSibling Agents in Same Goal (coordinate — do not overwrite their owned paths):\n")
		for _, sib := range job.SiblingTasks {
			fmt.Fprintf(&b, "- %s\n", sib)
		}
	}
	if len(job.UpstreamHandoffs) > 0 {
		b.WriteString("\nCompleted Upstream Handoffs (use these findings/outputs):\n")
		for _, up := range job.UpstreamHandoffs {
			fmt.Fprintf(&b, "- %s\n", up)
		}
	}
	appendAttachmentsToPrompt(&b, job.Attachments)
	if len(job.SkillChecklists) > 0 {
		b.WriteString("\nSkill Checklist:\n")
		for _, step := range job.SkillChecklists {
			fmt.Fprintf(&b, "- %s\n", step)
		}
	}
	if len(job.AllowedTools) > 0 {
		fmt.Fprintf(&b, "\nEquipped Capabilities: %s\n", strings.Join(job.AllowedTools, ", "))
	}
	return strings.TrimSpace(b.String())
}

func appendAttachmentsToPrompt(b *strings.Builder, atts []protocol.AttachmentContext) {
	if len(atts) == 0 {
		return
	}
	b.WriteString("\nAttachments (use extracted content or inspect file path):\n")
	for _, a := range atts {
		ref := a.ID
		if a.ShortID != "" {
			ref = "@a:" + a.ShortID
		}
		fmt.Fprintf(b, "- [%s] %s (%s, %d bytes)", ref, a.FileName, a.MimeType, a.SizeBytes)
		if a.FilePath != "" {
			fmt.Fprintf(b, " | path: %s", a.FilePath)
		}
		b.WriteString("\n")
		if txt := strings.TrimSpace(a.ExtractedText); txt != "" {
			if len(txt) > 3000 {
				txt = txt[:3000] + "…"
			}
			fmt.Fprintf(b, "  Extracted text:\n  %s\n", strings.ReplaceAll(txt, "\n", "\n  "))
		}
	}
}

// AssemblePrompt combines system and task briefs for CLIs without a dedicated --append-system-prompt flag.
func AssemblePrompt(job protocol.DispatchJobPayload) string {
	if strings.TrimSpace(job.SessionID) != "" {
		return AssembleTaskPrompt(job)
	}
	sys := AssembleSystemPrompt(job)
	task := AssembleTaskPrompt(job)
	if sys == "" {
		return task
	}
	return task + "\n\n---\n\n" + sys
}

// StreamParserState holds incremental state while scanning stdout/stderr of a running CLI job.
type StreamParserState struct {
	SessionID         string
	ResultSummary     string
	ResultIsError     bool
	ResultError       string
	PermissionDenials []string
	Usage             *domain.PodUsage
	AgyTextBuf        string
	LastAssistantText string
	SawReadOrSearch   bool
	SawWriteOrExec    bool
	EmittedAutoStep1  bool
	EmittedAutoStep2  bool
}

// ParsedStreamUpdate is the structured effect extracted from a single CLI output line.
type ParsedStreamUpdate struct {
	Events            []StreamEvent
	Activity          bool   // true whenever live stream activity (thinking delta, status, step_update, tool_result) was observed
	ActivityHint      string // optional human-readable hint during silent thinking/API calls
	SessionID         string
	TouchedPaths      []string
	CompletedSteps    []int // 0-based step indices
	ResultSummary     string
	ResultIsError     bool
	ResultError       string
	PermissionDenials []string
}

// ParseCLILine parses structured stream-json NDJSON from Claude Code / Antigravity CLI, falling back to plain text.
func ParseCLILine(binName, line string, st *StreamParserState, fallback func(string) (StreamEvent, bool)) ParsedStreamUpdate {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return ParsedStreamUpdate{}
	}
	if strings.HasPrefix(trimmed, "{") && strings.HasSuffix(trimmed, "}") {
		switch binName {
		case "claude":
			if upd, ok := parseClaudeStreamJSON(trimmed, st); ok {
				return upd
			}
		case "agy", "antigravity":
			if upd, ok := parseAgyStreamJSON(trimmed, st); ok {
				return upd
			}
		}
	}

	// Plain-text fallback (stderr, non-JSON CLIs, custom adapters)
	if idx := strings.LastIndexByte(trimmed, '\r'); idx != -1 {
		trimmed = strings.TrimSpace(trimmed[idx+1:])
	}
	if trimmed == "" {
		return ParsedStreamUpdate{}
	}
	upd := ParsedStreamUpdate{
		CompletedSteps: extractStepMarkers(trimmed),
	}
	if fallback != nil {
		if ev, ok := fallback(trimmed); ok {
			upd.Events = append(upd.Events, ev)
		}
	}
	return upd
}

func parseClaudeStreamJSON(raw string, st *StreamParserState) (ParsedStreamUpdate, bool) {
	var envelope struct {
		Type           string  `json:"type"`
		Subtype        string  `json:"subtype"`
		Status         string  `json:"status"`
		SessionID      string  `json:"session_id"`
		Model          string  `json:"model"`
		PermissionMode string  `json:"permissionMode"`
		IsError        bool    `json:"is_error"`
		Result         string  `json:"result"`
		NumTurns       int     `json:"num_turns"`
		DurationMS     int64   `json:"duration_ms"`
		TotalCostUSD   float64 `json:"total_cost_usd"`
		Usage          *struct {
			InputTokens              int64 `json:"input_tokens"`
			OutputTokens             int64 `json:"output_tokens"`
			CacheReadInputTokens     int64 `json:"cache_read_input_tokens"`
			CacheCreationInputTokens int64 `json:"cache_creation_input_tokens"`
		} `json:"usage"`
		PermissionDenials []json.RawMessage `json:"permission_denials"`
		Event             *struct {
			Type         string `json:"type"`
			ContentBlock *struct {
				Type string `json:"type"`
				Name string `json:"name"`
			} `json:"content_block"`
			Delta *struct {
				Type string `json:"type"`
			} `json:"delta"`
		} `json:"event"`
		Message *struct {
			Content []struct {
				Type    string          `json:"type"`
				Text    string          `json:"text"`
				Name    string          `json:"name"`
				Input   map[string]any  `json:"input"`
				IsError bool            `json:"is_error"`
				Content json.RawMessage `json:"content"`
			} `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal([]byte(raw), &envelope); err != nil || envelope.Type == "" {
		return ParsedStreamUpdate{}, false
	}

	upd := ParsedStreamUpdate{Activity: true}
	if envelope.SessionID != "" && envelope.SessionID != st.SessionID {
		st.SessionID = envelope.SessionID
		upd.SessionID = envelope.SessionID
	}

	switch envelope.Type {
	case "system":
		if envelope.Subtype == "init" {
			info := "Claude session initialized"
			var parts []string
			if envelope.Model != "" {
				parts = append(parts, "model="+envelope.Model)
			}
			if envelope.PermissionMode != "" {
				parts = append(parts, "mode="+envelope.PermissionMode)
			}
			if len(parts) > 0 {
				info += " (" + strings.Join(parts, ", ") + ")"
			}
			upd.Events = append(upd.Events, StreamEvent{Kind: "info", Text: info})
		} else if envelope.Subtype == "status" && envelope.Status != "" {
			upd.ActivityHint = "Model status: " + envelope.Status
		}
		return upd, true

	case "stream_event":
		// Live partial tokens/thinking from --include-partial-messages keep heartbeat alive without spamming terminal lines.
		if envelope.Event != nil {
			switch envelope.Event.Type {
			case "content_block_start":
				if envelope.Event.ContentBlock != nil {
					switch envelope.Event.ContentBlock.Type {
					case "thinking":
						upd.ActivityHint = "Reasoning deeply…"
					case "tool_use":
						if envelope.Event.ContentBlock.Name != "" {
							upd.ActivityHint = "Preparing " + envelope.Event.ContentBlock.Name + "…"
						}
					}
				}
			case "content_block_delta":
				if envelope.Event.Delta != nil && envelope.Event.Delta.Type == "thinking_delta" {
					upd.ActivityHint = "Reasoning deeply…"
				}
			}
		}
		return upd, true

	case "rate_limit_event":
		// Suppress noisy rate-limit telemetry lines from terminal log (still counts as live activity)
		return upd, true

	case "assistant":
		if envelope.Message == nil {
			return upd, true
		}
		for _, blk := range envelope.Message.Content {
			switch blk.Type {
			case "tool_use":
				ev, touched, isRead, isWrite := summarizeToolUse(blk.Name, blk.Input)
				if ev.Text != "" {
					upd.Events = append(upd.Events, ev)
				}
				if touched != "" {
					upd.TouchedPaths = append(upd.TouchedPaths, touched)
				}
				if isRead {
					st.SawReadOrSearch = true
				}
				if isWrite {
					st.SawWriteOrExec = true
				}
			case "text":
				txt := strings.TrimSpace(blk.Text)
				if txt == "" {
					continue
				}
				st.LastAssistantText = txt
				upd.CompletedSteps = append(upd.CompletedSteps, extractStepMarkers(txt)...)
				for _, l := range compactTextLines(txt, 3) {
					upd.Events = append(upd.Events, StreamEvent{Kind: "info", Text: l})
				}
			}
		}
		return upd, true

	case "user":
		if envelope.Message == nil {
			return upd, true
		}
		for _, blk := range envelope.Message.Content {
			if blk.Type == "tool_result" && blk.IsError {
				preview := extractRawText(blk.Content)
				if preview != "" {
					upd.Events = append(upd.Events, StreamEvent{Kind: "warn", Text: "Tool error: " + truncateText(preview, 180)})
				}
			}
		}
		return upd, true

	case "result":
		summary := strings.TrimSpace(envelope.Result)
		if summary == "" {
			summary = strings.TrimSpace(st.LastAssistantText)
		}
		st.ResultSummary = summary
		upd.ResultSummary = summary
		if envelope.Usage != nil || envelope.TotalCostUSD > 0 || envelope.NumTurns > 0 {
			u := domain.PodUsage{Runs: 1, Turns: envelope.NumTurns, CostUSD: envelope.TotalCostUSD}
			if eu := envelope.Usage; eu != nil {
				u.InputTokens = eu.InputTokens
				u.OutputTokens = eu.OutputTokens
				u.CacheReadTokens = eu.CacheReadInputTokens
				u.CacheWriteTokens = eu.CacheCreationInputTokens
			}
			st.Usage = &u
		}

		for _, rawDenial := range envelope.PermissionDenials {
			var dm map[string]any
			if json.Unmarshal(rawDenial, &dm) == nil {
				tool := stringField(dm, "tool_name", "tool", "name")
				if tool != "" {
					st.PermissionDenials = append(st.PermissionDenials, tool)
					upd.PermissionDenials = append(upd.PermissionDenials, tool)
				}
			}
		}

		if envelope.IsError || strings.HasPrefix(envelope.Subtype, "error") {
			st.ResultIsError = true
			upd.ResultIsError = true
			errMsg := summary
			if errMsg == "" {
				errMsg = "Claude CLI returned " + nonEmpty(envelope.Subtype, "error")
			}
			st.ResultError = truncateText(errMsg, 320)
			upd.ResultError = st.ResultError
			upd.Events = append(upd.Events, StreamEvent{Kind: "warn", Text: "Error: " + st.ResultError})
		} else {
			secs := float64(envelope.DurationMS) / 1000.0
			msg := fmt.Sprintf("Completed in %d turn(s) (%.1fs", maxInt(1, envelope.NumTurns), secs)
			if envelope.TotalCostUSD > 0 {
				msg += fmt.Sprintf(", $%.4f", envelope.TotalCostUSD)
			}
			msg += ")"
			upd.Events = append(upd.Events, StreamEvent{Kind: "ok", Text: msg})
		}
		return upd, true
	}

	return upd, true
}

func parseAgyStreamJSON(raw string, st *StreamParserState) (ParsedStreamUpdate, bool) {
	var envelope struct {
		Event          string `json:"event"`
		ConversationID string `json:"conversation_id"`
		Init           *struct {
			CWD            string `json:"cwd"`
			PermissionMode string `json:"permission_mode"`
		} `json:"init"`
		StepUpdate map[string]any `json:"step_update"`
		Result     *struct {
			ConversationID  string  `json:"conversation_id"`
			Status          string  `json:"status"`
			Response        string  `json:"response"`
			Error           string  `json:"error"`
			DurationSeconds float64 `json:"duration_seconds"`
			NumTurns        int     `json:"num_turns"`
		} `json:"result"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(raw), &envelope); err != nil || envelope.Event == "" {
		return ParsedStreamUpdate{}, false
	}

	upd := ParsedStreamUpdate{Activity: true}
	cid := envelope.ConversationID
	if cid == "" && envelope.Result != nil {
		cid = envelope.Result.ConversationID
	}
	if cid == "" && envelope.StepUpdate != nil {
		cid = stringField(envelope.StepUpdate, "conversation_id")
	}
	if cid != "" && cid != st.SessionID {
		st.SessionID = cid
		upd.SessionID = cid
	}

	switch envelope.Event {
	case "init":
		mode := ""
		if envelope.Init != nil {
			mode = envelope.Init.PermissionMode
		}
		msg := "Antigravity session initialized"
		if mode != "" {
			msg += " (mode=" + mode + ")"
		}
		upd.Events = append(upd.Events, StreamEvent{Kind: "info", Text: msg})
		return upd, true

	case "step_update":
		if envelope.StepUpdate == nil {
			return upd, true
		}
		stepType := strings.ToLower(stringField(envelope.StepUpdate, "step_type"))
		state := strings.ToUpper(stringField(envelope.StepUpdate, "state"))
		if stepType == "user_input" {
			return upd, true
		}
		if stepType == "agent_response" {
			delta := stringField(envelope.StepUpdate, "text_delta")
			if delta != "" {
				st.AgyTextBuf += delta
			} else if state == "DONE" {
				upd.ActivityHint = "Reasoning…"
			}
			for {
				idx := strings.IndexByte(st.AgyTextBuf, '\n')
				if idx == -1 {
					break
				}
				line := strings.TrimSpace(st.AgyTextBuf[:idx])
				st.AgyTextBuf = st.AgyTextBuf[idx+1:]
				if line != "" {
					st.LastAssistantText = line
					upd.CompletedSteps = append(upd.CompletedSteps, extractStepMarkers(line)...)
					upd.Events = append(upd.Events, StreamEvent{Kind: "info", Text: truncateText(line, 220)})
				}
			}
			if state == "DONE" && strings.TrimSpace(st.AgyTextBuf) != "" {
				rem := strings.TrimSpace(st.AgyTextBuf)
				st.AgyTextBuf = ""
				st.LastAssistantText = rem
				upd.CompletedSteps = append(upd.CompletedSteps, extractStepMarkers(rem)...)
				upd.Events = append(upd.Events, StreamEvent{Kind: "info", Text: truncateText(rem, 220)})
			}
			return upd, true
		}

		// Tool or execution step update from agy — extract nested tool_info.parameters cleanly!
		toolParams := extractAgyToolParams(envelope.StepUpdate)
		toolName := stringField(envelope.StepUpdate, "tool_name", "tool", "name")
		if toolName == "" {
			if ti, ok := envelope.StepUpdate["tool_info"].(map[string]any); ok {
				toolName = stringField(ti, "name", "tool_name")
			}
		}
		if toolName == "" {
			toolName = stepType
		}
		if state == "ACTIVE" || state == "RUNNING" || state == "DONE" {
			if stepType == "thinking" || stepType == "thought" || stepType == "planner_thought" {
				upd.ActivityHint = "Reasoning deeply…"
				return upd, true
			}
			ev, touched, isRead, isWrite := summarizeToolUse(toolName, toolParams)
			if state == "ACTIVE" || state == "RUNNING" {
				if ev.Text != "" {
					upd.Events = append(upd.Events, ev)
				}
			} else if state == "DONE" && touched != "" {
				// Track touched path on completion without duplicating the ACTIVE log line
				upd.TouchedPaths = append(upd.TouchedPaths, touched)
			}
			if touched != "" && (state == "ACTIVE" || state == "RUNNING") {
				upd.TouchedPaths = append(upd.TouchedPaths, touched)
			}
			if isRead {
				st.SawReadOrSearch = true
			}
			if isWrite {
				st.SawWriteOrExec = true
			}
		}
		return upd, true

	case "result":
		if envelope.Result == nil {
			return upd, true
		}
		if rem := strings.TrimSpace(st.AgyTextBuf); rem != "" {
			st.AgyTextBuf = ""
			upd.CompletedSteps = append(upd.CompletedSteps, extractStepMarkers(rem)...)
		}
		summary := strings.TrimSpace(envelope.Result.Response)
		if summary == "" {
			summary = strings.TrimSpace(st.LastAssistantText)
		}
		st.ResultSummary = summary
		upd.ResultSummary = summary
		status := strings.ToUpper(envelope.Result.Status)
		if status != "" && status != "SUCCESS" && status != "OK" {
			st.ResultIsError = true
			upd.ResultIsError = true
			errMsg := strings.TrimSpace(envelope.Result.Error)
			if errMsg == "" {
				errMsg = "Antigravity CLI exited with status " + status
			}
			st.ResultError = truncateText(errMsg, 320)
			upd.ResultError = st.ResultError
			upd.Events = append(upd.Events, StreamEvent{Kind: "warn", Text: "Error: " + st.ResultError})
		} else {
			msg := fmt.Sprintf("Completed in %d turn(s) (%.1fs)", maxInt(1, envelope.Result.NumTurns), envelope.Result.DurationSeconds)
			upd.Events = append(upd.Events, StreamEvent{Kind: "ok", Text: msg})
		}
		return upd, true

	case "error":
		st.ResultIsError = true
		upd.ResultIsError = true
		errMsg := nonEmpty(strings.TrimSpace(envelope.Error), "Antigravity CLI error")
		st.ResultError = truncateText(errMsg, 320)
		upd.ResultError = st.ResultError
		upd.Events = append(upd.Events, StreamEvent{Kind: "warn", Text: "Error: " + st.ResultError})
		return upd, true
	}

	return upd, true
}

func extractAgyToolParams(stepUpdate map[string]any) map[string]any {
	merged := make(map[string]any, len(stepUpdate)+8)
	for k, v := range stepUpdate {
		merged[k] = v
	}
	if ti, ok := stepUpdate["tool_info"].(map[string]any); ok {
		for k, v := range ti {
			if k != "parameters" {
				merged[k] = v
			}
		}
		if params, ok := ti["parameters"].(map[string]any); ok {
			for k, v := range params {
				merged[k] = v
			}
		}
	}
	return merged
}

func summarizeToolUse(name string, input map[string]any) (ev StreamEvent, touchedPath string, isRead, isWrite bool) {
	lower := strings.ToLower(strings.TrimSpace(name))
	filePath := stringField(input, "file_path", "target_file", "path", "Path", "TargetFile", "AbsolutePath", "DirectoryPath", "SearchPath", "notebook_path")
	cmdText := stringField(input, "command", "CommandLine", "cmd")
	pattern := stringField(input, "pattern", "Pattern", "query", "Query")
	desc := stringField(input, "description", "focus", "toolSummary", "summary", "title")

	switch lower {
	case "read", "view_file", "read_file", "list_dir", "ls":
		target := shortPathLabel(filePath)
		if target == "" {
			target = desc
		}
		return StreamEvent{Kind: "info", Text: "Reading " + nonEmpty(target, "files")}, "", true, false

	case "grep", "grep_search", "glob", "find_by_name", "search":
		q := pattern
		if q == "" {
			q = shortPathLabel(filePath)
		}
		return StreamEvent{Kind: "info", Text: "Searching " + nonEmpty(truncateText(q, 90), "workspace")}, "", true, false

	case "edit", "write", "write_file", "multiedit", "notebookedit", "write_to_file", "replace_file_content", "multi_replace_file_content", "sed_file", "edit_file":
		target := shortPathLabel(filePath)
		return StreamEvent{Kind: "patch", Text: "Editing " + nonEmpty(target, "file")}, filePath, false, true

	case "bash", "run_command", "shell", "terminal":
		c := cmdText
		if c == "" {
			c = desc
		}
		return StreamEvent{Kind: "cmd", Text: "$ " + truncateText(nonEmpty(c, "command"), 140)}, "", false, true

	case "update_focus":
		if desc != "" {
			return StreamEvent{Kind: "info", Text: desc}, "", false, false
		}
		return StreamEvent{}, "", false, false

	case "update_steps":
		return StreamEvent{}, "", false, false

	case "task", "agent", "invoke_subagent":
		return StreamEvent{Kind: "info", Text: "Subagent: " + truncateText(nonEmpty(desc, name), 120)}, "", true, false

	case "thinking", "thought", "planner_thought":
		return StreamEvent{}, "", false, false

	default:
		if lower == "" {
			return StreamEvent{}, "", false, false
		}
		label := name
		if desc != "" {
			label += ": " + truncateText(desc, 100)
		} else if filePath != "" {
			label += " " + shortPathLabel(filePath)
		}
		return StreamEvent{Kind: "info", Text: "Tool: " + label}, "", false, false
	}
}

func extractStepMarkers(text string) []int {
	matches := reStepDoneMarker.FindAllStringSubmatch(text, -1)
	if len(matches) == 0 {
		return nil
	}
	var out []int
	for _, m := range matches {
		if len(m) >= 2 {
			if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
				out = append(out, n-1)
			}
		}
	}
	return out
}

func compactTextLines(text string, maxLines int) []string {
	rawLines := strings.Split(text, "\n")
	var out []string
	for _, l := range rawLines {
		s := strings.TrimSpace(l)
		if s == "" || s == "```" || strings.HasPrefix(s, "```") {
			continue
		}
		out = append(out, truncateText(s, 220))
		if len(out) >= maxLines {
			break
		}
	}
	return out
}

func extractRawText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s)
	}
	var blocks []struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &blocks) == nil {
		var parts []string
		for _, b := range blocks {
			if t := strings.TrimSpace(b.Text); t != "" {
				parts = append(parts, t)
			}
		}
		return strings.Join(parts, " ")
	}
	return strings.TrimSpace(string(raw))
}

func stringField(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				return s
			}
		}
	}
	return ""
}

func shortPathLabel(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	clean := filepath.ToSlash(p)
	parts := strings.Split(clean, "/")
	if len(parts) > 3 {
		return strings.Join(parts[len(parts)-3:], "/")
	}
	return clean
}

func truncateText(s string, maxLen int) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "…"
}

func nonEmpty(v, fallback string) string {
	if strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return fallback
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
