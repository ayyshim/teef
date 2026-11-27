package proc

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// DefaultPaths returns standard ~/.teef/<name>.pid and ~/.teef/<name>.log paths.
func DefaultPaths(name string) (pidFile, logFile string) {
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, ".teef")
	return filepath.Join(dir, name+".pid"), filepath.Join(dir, name+".log")
}

// ReadPID returns the stored PID if present.
func ReadPID(pidFile string) (int, error) {
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(raw)))
}

// WritePID writes the current process PID into pidFile.
func WritePID(pidFile string) error {
	if err := os.MkdirAll(filepath.Dir(pidFile), 0o700); err != nil {
		return err
	}
	return os.WriteFile(pidFile, []byte(strconv.Itoa(os.Getpid())+"\n"), 0o600)
}

// RemovePID cleans up pidFile if it matches the current PID (or unconditionally if force).
func RemovePID(pidFile string) {
	if pid, err := ReadPID(pidFile); err == nil && pid == os.Getpid() {
		_ = os.Remove(pidFile)
	}
}

// IsRunning checks whether the PID recorded in pidFile is alive.
func IsRunning(pidFile string) (int, bool) {
	pid, err := ReadPID(pidFile)
	if err != nil || pid <= 0 {
		return 0, false
	}
	if !processAlive(pid) {
		_ = os.Remove(pidFile)
		return 0, false
	}
	return pid, true
}

// SpawnDetached launches the current executable in a detached background session with logs redirected to logFile.
func SpawnDetached(pidFile, logFile string, args []string) (int, error) {
	if pid, running := IsRunning(pidFile); running {
		return pid, fmt.Errorf("already running (pid=%d)", pid)
	}
	exe, err := os.Executable()
	if err != nil {
		return 0, fmt.Errorf("resolve executable: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(logFile), 0o700); err != nil {
		return 0, err
	}
	logOut, err := os.OpenFile(logFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return 0, fmt.Errorf("open log file: %w", err)
	}
	defer logOut.Close()

	cmd := exec.Command(exe, args...)
	cmd.Stdout = logOut
	cmd.Stderr = logOut
	cmd.Stdin = nil
	applyDetach(cmd)

	if err := cmd.Start(); err != nil {
		return 0, fmt.Errorf("spawn detached process: %w", err)
	}
	pid := cmd.Process.Pid
	if err := os.MkdirAll(filepath.Dir(pidFile), 0o700); err != nil {
		return pid, err
	}
	_ = os.WriteFile(pidFile, []byte(strconv.Itoa(pid)+"\n"), 0o600)
	_ = cmd.Process.Release()
	return pid, nil
}

// Stop sends SIGTERM to the detached process, waits up to 5s, and cleans up pidFile.
func Stop(pidFile string) (int, error) {
	pid, running := IsRunning(pidFile)
	if !running {
		return 0, fmt.Errorf("not running")
	}
	if err := sendTerm(pid); err != nil {
		return pid, err
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if !processAlive(pid) {
			_ = os.Remove(pidFile)
			return pid, nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	_ = sendKill(pid)
	_ = os.Remove(pidFile)
	return pid, nil
}

// TailLogs returns the last n lines from logFile.
func TailLogs(logFile string, n int) (string, error) {
	raw, err := os.ReadFile(logFile)
	if err != nil {
		return "", err
	}
	lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	if n > 0 && len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n"), nil
}
