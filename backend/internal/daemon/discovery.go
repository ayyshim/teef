package daemon

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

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

func isNonInteractiveCLI(a CLIAdapter) bool {
	switch adapterBinaryName(a) {
	case "claude", "agy", "antigravity", "gemini", "codex", "opencode":
		return true
	default:
		return false
	}
}

// claudeIsolationArgs keep agent CLIs out of Claude Code's cross-session messaging on this
// machine: a pod cannot list or message other pods or the Operator's own sessions, and no
// session can push messages into a pod. (Only --bare would also hide it from listings, but
// bare mode drops the Operator's login, so the session stays listed yet unreachable.)
var claudeIsolationArgs = []string{
	"--disallowedTools", "ListAgents", "SendMessage",
	"--settings", claudeRefuseInbound,
}

const claudeRefuseInbound = `{"crossSessionInbound":"refuse"}`

// claudePodEnv trims what every Claude Code pod pays for:
//   - 5-minute prompt cache: a pod's turns are seconds apart, so the default 1-hour writes
//     (2x input instead of 1.25x) buy nothing.
//   - no auto-memory: pods follow Teef's Shared Team Memory, not the Operator's own notes,
//     and must not write into them.
//   - compact at 300k: 1M-context models otherwise wait until ~967k, re-reading the whole
//     history on every turn.
var claudePodEnv = []string{
	"FORCE_PROMPT_CACHING_5M=1",
	"CLAUDE_CODE_DISABLE_AUTO_MEMORY=1",
	"CLAUDE_CODE_AUTO_COMPACT_WINDOW=300000",
}

func adapterBinaryName(a CLIAdapter) string {
	ga, ok := a.(*genericCLIAdapter)
	if !ok {
		return ""
	}
	return ga.binary
}

func supportsSessionResume(binName string) bool {
	switch binName {
	case "claude", "agy", "antigravity":
		return true
	default:
		return false
	}
}

type genericCLIAdapter struct {
	displayName string
	binary      string
	aliases     []string
	extraArgs   []string
}

func (a *genericCLIAdapter) Name() string { return a.displayName }

func (a *genericCLIAdapter) resolveBinary() (binName, binPath string, ok bool) {
	candidates := append([]string{a.binary}, a.aliases...)
	home, _ := os.UserHomeDir()
	fallbackDirs := []string{
		filepath.Join(home, ".local", "bin"),
		"/opt/homebrew/bin",
		"/usr/local/bin",
	}
	for _, name := range candidates {
		if name == "" {
			continue
		}
		if p, err := exec.LookPath(name); err == nil && p != "" {
			return name, p, true
		}
		for _, dir := range fallbackDirs {
			if dir == "" {
				continue
			}
			full := filepath.Join(dir, name)
			if info, err := os.Stat(full); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
				return name, full, true
			}
		}
	}
	return "", "", false
}

// versionProbeTimeout bounds `<cli> --version` so a binary that never exits (a GUI app, a
// login prompt) cannot block pairing, status or the hub handshake.
var versionProbeTimeout = 5 * time.Second

func (a *genericCLIAdapter) Detect() (string, bool) {
	_, path, ok := a.resolveBinary()
	if !ok {
		return "", false
	}
	ctx, cancel := context.WithTimeout(context.Background(), versionProbeTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "--version")
	// Children that inherit stdout would keep Output() waiting after the kill; stop waiting on them.
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		return "installed", true
	}
	ver := strings.TrimSpace(string(out))
	if idx := strings.IndexByte(ver, '\n'); idx != -1 {
		ver = ver[:idx]
	}
	return ver, true
}

func (a *genericCLIAdapter) BuildCommand(ctx context.Context, workDir string, job protocol.DispatchJobPayload) (*exec.Cmd, error) {
	binName, binPath, ok := a.resolveBinary()
	if !ok {
		return nil, fmt.Errorf("cli %q (%s) not found in PATH", a.displayName, a.binary)
	}
	var args []string
	var stdinPrompt string

	switch binName {
	case "claude":
		args = append(args,
			"-p",
			"--output-format", "stream-json",
			"--verbose",
			"--include-partial-messages",
			"--strict-mcp-config",
			"--no-chrome",
			// Pods follow Teef's skill checklists; Claude Code's skill listing is dead weight.
			"--disable-slash-commands",
		)
		args = append(args, claudeIsolationArgs...)
		if job.Model != "" {
			args = append(args, "--model", job.Model)
		}
		if eff := strings.TrimSpace(job.EffortLevel); eff != "" {
			args = append(args, "--effort", eff)
		}
		switch strings.ToLower(strings.TrimSpace(job.Autonomy)) {
		case "ask_all":
			args = append(args, "--permission-mode", "plan")
		default:
			// Both default (ask_risky) and full_auto allow non-interactive file edits & local shell commands
			// inside the sandboxed shared directory; important/irreversible decisions are guarded in the system prompt.
			args = append(args, "--permission-mode", "bypassPermissions")
		}
		if sid := strings.TrimSpace(job.SessionID); sid != "" {
			args = append(args, "--resume", sid)
		}
		// Resumed sessions keep the same system prompt: it carries the persona and rules, and
		// an unchanged prompt lets the cached transcript be reused instead of written again.
		sysPrompt := job.PinnedSystemPrompt
		if sysPrompt == "" {
			sysPrompt = AssembleSystemPrompt(job)
		}
		if sysPrompt != "" {
			args = append(args, "--append-system-prompt", sysPrompt)
		}
		stdinPrompt = AssembleTaskPrompt(job)

	case "agy", "antigravity":
		args = append(args, "--output-format", "stream-json")
		if job.Model != "" {
			args = append(args, "--model", job.Model)
		}
		if eff := strings.TrimSpace(job.EffortLevel); eff != "" {
			args = append(args, "--effort", eff)
		}
		switch strings.ToLower(strings.TrimSpace(job.Autonomy)) {
		case "ask_all":
			args = append(args, "--mode", "plan")
		default:
			// --dangerously-skip-permissions sets permission_mode=always-proceed without triggering unsupported --mode auto warnings.
			args = append(args, "--dangerously-skip-permissions")
		}
		if sid := strings.TrimSpace(job.SessionID); sid != "" {
			args = append(args, "--conversation", sid)
		}
		args = append(args, "-p", AssemblePrompt(job))

	case "gemini":
		if job.Model != "" {
			args = append(args, "--model", job.Model)
		}
		args = append(args, "-p", AssemblePrompt(job))

	case "codex":
		args = append(args, "exec")
		if job.Model != "" {
			args = append(args, "--model", job.Model)
		}
		if !strings.EqualFold(strings.TrimSpace(job.Autonomy), "ask_all") {
			args = append(args, "--full-auto")
		}
		args = append(args, AssemblePrompt(job))

	case "opencode":
		args = append(args, "run")
		if job.Model != "" {
			args = append(args, "--model", job.Model)
		}
		args = append(args, AssemblePrompt(job))

	default:
		args = append(args, a.extraArgs...)
		args = append(args, AssemblePrompt(job))
	}

	cmd := exec.CommandContext(ctx, binPath, args...)
	cmd.Dir = workDir
	if stdinPrompt != "" {
		cmd.Stdin = strings.NewReader(stdinPrompt)
	}
	cmd.Env = append(cmd.Environ(),
		"TEEF_JOB_ID="+job.JobID,
		"TEEF_EFFORT="+job.EffortLevel,
		"TEEF_MODEL="+job.Model,
		"TEEF_AGENT_NAME="+job.AgentName,
		"TEEF_AUTONOMY="+job.Autonomy,
	)
	if binName == "claude" {
		cmd.Env = append(cmd.Env, claudePodEnv...)
	}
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
		// Only agy: `antigravity` is the desktop app's launcher, which opens the IDE instead of running a prompt.
		&genericCLIAdapter{displayName: "Antigravity CLI", binary: "agy"},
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

// DetectInstalledModels probes installed CLIs that support model listing (e.g., `agy models`).
func DetectInstalledModels(ctx context.Context, adapters []CLIAdapter) map[string][]string {
	out := make(map[string][]string)
	for _, a := range adapters {
		ga, ok := a.(*genericCLIAdapter)
		if !ok {
			continue
		}
		binName, binPath, found := ga.resolveBinary()
		if !found {
			continue
		}
		if binName == "agy" {
			probeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			raw, err := exec.CommandContext(probeCtx, binPath, "models").Output()
			cancel()
			if err == nil {
				if models := parseAgyModelsOutput(string(raw)); len(models) > 0 {
					out[ga.displayName] = models
				}
			}
		}
	}
	return out
}

func parseAgyModelsOutput(raw string) []string {
	var models []string
	seen := make(map[string]bool)
	for _, line := range strings.Split(raw, "\n") {
		// Strip spinner prefixes separated by carriage returns
		if idx := strings.LastIndexByte(line, '\r'); idx != -1 {
			line = line[idx+1:]
		}
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) == 0 {
			continue
		}
		id := fields[0]
		if strings.HasPrefix(id, "Fetching") || strings.HasPrefix(id, "ERROR") || strings.HasPrefix(id, "Usage") {
			continue
		}
		if strings.Contains(id, "-") && !seen[id] {
			seen[id] = true
			models = append(models, id)
		}
	}
	return models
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
