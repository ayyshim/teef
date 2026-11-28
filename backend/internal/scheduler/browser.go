package scheduler

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/protocol"
)

// The hub relays each pod's managed browser between teefd and the web app. teefd speaks the
// device protocol (protocol.BrowserStatus, CDP-style input); the web app speaks the shapes
// below. This file translates between the two.

var (
	ErrBrowserNotFound = errors.New("no browser session for this pod")
	ErrBrowserOffline  = errors.New("the device running this browser is offline")
)

const browserWaitingPrefix = "Browser needs you: "

// WebBrowserSession is a pod's browser session as the web app expects it.
type WebBrowserSession struct {
	PodID          string `json:"podId"`
	State          string `json:"state"` // starting | agent_active | awaiting_operator | operator_active | closed | error
	URL            string `json:"url"`
	Title          string `json:"title,omitempty"`
	Reason         string `json:"reason,omitempty"`
	Error          string `json:"error,omitempty"`
	ViewportWidth  int    `json:"viewportWidth"`
	ViewportHeight int    `json:"viewportHeight"`
	UpdatedAt      string `json:"updatedAt,omitempty"`
}

// WebBrowserFrame is one live view frame for the web app.
type WebBrowserFrame struct {
	PodID  string `json:"podId"`
	Data   string `json:"data"`
	Mime   string `json:"mime"`
	Width  int    `json:"width,omitempty"`
	Height int    `json:"height,omitempty"`
}

// WebBrowserInput is one operator input event from the web app.
type WebBrowserInput struct {
	Kind   string  `json:"kind"`   // mouse | scroll | key
	Action string  `json:"action"` // mouse: move | down | up; key: down | up
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Button string  `json:"button,omitempty"`
	DeltaX float64 `json:"deltaX"`
	DeltaY float64 `json:"deltaY"`
	Key    string  `json:"key,omitempty"`
	Code   string  `json:"code,omitempty"`
	Text   string  `json:"text,omitempty"`
	Shift  bool    `json:"shift,omitempty"`
	Ctrl   bool    `json:"ctrl,omitempty"`
	Alt    bool    `json:"alt,omitempty"`
	Meta   bool    `json:"meta,omitempty"`
}

type browserSession struct {
	deviceID      string
	status        protocol.BrowserStatus
	width, height int // from the latest frame
}

type browserRelay struct {
	mu       sync.Mutex
	sessions map[string]map[string]*browserSession // workspaceID -> nodeID
}

func (s *browserSession) web() WebBrowserSession {
	state := s.status.State
	switch state {
	case protocol.BrowserStateAgent:
		state = "agent_active"
	case protocol.BrowserStateOperator:
		state = "operator_active"
	}
	w, h := s.width, s.height
	if w <= 0 || h <= 0 {
		w, h = 1280, 800
	}
	out := WebBrowserSession{
		PodID: s.status.NodeID, State: state, URL: s.status.URL, Title: s.status.Title,
		Reason: s.status.Reason, Error: s.status.Error, ViewportWidth: w, ViewportHeight: h,
	}
	if !s.status.UpdatedAt.IsZero() {
		out.UpdatedAt = s.status.UpdatedAt.UTC().Format(time.RFC3339)
	}
	return out
}

// put records a status and returns the previous state ("" if new). Closed sessions are dropped.
func (r *browserRelay) put(deviceID, wsID, nodeID string, st protocol.BrowserStatus) (prev string, cur *browserSession) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.sessions == nil {
		r.sessions = make(map[string]map[string]*browserSession)
	}
	ws := r.sessions[wsID]
	if ws == nil {
		ws = make(map[string]*browserSession)
		r.sessions[wsID] = ws
	}
	sess := ws[nodeID]
	if sess != nil {
		prev = sess.status.State
	} else {
		sess = &browserSession{}
	}
	st.WorkspaceID, st.NodeID = wsID, nodeID
	sess.deviceID, sess.status = deviceID, st
	if st.State == protocol.BrowserStateClosed {
		delete(ws, nodeID)
	} else {
		ws[nodeID] = sess
	}
	cp := *sess
	return prev, &cp
}

func (r *browserRelay) get(wsID, nodeID string) (browserSession, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if s := r.sessions[wsID][nodeID]; s != nil {
		return *s, true
	}
	return browserSession{}, false
}

func (r *browserRelay) setFrameSize(wsID, nodeID string, w, h int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if s := r.sessions[wsID][nodeID]; s != nil && w > 0 && h > 0 {
		s.width, s.height = w, h
	}
}

func (s *Scheduler) onBrowserState(deviceID, wsID, nodeID string, st protocol.BrowserStatus) {
	if wsID == "" || nodeID == "" {
		return
	}
	// Only pods on the board may own a session; a closing one is always passed through.
	if st.State != protocol.BrowserStateClosed && !s.store.HasPod(wsID, nodeID) {
		return
	}
	prev, cur := s.browser.put(deviceID, wsID, nodeID, st)
	s.hub.Broadcast(wsID, protocol.EventBrowserSession, cur.web())
	waiting := st.State == protocol.BrowserStateAwaitingOperator
	if waiting != (prev == protocol.BrowserStateAwaitingOperator) {
		s.setBrowserWaiting(wsID, nodeID, waiting, st.Reason)
	}
}

// setBrowserWaiting shows on the pod that its browser needs the operator.
func (s *Scheduler) setBrowserWaiting(wsID, nodeID string, waiting bool, reason string) {
	updated, err := s.store.MutateBoard(wsID, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
		for i := range b.Nodes {
			n := &b.Nodes[i]
			if n.ID != nodeID || n.Type != "agent" {
				continue
			}
			if waiting {
				n.WaitingOn = browserWaitingPrefix + strings.TrimSpace(reason)
			} else if strings.HasPrefix(n.WaitingOn, browserWaitingPrefix) {
				n.WaitingOn = ""
			}
			return nil
		}
		return errors.New("pod not found")
	})
	if err == nil {
		s.hub.Broadcast(wsID, protocol.EventNodeUpsert, updated)
	}
}

func (s *Scheduler) onBrowserFrame(wsID, nodeID string, f protocol.BrowserFramePayload) {
	if wsID == "" || nodeID == "" || f.Data == "" {
		return
	}
	if _, ok := s.browser.get(wsID, nodeID); !ok {
		return
	}
	s.browser.setFrameSize(wsID, nodeID, f.Width, f.Height)
	s.hub.Broadcast(wsID, protocol.EventBrowserFrame, WebBrowserFrame{
		PodID: nodeID, Data: f.Data, Mime: "image/jpeg", Width: f.Width, Height: f.Height,
	})
}

// browserHoldsPod reports whether a pod is waiting on the operator in its browser, so the
// health check does not flag its silence as stuck.
func (s *Scheduler) browserHoldsPod(wsID, nodeID string) bool {
	sess, ok := s.browser.get(wsID, nodeID)
	return ok && (sess.status.State == protocol.BrowserStateAwaitingOperator || sess.status.State == protocol.BrowserStateOperator)
}

// browserDeviceGone closes the sessions of a disconnected device.
func (s *Scheduler) browserDeviceGone(deviceID string) {
	type key struct{ ws, node string }
	var gone []key
	s.browser.mu.Lock()
	for ws, nodes := range s.browser.sessions {
		for node, sess := range nodes {
			if sess.deviceID == deviceID {
				gone = append(gone, key{ws, node})
			}
		}
	}
	s.browser.mu.Unlock()
	for _, k := range gone {
		s.onBrowserState(deviceID, k.ws, k.node, protocol.BrowserStatus{State: protocol.BrowserStateClosed, UpdatedAt: time.Now().UTC()})
	}
}

// BrowserSessions lists a workspace's open browser sessions.
func (s *Scheduler) BrowserSessions(wsID string) []WebBrowserSession {
	s.browser.mu.Lock()
	defer s.browser.mu.Unlock()
	out := make([]WebBrowserSession, 0, len(s.browser.sessions[wsID]))
	for _, sess := range s.browser.sessions[wsID] {
		out = append(out, sess.web())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PodID < out[j].PodID })
	return out
}

// BrowserControl asks the pod's device to take over or hand back, and returns the new state.
func (s *Scheduler) BrowserControl(ctx context.Context, wsID, nodeID, action string) (WebBrowserSession, error) {
	sess, ok := s.browser.get(wsID, nodeID)
	if !ok {
		return WebBrowserSession{}, ErrBrowserNotFound
	}
	if !s.hub.IsDeviceConnected(sess.deviceID) {
		return sess.web(), ErrBrowserOffline
	}
	frame, err := protocol.NewDeviceFrame(protocol.FrameBrowserControl, sess.deviceID, "", wsID, nodeID, protocol.BrowserControlPayload{Action: action})
	if err != nil {
		return sess.web(), err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	reply, err := s.hub.RequestDevice(ctx, sess.deviceID, frame)
	if err != nil {
		return sess.web(), err
	}
	var res protocol.BrowserControlResPayload
	if err := json.Unmarshal(reply.Payload, &res); err != nil {
		return sess.web(), err
	}
	if res.Status != nil {
		s.onBrowserState(sess.deviceID, wsID, nodeID, *res.Status)
	}
	cur, _ := s.browser.get(wsID, nodeID)
	if res.Error != "" {
		return cur.web(), errors.New(res.Error)
	}
	return cur.web(), nil
}

// BrowserInput relays one operator input event to the pod's browser.
func (s *Scheduler) BrowserInput(wsID, nodeID string, in WebBrowserInput) error {
	sess, ok := s.browser.get(wsID, nodeID)
	if !ok {
		return ErrBrowserNotFound
	}
	if sess.status.State != protocol.BrowserStateOperator {
		return errors.New("take over the browser before sending input")
	}
	ev, err := in.toDevice()
	if err != nil {
		return err
	}
	frame, err := protocol.NewDeviceFrame(protocol.FrameBrowserInput, sess.deviceID, "", wsID, nodeID, ev)
	if err != nil {
		return err
	}
	if !s.hub.SendToDevice(sess.deviceID, frame) {
		return ErrBrowserOffline
	}
	return nil
}

// keyCodes are Windows virtual key codes for keys that type no text; Chromium needs them
// to act (delete, move the caret, submit...).
var keyCodes = map[string]int{
	"Backspace": 8, "Tab": 9, "Enter": 13, "Shift": 16, "Control": 17, "Alt": 18, "Escape": 27,
	"PageUp": 33, "PageDown": 34, "End": 35, "Home": 36,
	"ArrowLeft": 37, "ArrowUp": 38, "ArrowRight": 39, "ArrowDown": 40, "Delete": 46, "Meta": 91,
}

func (in WebBrowserInput) toDevice() (protocol.BrowserInput, error) {
	mods := 0
	if in.Alt {
		mods |= 1
	}
	if in.Ctrl {
		mods |= 2
	}
	if in.Meta {
		mods |= 4
	}
	if in.Shift {
		mods |= 8
	}
	ev := protocol.BrowserInput{X: in.X, Y: in.Y, Modifiers: mods}
	switch in.Kind {
	case "mouse":
		ev.Button = in.Button
		switch in.Action {
		case "move":
			ev.Type = "mouseMoved"
		case "down":
			ev.Type, ev.ClickCount = "mousePressed", 1
		case "up":
			ev.Type, ev.ClickCount = "mouseReleased", 1
		default:
			return ev, errors.New("unknown mouse action " + in.Action)
		}
		if ev.Button == "" && ev.Type != "mouseMoved" {
			ev.Button = "left"
		}
	case "scroll":
		ev.Type, ev.DeltaX, ev.DeltaY = "mouseWheel", in.DeltaX, in.DeltaY
	case "key":
		ev.Key, ev.Code, ev.Text = in.Key, in.Code, in.Text
		switch in.Action {
		case "down":
			ev.Type = "keyDown"
		case "up":
			ev.Type, ev.Text = "keyUp", ""
		default:
			return ev, errors.New("unknown key action " + in.Action)
		}
		if code, ok := keyCodes[in.Key]; ok {
			ev.KeyCode = code
		} else if r := []rune(in.Key); len(r) == 1 {
			c := r[0]
			switch {
			case c >= 'a' && c <= 'z':
				ev.KeyCode = int(c - 'a' + 'A')
			case (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == ' ':
				ev.KeyCode = int(c)
			}
		}
		if in.Key == "Enter" && ev.Type == "keyDown" {
			ev.Text = "\r"
		}
	default:
		return ev, errors.New("unknown input kind " + in.Kind)
	}
	return ev, nil
}
