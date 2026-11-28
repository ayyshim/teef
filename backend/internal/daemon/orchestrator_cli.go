package daemon

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/ayyshim/teef/backend/internal/protocol"
)

// orchestratorCLICandidate pairs an installed adapter with its resolved binary.
type orchestratorCLICandidate struct {
	displayName string
	binName     string
	binPath     string
}

// RunOrchestratorPrompt runs a single-shot pure-reasoning Orchestrator prompt via a local installed AI CLI.
// It tries the requested CLI first (if specified), or picks the smartest installed AI CLI with automatic failover.
func RunOrchestratorPrompt(ctx context.Context, adapters []CLIAdapter, req protocol.OrchestratorAskReqPayload) protocol.OrchestratorAskResPayload {
	candidates := resolveOrchestratorCandidates(adapters, req.CliRuntime)
	if len(candidates) == 0 {
		return protocol.OrchestratorAskResPayload{
			Error: "no AI CLI installed on this device (install claude, agy, gemini, codex, or opencode)",
		}
	}

	var errs []string
	for _, cand := range candidates {
		model := strings.TrimSpace(req.Model)
		if req.CliRuntime != "" && !strings.EqualFold(req.CliRuntime, "auto") && !strings.EqualFold(req.CliRuntime, cand.displayName) {
			// When failing over to a secondary CLI, drop the primary CLI's model override
			model = ""
		}
		effort := strings.TrimSpace(req.EffortLevel)
		if effort == "" {
			// Default to low effort for ultra-snappy (~4-8s) Orchestrator JSON routing & planning while keeping full Opus intelligence.
			effort = "low"
		}

		callCtx, cancel := context.WithTimeout(ctx, 75*time.Second)
		out, usedModel, err := execOrchestratorCLI(callCtx, cand, model, effort, req.SystemPrompt, req.UserPrompt)
		cancel()
		if err == nil && strings.TrimSpace(out) != "" {
			return protocol.OrchestratorAskResPayload{
				Response:   strings.TrimSpace(out),
				CliRuntime: cand.displayName,
				Model:      usedModel,
			}
		}
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", cand.displayName, err))
		} else {
			errs = append(errs, fmt.Sprintf("%s: empty response", cand.displayName))
		}
	}

	return protocol.OrchestratorAskResPayload{
		Error: strings.Join(errs, "; "),
	}
}

func resolveOrchestratorCandidates(adapters []CLIAdapter, preferred string) []orchestratorCLICandidate {
	// Preference order for pure-reasoning Orchestrator calls (skip QA Runner / sh!)
	priority := []string{"Claude Code", "Antigravity CLI", "Gemini CLI", "Codex CLI", "OpenCode"}
	if p := strings.TrimSpace(preferred); p != "" && !strings.EqualFold(p, "auto") {
		reordered := []string{p}
		for _, name := range priority {
			if !strings.EqualFold(name, p) {
				reordered = append(reordered, name)
			}
		}
		priority = reordered
	}

	var out []orchestratorCLICandidate
	seen := make(map[string]bool)
	for _, want := range priority {
		for _, a := range adapters {
			ga, ok := a.(*genericCLIAdapter)
			if !ok || !strings.EqualFold(ga.displayName, want) || seen[ga.displayName] {
				continue
			}
			binName, binPath, found := ga.resolveBinary()
			if !found || binName == "sh" {
				continue
			}
			seen[ga.displayName] = true
			out = append(out, orchestratorCLICandidate{
				displayName: ga.displayName,
				binName:     binName,
				binPath:     binPath,
			})
		}
	}
	return out
}

func execOrchestratorCLI(
	ctx context.Context,
	cand orchestratorCLICandidate,
	model, effort, systemPrompt, userPrompt string,
) (string, string, error) {
	var args []string
	var stdinData string
	usedModel := model

	combinedPrompt := strings.TrimSpace(systemPrompt) + "\n\n---\n\n" + strings.TrimSpace(userPrompt)

	switch cand.binName {
	case "claude":
		if usedModel == "" {
			usedModel = "opus"
		}
		args = append(args,
			"-p",
			"--output-format", "text",
			"--no-session-persistence",
			"--strict-mcp-config",
			"--disable-slash-commands",
			"--no-chrome",
			"--tools", "",
			"--model", usedModel,
		)
		if effort != "" {
			if effort == "xhigh" {
				effort = "max"
			}
			args = append(args, "--effort", effort)
		}
		if strings.TrimSpace(systemPrompt) != "" {
			args = append(args, "--system-prompt", systemPrompt)
			stdinData = userPrompt
		} else {
			stdinData = combinedPrompt
		}

	case "agy", "antigravity":
		if usedModel == "" {
			usedModel = "gemini-4-neon-high"
		}
		args = append(args,
			"-p", combinedPrompt,
			"--output-format", "text",
			"--disable-slash-commands",
			"--model", usedModel,
		)
		if effort != "" {
			args = append(args, "--effort", effort)
		}

	case "gemini":
		if usedModel == "" {
			usedModel = "pro"
		}
		args = append(args, "--model", usedModel, "-p", combinedPrompt)

	case "codex":
		args = append(args, "exec")
		if usedModel != "" {
			args = append(args, "--model", usedModel)
		}
		args = append(args, combinedPrompt)

	case "opencode":
		args = append(args, "run")
		if usedModel != "" {
			args = append(args, "--model", usedModel)
		}
		args = append(args, combinedPrompt)

	default:
		args = append(args, combinedPrompt)
	}

	cmd := exec.CommandContext(ctx, cand.binPath, args...)
	cmd.Dir = os.TempDir()
	if stdinData != "" {
		cmd.Stdin = strings.NewReader(stdinData)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		errMsg := strings.TrimSpace(stderr.String())
		if errMsg == "" {
			errMsg = strings.TrimSpace(stdout.String())
		}
		if len(errMsg) > 280 {
			errMsg = errMsg[:280] + "..."
		}
		if errMsg != "" {
			return "", usedModel, fmt.Errorf("%v (%s)", err, errMsg)
		}
		return "", usedModel, err
	}
	return cleanCLIOutput(stdout.String()), usedModel, nil
}

func cleanCLIOutput(raw string) string {
	// Strip terminal spinner carriage-return prefixes if any CLI emits them.
	lines := strings.Split(raw, "\n")
	cleaned := make([]string, 0, len(lines))
	for _, l := range lines {
		if idx := strings.LastIndexByte(l, '\r'); idx != -1 {
			l = l[idx+1:]
		}
		cleaned = append(cleaned, l)
	}
	return strings.TrimSpace(strings.Join(cleaned, "\n"))
}
