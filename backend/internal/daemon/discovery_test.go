package daemon

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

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
}
