package daemon

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/ayyshim/teef/backend/internal/protocol"
)

func TestAntigravityCLIDetectsAgyAndBuildsModelArgs(t *testing.T) {
	tmpBin := t.TempDir()
	agyPath := filepath.Join(tmpBin, "agy")
	if err := os.WriteFile(agyPath, []byte("#!/bin/sh\necho agy-test\n"), 0o755); err != nil {
		t.Fatalf("write fake agy: %v", err)
	}
	t.Setenv("PATH", tmpBin)

	adapters := BuiltinAdapters(nil)
	detected := DetectInstalledCLIs(adapters)
	if !slices.Contains(detected, "Antigravity CLI") {
		t.Fatalf("expected Antigravity CLI to be detected via agy, got %v", detected)
	}

	adapter := FindAdapter(adapters, "Antigravity CLI")
	if adapter == nil {
		t.Fatalf("FindAdapter returned nil")
	}
	cmd, err := adapter.BuildCommand(context.Background(), tmpBin, protocol.DispatchJobPayload{
		JobID:       "job-1",
		Title:       "Test task",
		CliRuntime:  "Antigravity CLI",
		Model:       "gemini-2.5-pro",
		EffortLevel: "high",
	})
	if err != nil {
		t.Fatalf("BuildCommand: %v", err)
	}
	if cmd.Path != agyPath {
		t.Fatalf("expected cmd.Path=%q, got %q", agyPath, cmd.Path)
	}
	if !slices.Contains(cmd.Args, "--model") || !slices.Contains(cmd.Args, "gemini-2.5-pro") {
		t.Fatalf("expected --model gemini-2.5-pro in args, got %v", cmd.Args)
	}
	if !slices.Contains(cmd.Args, "--effort") || !slices.Contains(cmd.Args, "high") {
		t.Fatalf("expected --effort high in args, got %v", cmd.Args)
	}
	if !slices.Contains(cmd.Args, "-p") {
		t.Fatalf("expected -p in args, got %v", cmd.Args)
	}
	if !slices.Contains(cmd.Args, "--dangerously-skip-permissions") {
		t.Fatalf("expected autonomous non-interactive execution flag for agy, got %v", cmd.Args)
	}
	if slices.Contains(cmd.Args, "auto") {
		t.Fatalf("did not expect unsupported --mode auto flag for agy, got %v", cmd.Args)
	}
}

func TestParseAgyModelsOutput(t *testing.T) {
	sample := "\r⠋ Fetching available models...\rgemini-4-neon-high             Gemini 4 Neon (High)\nclaude-sonnet-5-5-high         Claude Sonnet 5.5 (High)\ngpt-oss-120b-medium            GPT-OSS 120B (Medium)\n"
	got := parseAgyModelsOutput(sample)
	want := []string{"gemini-4-neon-high", "claude-sonnet-5-5-high", "gpt-oss-120b-medium"}
	if !slices.Equal(got, want) {
		t.Fatalf("parseAgyModelsOutput = %v, want %v", got, want)
	}
}

func TestAntigravityDesktopLauncherIsNotDetectedAsCLI(t *testing.T) {
	tmpBin := t.TempDir()
	marker := filepath.Join(tmpBin, "launched")
	// The desktop app's `antigravity` launcher opens the IDE; detection must never run it.
	script := "#!/bin/sh\ntouch " + marker + "\n"
	if err := os.WriteFile(filepath.Join(tmpBin, "antigravity"), []byte(script), 0o755); err != nil {
		t.Fatalf("write fake antigravity: %v", err)
	}
	t.Setenv("PATH", tmpBin)
	t.Setenv("HOME", t.TempDir())

	adapters := BuiltinAdapters(nil)
	if detected := DetectInstalledCLIs(adapters); slices.Contains(detected, "Antigravity CLI") {
		t.Fatalf("expected the antigravity desktop launcher not to count as Antigravity CLI, got %v", detected)
	}
	for _, cand := range resolveOrchestratorCandidates(adapters, "Antigravity CLI") {
		if cand.displayName == "Antigravity CLI" {
			t.Fatalf("expected no Antigravity CLI orchestrator candidate, got %+v", cand)
		}
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatalf("detection launched the antigravity desktop app")
	}
}

func TestDetectGivesUpOnVersionProbeThatNeverExits(t *testing.T) {
	sleepBin, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip("sleep not available")
	}
	tmpBin := t.TempDir()
	// Like a GUI app: never exits, and a child keeps stdout open after the parent is killed.
	script := "#!/bin/sh\n" + sleepBin + " 10 &\n" + sleepBin + " 10\n"
	if err := os.WriteFile(filepath.Join(tmpBin, "hangcli"), []byte(script), 0o755); err != nil {
		t.Fatalf("write fake hanging cli: %v", err)
	}
	t.Setenv("PATH", tmpBin)
	t.Setenv("HOME", t.TempDir())

	prev := versionProbeTimeout
	versionProbeTimeout = 200 * time.Millisecond
	t.Cleanup(func() { versionProbeTimeout = prev })

	adapter := &genericCLIAdapter{displayName: "Hang CLI", binary: "hangcli"}
	start := time.Now()
	ver, ok := adapter.Detect()
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("Detect blocked for %s on a version probe that never exits", elapsed)
	}
	if !ok || ver != "installed" {
		t.Fatalf("expected the cli to still be detected as installed, got ver=%q ok=%v", ver, ok)
	}
}
