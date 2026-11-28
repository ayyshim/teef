package browser

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ayyshim/teef/backend/internal/protocol"
)

// Runtime is what teefd runs: the Chromium installer, the per-pod session manager and the
// MCP server that gives agent CLIs their browser tools.
type Runtime struct {
	Manager *Manager
	MCP     *MCPServer

	statusPath string
	mu         sync.Mutex
	sessions   map[string]SessionInfo // podId -> latest state
}

// SessionInfo is one open session as recorded in sessions.json for `teefd browser status`.
type SessionInfo struct {
	PodID       string    `json:"podId"`
	WorkspaceID string    `json:"workspaceId"`
	State       string    `json:"state"`
	URL         string    `json:"url,omitempty"`
	Title       string    `json:"title,omitempty"`
	Reason      string    `json:"reason,omitempty"`
	Error       string    `json:"error,omitempty"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// NewInstaller returns the installer for a browser data dir (e.g. ~/.teef/browser).
// TEEF_CHROMIUM_PATH points it at an existing Chromium instead of downloading one.
func NewInstaller(dataDir string) *Installer {
	return &Installer{Dir: filepath.Join(dataDir, "chromium"), ExecPath: strings.TrimSpace(os.Getenv("TEEF_CHROMIUM_PATH"))}
}

func sessionsPath(dataDir string) string { return filepath.Join(dataDir, "sessions.json") }

// NewRuntime caches Chromium and per-session profiles under dataDir, and logs to the
// daemon log when Chromium downloads and when a pod's browser starts or fails.
func NewRuntime(dataDir string, emit Emitter) *Runtime {
	inst := NewInstaller(dataDir)
	inst.Logf = func(format string, args ...any) { log.Printf("[teefd] browser: "+format, args...) }
	profiles := filepath.Join(dataDir, "profiles")
	r := &Runtime{statusPath: sessionsPath(dataDir), sessions: make(map[string]SessionInfo)}
	r.writeStatus() // clears sessions left by a daemon that did not stop cleanly
	mgr := NewManager(ManagerConfig{
		Emit: func(frameType, workspaceID, nodeID string, payload any) {
			if st, ok := payload.(protocol.BrowserStatus); ok && frameType == protocol.FrameBrowserState {
				r.record(st)
			}
			if emit != nil {
				emit(frameType, workspaceID, nodeID, payload)
			}
		},
		NewDriver: func(ctx context.Context, sessionID string) (Driver, error) {
			bin, err := inst.Ensure(ctx)
			if err != nil {
				log.Printf("[teefd] browser: Chromium unavailable for pod %s: %v", sessionID, err)
				return nil, err
			}
			d, err := NewChromeDriver(ctx, bin, filepath.Join(profiles, profileName(sessionID)))
			if err != nil {
				log.Printf("[teefd] browser: could not start Chromium for pod %s: %v", sessionID, err)
				return nil, err
			}
			log.Printf("[teefd] browser: started Chromium for pod %s", sessionID)
			return d, nil
		},
	})
	r.Manager = mgr
	r.MCP = NewMCPServer(mgr)
	return r
}

// record keeps sessions.json in step with session states.
func (r *Runtime) record(st protocol.BrowserStatus) {
	r.mu.Lock()
	if st.State == protocol.BrowserStateClosed {
		delete(r.sessions, st.NodeID)
	} else {
		r.sessions[st.NodeID] = SessionInfo{
			PodID: st.NodeID, WorkspaceID: st.WorkspaceID, State: st.State, URL: st.URL,
			Title: st.Title, Reason: st.Reason, Error: st.Error, UpdatedAt: st.UpdatedAt,
		}
	}
	r.mu.Unlock()
	r.writeStatus()
}

func (r *Runtime) writeStatus() {
	r.mu.Lock()
	list := make([]SessionInfo, 0, len(r.sessions))
	for _, s := range r.sessions {
		list = append(list, s)
	}
	r.mu.Unlock()
	sort.Slice(list, func(i, j int) bool { return list[i].PodID < list[j].PodID })
	raw, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(r.statusPath), 0o700); err != nil {
		return
	}
	tmp := r.statusPath + ".tmp"
	if os.WriteFile(tmp, raw, 0o600) == nil {
		_ = os.Rename(tmp, r.statusPath)
	}
}

// ReadSessions returns the sessions a running teefd recorded under dataDir.
func ReadSessions(dataDir string) ([]SessionInfo, error) {
	raw, err := os.ReadFile(sessionsPath(dataDir))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var list []SessionInfo
	err = json.Unmarshal(raw, &list)
	return list, err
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
