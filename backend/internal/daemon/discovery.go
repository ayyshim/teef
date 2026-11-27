package daemon

import (
	"context"
	"fmt"
	"os/exec"
	"strings"

	"github.com/ayyshim/teef/backend/internal/protocol"
)

type StreamEvent struct {
	Kind           string // cmd | info | patch | warn | ok | gate_permission | gate_question
	Text           string
	CommandPreview string
}

type CLIAdapter interface {
	Name() string
	Detect() (version string, installed bool)
	BuildCommand(ctx context.Context, workDir string, job protocol.DispatchJobPayload) (*exec.Cmd, error)
	ParseStreamLine(line string) (StreamEvent, bool)
}

type genericCLIAdapter struct {
	displayName string
	binary      string
	extraArgs   []string
}

func (a *genericCLIAdapter) Name() string { return a.displayName }

func (a *genericCLIAdapter) Detect() (string, bool) {
	path, err := exec.LookPath(a.binary)
	if err != nil || path == "" {
		return "", false
	}
	out, err := exec.Command(path, "--version").Output()
	if err != nil {
		return "installed", true
	}
	ver := strings.TrimSpace(string(out))
	if idx := strings.IndexByte(ver, '\n'); idx != -1 {
		ver = ver[:idx]
	}
	return ver, true
}

func AssemblePrompt(job protocol.DispatchJobPayload) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Task: %s\n", job.Title)
	if job.Prompt != "" {
		fmt.Fprintf(&b, "Instructions: %s\n", job.Prompt)
	}
	if job.PersonaInstructions != "" {
		fmt.Fprintf(&b, "\nPersona (%s - %s):\n%s\n", job.AgentName, job.Role, job.PersonaInstructions)
	}
	if len(job.SkillChecklists) > 0 {
		b.WriteString("\nSkill Checklist:\n")
		for _, step := range job.SkillChecklists {
			fmt.Fprintf(&b, "- %s\n", step)
		}
	}
	if len(job.AllowedTools) > 0 {
		fmt.Fprintf(&b, "\nAllowed Tools: %s\n", strings.Join(job.AllowedTools, ", "))
	}
	if len(job.SharedMemory) > 0 {
		b.WriteString("\nShared Team Memory (MUST honor):\n")
		for _, m := range job.SharedMemory {
			fmt.Fprintf(&b, "- %s\n", m)
		}
	}
	return b.String()
}

func (a *genericCLIAdapter) BuildCommand(ctx context.Context, workDir string, job protocol.DispatchJobPayload) (*exec.Cmd, error) {
	prompt := AssemblePrompt(job)
	binPath, err := exec.LookPath(a.binary)
	if err != nil {
		return nil, fmt.Errorf("cli %q (%s) not found in PATH", a.displayName, a.binary)
	}
	var args []string
	switch a.binary {
	case "claude":
		args = []string{"-p", prompt}
	case "gemini":
		args = []string{"-p", prompt}
	case "antigravity":
		args = []string{"run", prompt}
	case "codex":
		args = []string{"exec", prompt}
	case "opencode":
		args = []string{"run", prompt}
	default:
		args = append(args, a.extraArgs...)
		args = append(args, prompt)
	}
	cmd := exec.CommandContext(ctx, binPath, args...)
	cmd.Dir = workDir
	cmd.Env = append(cmd.Environ(),
		"REEF_JOB_ID="+job.JobID,
		"REEF_EFFORT="+job.EffortLevel,
		"REEF_AGENT_NAME="+job.AgentName,
		"REEF_AUTONOMY="+job.Autonomy,
	)
	return cmd, nil
}

func (a *genericCLIAdapter) ParseStreamLine(line string) (StreamEvent, bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return StreamEvent{}, false
	}
	lower := strings.ToLower(trimmed)
	if strings.Contains(lower, "allow this command") || strings.Contains(lower, "approve shell") || strings.Contains(lower, "[y/n]") {
		return StreamEvent{Kind: "gate_permission", Text: trimmed, CommandPreview: trimmed}, true
	}
	if strings.HasPrefix(lower, "question:") || strings.HasPrefix(lower, "clarification needed:") {
		return StreamEvent{Kind: "gate_question", Text: trimmed}, true
	}
	if strings.HasPrefix(trimmed, "+") || strings.HasPrefix(trimmed, "Updated ") || strings.HasPrefix(trimmed, "Staged ") {
		return StreamEvent{Kind: "patch", Text: trimmed}, true
	}
	if strings.Contains(lower, "warn") || strings.Contains(lower, "error") {
		return StreamEvent{Kind: "warn", Text: trimmed}, true
	}
	if strings.Contains(lower, "done") || strings.Contains(lower, "passed") || strings.Contains(lower, "verified") {
		return StreamEvent{Kind: "ok", Text: trimmed}, true
	}
	return StreamEvent{Kind: "info", Text: trimmed}, true
}

func BuiltinAdapters(custom []CustomAdapterSpec) []CLIAdapter {
	adapters := []CLIAdapter{
		&genericCLIAdapter{displayName: "Claude Code", binary: "claude"},
		&genericCLIAdapter{displayName: "Antigravity CLI", binary: "antigravity"},
		&genericCLIAdapter{displayName: "Gemini CLI", binary: "gemini"},
		&genericCLIAdapter{displayName: "Codex CLI", binary: "codex"},
		&genericCLIAdapter{displayName: "OpenCode", binary: "opencode"},
		&genericCLIAdapter{displayName: "QA Runner", binary: "sh", extraArgs: []string{"-c"}},
	}
	for _, c := range custom {
		if c.Name != "" && c.Binary != "" {
			adapters = append(adapters, &genericCLIAdapter{
				displayName: c.Name,
				binary:      c.Binary,
				extraArgs:   c.Args,
			})
		}
	}
	return adapters
}

func DetectInstalledCLIs(adapters []CLIAdapter) []string {
	var found []string
	for _, a := range adapters {
		if _, ok := a.Detect(); ok {
			found = append(found, a.Name())
		}
	}
	return found
}

func FindAdapter(adapters []CLIAdapter, name string) CLIAdapter {
	for _, a := range adapters {
		if strings.EqualFold(a.Name(), name) {
			return a
		}
	}
	for _, a := range adapters {
		if _, ok := a.Detect(); ok {
			return a
		}
	}
	return nil
}
