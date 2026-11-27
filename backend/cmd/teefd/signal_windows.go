//go:build windows

package main

import "context"

func notifyRunningDaemon(_ string) {}

func watchReloadSignal(_ context.Context, _ func()) {}
