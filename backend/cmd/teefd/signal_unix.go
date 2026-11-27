//go:build !windows

package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/ayyshim/teef/backend/internal/proc"
)

func notifyRunningDaemon(cfgPath string) {
	pidFile, _ := daemonProcPaths(cfgPath)
	if pid, running := proc.IsRunning(pidFile); running {
		if p, err := os.FindProcess(pid); err == nil {
			_ = p.Signal(syscall.SIGHUP)
		}
	}
}

func watchReloadSignal(ctx context.Context, onReload func()) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGHUP)
	go func() {
		defer signal.Stop(ch)
		for {
			select {
			case <-ctx.Done():
				return
			case <-ch:
				onReload()
			}
		}
	}()
}
