package browser

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

// Runtime is what teefd runs: the Chromium installer, the per-pod session manager and the
// MCP server that gives agent CLIs their browser tools.
type Runtime struct {
	Manager *Manager
	MCP     *MCPServer
}

// NewRuntime caches Chromium and per-session profiles under dataDir (e.g. ~/.teef/browser).
// TEEF_CHROMIUM_PATH points it at an existing Chromium instead of downloading one.
func NewRuntime(dataDir string, emit Emitter) *Runtime {
	inst := &Installer{Dir: filepath.Join(dataDir, "chromium"), ExecPath: strings.TrimSpace(os.Getenv("TEEF_CHROMIUM_PATH"))}
	profiles := filepath.Join(dataDir, "profiles")
	mgr := NewManager(ManagerConfig{
		Emit: emit,
		NewDriver: func(ctx context.Context, sessionID string) (Driver, error) {
			bin, err := inst.Ensure(ctx)
			if err != nil {
				return nil, err
			}
			return NewChromeDriver(ctx, bin, filepath.Join(profiles, profileName(sessionID)))
		},
	})
	return &Runtime{Manager: mgr, MCP: NewMCPServer(mgr)}
}

// profileName keeps a session id safe to use as a directory name.
func profileName(id string) string {
	return strings.Map(func(r rune) rune {
		if r == '-' || r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			return r
		}
		return '_'
	}, id)
}

func (r *Runtime) Close() {
	r.MCP.Close()
	r.Manager.CloseAll()
}
