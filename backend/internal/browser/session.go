package browser

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/ayyshim/teef/backend/internal/protocol"
)

const (
	defaultIdleTimeout = 10 * time.Minute
	defaultHelpTimeout = 30 * time.Minute
	minFrameInterval   = 100 * time.Millisecond // live view is capped at ~10 fps
)

var ErrNoSession = errors.New("no browser session for this pod")

// Emitter delivers a device -> hub frame (FrameBrowserState or FrameBrowserFrame) for a pod.
type Emitter func(frameType, workspaceID, nodeID string, payload any)

// ManagerConfig wires a Manager to the browser it starts and the hub it reports to.
type ManagerConfig struct {
	NewDriver   DriverFactory // starts a browser for a session (installing Chromium on first use)
	Emit        Emitter
	IdleTimeout time.Duration // closes a session the agent stopped using (default 10m)
	HelpTimeout time.Duration // longest RequestHelp waits for the operator (default 30m)
}

// Manager owns one browser session per pod (keyed by the pod's node id). The browser starts
// on the first agent action, survives CLI relaunches, and closes when the job ends or idles.
type Manager struct {
	cfg      ManagerConfig
	mu       sync.Mutex
	sessions map[string]*session
}

func NewManager(cfg ManagerConfig) *Manager {
	if cfg.IdleTimeout <= 0 {
		cfg.IdleTimeout = defaultIdleTimeout
	}
	if cfg.HelpTimeout <= 0 {
		cfg.HelpTimeout = defaultHelpTimeout
	}
	if cfg.Emit == nil {
		cfg.Emit = func(string, string, string, any) {}
	}
	return &Manager{cfg: cfg, sessions: make(map[string]*session)}
}

type session struct {
	m           *Manager
	workspaceID string
	nodeID      string
	takeover    *takeover

	opMu sync.Mutex // serializes agent actions and browser start

	mu        sync.Mutex
	driver    Driver
	lifecycle string // starting | error | closed while not running; "" when the takeover state applies
	errMsg    string
	page      Page
	idle      *time.Timer
	lastFrame time.Time
	closed    bool
	done      chan struct{} // closed by Manager.Close
}

func (m *Manager) session(workspaceID, nodeID string, create bool) *session {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.sessions[nodeID]
	if s == nil && create {
		s = &session{m: m, workspaceID: workspaceID, nodeID: nodeID, done: make(chan struct{})}
		s.takeover = newTakeover(func(string, string) { s.emitState() })
		m.sessions[nodeID] = s
	}
	return s
}

// status reports the session in protocol form.
func (s *session) status() protocol.BrowserStatus {
	state, reason := s.takeover.Snapshot()
	s.mu.Lock()
	defer s.mu.Unlock()
	st := protocol.BrowserStatus{
		SessionID:   s.nodeID,
		WorkspaceID: s.workspaceID,
		NodeID:      s.nodeID,
		State:       state,
		Reason:      reason,
		URL:         s.page.URL,
		Title:       s.page.Title,
		Watching:    s.driver != nil,
		UpdatedAt:   time.Now().UTC(),
	}
	if s.lifecycle != "" {
		st.State = s.lifecycle
		st.Error = s.errMsg
	}
	return st
}

func (s *session) emitState() {
	s.m.cfg.Emit(protocol.FrameBrowserState, s.workspaceID, s.nodeID, s.status())
}

func (s *session) setLifecycle(state, errMsg string) {
	s.mu.Lock()
	s.lifecycle, s.errMsg = state, errMsg
	s.mu.Unlock()
	s.emitState()
}

func (s *session) touch() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	if s.idle != nil {
		s.idle.Stop()
	}
	s.idle = time.AfterFunc(s.m.cfg.IdleTimeout, s.onIdle)
}

// onIdle closes a session the agent stopped using, unless the operator is involved.
func (s *session) onIdle() {
	if s.takeover.State() != protocol.BrowserStateAgent {
		s.touch()
		return
	}
	s.m.Close(s.nodeID)
}

// ensureDriver starts the browser (or restarts it after a crash). Call with opMu held.
func (s *session) ensureDriver(ctx context.Context) (Driver, error) {
	s.mu.Lock()
	d := s.driver
	s.mu.Unlock()
	if d != nil && d.Alive() {
		return d, nil
	}
	if d != nil {
		d.Close()
	}
	s.setLifecycle(protocol.BrowserStateStarting, "")
	d, err := s.m.cfg.NewDriver(ctx, s.nodeID)
	if err != nil {
		s.setLifecycle(protocol.BrowserStateError, err.Error())
		return nil, fmt.Errorf("start browser: %w", err)
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		d.Close()
		return nil, ErrNoSession
	}
	s.driver = d
	s.lifecycle, s.errMsg = "", ""
	s.mu.Unlock()
	if err := d.StartScreencast(s.onFrame, func() { s.refreshPage(context.Background(), d) }); err != nil {
		// The page still works without a live view.
		s.mu.Lock()
		s.errMsg = "live view unavailable: " + err.Error()
		s.mu.Unlock()
	}
	s.emitState()
	return d, nil
}

func (s *session) onFrame(f protocol.BrowserFramePayload) {
	s.mu.Lock()
	now := time.Now()
	if s.closed || now.Sub(s.lastFrame) < minFrameInterval {
		s.mu.Unlock()
		return
	}
	s.lastFrame = now
	s.mu.Unlock()
	f.SessionID = s.nodeID
	s.m.cfg.Emit(protocol.FrameBrowserFrame, s.workspaceID, s.nodeID, f)
}

// refreshPage records the tab's location after an action and reports it when it changed.
func (s *session) refreshPage(ctx context.Context, d Driver) Page {
	p, err := d.Page(ctx)
	if err != nil {
		s.mu.Lock()
		p = s.page
		s.mu.Unlock()
		return p
	}
	s.mu.Lock()
	changed := p != s.page
	s.page = p
	s.mu.Unlock()
	if changed {
		s.emitState()
	}
	return p
}

// AgentDo runs an agent action on the pod's browser, starting it if needed. It fails with
// ErrAgentBlocked while the operator has been asked to act or is in control.
func (m *Manager) AgentDo(ctx context.Context, workspaceID, nodeID string, fn func(Driver) error) (Page, error) {
	s := m.session(workspaceID, nodeID, true)
	if err := s.takeover.AgentAllowed(); err != nil {
		return Page{}, err
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	d, err := s.ensureDriver(ctx)
	if err != nil {
		return Page{}, err
	}
	s.touch()
	opErr := fn(d)
	if errors.Is(opErr, errBrowserGone) {
		opErr = errors.New("the browser crashed; it restarts on your next browser action, so open the page again")
	}
	return s.refreshPage(ctx, d), opErr
}

// RequestHelp asks the operator to act in the pod's browser and blocks until they hand
// control back (or the help timeout passes). The reason is shown to the operator.
func (m *Manager) RequestHelp(ctx context.Context, workspaceID, nodeID, reason string) (Page, error) {
	s := m.session(workspaceID, nodeID, false)
	if s == nil || s.currentDriver() == nil {
		return Page{}, errors.New("open the page that needs a human first (navigate), then request help")
	}
	if err := s.takeover.RequestHelp(reason); err != nil {
		return Page{}, err
	}
	waitCtx, cancel := context.WithTimeout(ctx, m.cfg.HelpTimeout)
	defer cancel()
	go func() {
		select {
		case <-s.done:
			cancel()
		case <-waitCtx.Done():
		}
	}()
	if err := s.takeover.WaitAgent(waitCtx); err != nil {
		s.takeover.CancelHelp()
		select {
		case <-s.done:
			return Page{}, errors.New("the browser session was closed")
		default:
		}
		if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
			return Page{}, fmt.Errorf("the operator did not take over within %s; continue without it or ask again later", m.cfg.HelpTimeout)
		}
		return Page{}, err
	}
	s.touch()
	if d := s.currentDriver(); d != nil {
		return s.refreshPage(ctx, d), nil
	}
	return Page{}, nil
}

func (s *session) currentDriver() Driver {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.driver == nil || !s.driver.Alive() {
		return nil
	}
	return s.driver
}

// Status reports a pod's session.
func (m *Manager) Status(nodeID string) (protocol.BrowserStatus, error) {
	s := m.session("", nodeID, false)
	if s == nil {
		return protocol.BrowserStatus{}, ErrNoSession
	}
	return s.status(), nil
}

// Control applies an operator action from the hub: status | takeover | handback.
func (m *Manager) Control(nodeID, action string) (protocol.BrowserStatus, error) {
	s := m.session("", nodeID, false)
	if s == nil {
		return protocol.BrowserStatus{}, ErrNoSession
	}
	var err error
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "status", "watch", "unwatch":
	case "takeover":
		if s.currentDriver() == nil {
			return s.status(), errors.New("the browser is not running")
		}
		err = s.takeover.Takeover()
	case "handback":
		err = s.takeover.Handback()
	default:
		err = fmt.Errorf("unknown browser action %q", action)
	}
	s.touch()
	return s.status(), err
}

// Input relays one operator input event; it is refused unless the operator is in control.
func (m *Manager) Input(ctx context.Context, nodeID string, ev protocol.BrowserInput) error {
	s := m.session("", nodeID, false)
	if s == nil {
		return ErrNoSession
	}
	if err := s.takeover.OperatorAllowed(); err != nil {
		return err
	}
	d := s.currentDriver()
	if d == nil {
		return errors.New("the browser is not running")
	}
	s.touch()
	return d.Input(ctx, ev)
}

// Close shuts a pod's browser and reports the session closed.
func (m *Manager) Close(nodeID string) {
	m.mu.Lock()
	s := m.sessions[nodeID]
	delete(m.sessions, nodeID)
	m.mu.Unlock()
	if s == nil {
		return
	}
	s.mu.Lock()
	s.closed = true
	close(s.done)
	d := s.driver
	s.driver = nil
	if s.idle != nil {
		s.idle.Stop()
	}
	s.lifecycle, s.errMsg = protocol.BrowserStateClosed, ""
	s.mu.Unlock()
	if d != nil {
		_ = d.StopScreencast()
		d.Close()
	}
	s.emitState()
}

// ReportAll re-emits every open session's state (after the device reconnects to the hub).
func (m *Manager) ReportAll() {
	m.mu.Lock()
	sessions := make([]*session, 0, len(m.sessions))
	for _, s := range m.sessions {
		sessions = append(sessions, s)
	}
	m.mu.Unlock()
	for _, s := range sessions {
		s.emitState()
	}
}

// CloseAll shuts every session (daemon shutdown).
func (m *Manager) CloseAll() {
	m.mu.Lock()
	ids := make([]string, 0, len(m.sessions))
	for id := range m.sessions {
		ids = append(ids, id)
	}
	m.mu.Unlock()
	for _, id := range ids {
		m.Close(id)
	}
}
