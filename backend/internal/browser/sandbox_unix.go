//go:build !windows

package browser

import "os"

// rootNeedsNoSandbox: Chromium refuses to start its sandbox as root (e.g. in containers).
func rootNeedsNoSandbox() bool { return os.Geteuid() == 0 }
