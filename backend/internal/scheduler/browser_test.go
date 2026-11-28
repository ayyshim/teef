package scheduler

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/protocol"
	"github.com/ayyshim/teef/backend/internal/ws"
	"github.com/gorilla/websocket"
)

// fakeBrowserDevice answers BROWSER_CONTROL like teefd and records BROWSER_INPUT.
type fakeBrowserDevice struct {
	mu     sync.Mutex
	inputs []protocol.BrowserInput
}

func (d *fakeBrowserDevice) serve(t *testing.T, conn *websocket.Conn) {
	go func() {
		for {
			var f protocol.DeviceFrame
			if err := conn.ReadJSON(&f); err != nil {
				return
			}
			switch f.Type {
			case protocol.FrameBrowserControl:
				var p protocol.BrowserControlPayload
				_ = json.Unmarshal(f.Payload, &p)
				state := protocol.BrowserStateOperator
				if p.Action == "handback" {
					state = protocol.BrowserStateAgent
				}
				st := protocol.BrowserStatus{NodeID: f.NodeID, State: state, URL: "https://example.com/login"}
				reply, _ := protocol.NewDeviceFrame(protocol.FrameBrowserControlRes, "dev-1", "", f.WorkspaceID, f.NodeID, protocol.BrowserControlResPayload{Status: &st})
				reply.RequestID = f.RequestID
				_ = conn.WriteJSON(reply)
			case protocol.FrameBrowserInput:
				var ev protocol.BrowserInput
				_ = json.Unmarshal(f.Payload, &ev)
				d.mu.Lock()
				d.inputs = append(d.inputs, ev)
				d.mu.Unlock()
			}
		}
	}()
}

func browserFrame(t *testing.T, typ, node string, payload any) protocol.DeviceFrame {
	t.Helper()
	f, err := protocol.NewDeviceFrame(typ, "dev-1", "", "ws-1", node, payload)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func podWaitingOn(t *testing.T, sc *Scheduler) string {
	t.Helper()
	b, _ := sc.store.GetBoard("ws-1")
	for _, n := range b.Nodes {
		if n.ID == "pod-1" {
			return n.WaitingOn
		}
	}
	t.Fatal("pod-1 missing")
	return ""
}

func TestBrowserRelayStateControlAndInput(t *testing.T) {
	st := newTestStore(t, domain.WorkspaceSnapshot{Boards: []domain.Board{{
		ID: "ws-1", Name: "Main",
		Nodes: []domain.CanvasNode{{ID: "pod-1", Type: "agent", Status: "running", DeviceID: "dev-1"}},
	}}})
	hub := ws.NewHub()
	sc := New(st, hub, false)
	dev := &fakeBrowserDevice{}
	dev.serve(t, dialTestDevice(t, hub, "dev-1"))

	// Unknown pods cannot open sessions.
	sc.HandleDeviceFrame("dev-1", browserFrame(t, protocol.FrameBrowserState, "pod-ghost", protocol.BrowserStatus{State: protocol.BrowserStateAgent}))
	if got := sc.BrowserSessions("ws-1"); len(got) != 0 {
		t.Fatalf("ghost pod opened a session: %+v", got)
	}

	sc.HandleDeviceFrame("dev-1", browserFrame(t, protocol.FrameBrowserState, "pod-1", protocol.BrowserStatus{
		State: protocol.BrowserStateAwaitingOperator, Reason: "SSO login", URL: "https://example.com/login",
	}))
	sessions := sc.BrowserSessions("ws-1")
	if len(sessions) != 1 || sessions[0].State != "awaiting_operator" || sessions[0].Reason != "SSO login" || sessions[0].PodID != "pod-1" {
		t.Fatalf("sessions = %+v", sessions)
	}
	if w := podWaitingOn(t, sc); w != browserWaitingPrefix+"SSO login" {
		t.Fatalf("pod waitingOn = %q", w)
	}
	if !sc.browserHoldsPod("ws-1", "pod-1") {
		t.Fatal("a pod waiting on the operator should not count as stuck")
	}
	if err := sc.BrowserInput("ws-1", "pod-1", WebBrowserInput{Kind: "key", Action: "down", Key: "a"}); err == nil {
		t.Fatal("input accepted before takeover")
	}

	sc.HandleDeviceFrame("dev-1", browserFrame(t, protocol.FrameBrowserFrame, "pod-1", protocol.BrowserFramePayload{Data: "AAAA", Width: 1024, Height: 640}))
	if s := sc.BrowserSessions("ws-1")[0]; s.ViewportWidth != 1024 || s.ViewportHeight != 640 {
		t.Fatalf("viewport not taken from frames: %+v", s)
	}

	got, err := sc.BrowserControl(context.Background(), "ws-1", "pod-1", "takeover")
	if err != nil || got.State != "operator_active" {
		t.Fatalf("takeover = %+v, %v", got, err)
	}
	if w := podWaitingOn(t, sc); w != "" {
		t.Fatalf("waitingOn not cleared after takeover: %q", w)
	}
	for _, in := range []WebBrowserInput{
		{Kind: "key", Action: "down", Key: "a", Code: "KeyA", Text: "a"},
		{Kind: "key", Action: "down", Key: "Enter", Code: "Enter"},
		{Kind: "key", Action: "down", Key: "Backspace", Code: "Backspace", Shift: true},
		{Kind: "mouse", Action: "down", X: 10, Y: 20},
		{Kind: "scroll", X: 5, Y: 5, DeltaY: 120},
	} {
		if err := sc.BrowserInput("ws-1", "pod-1", in); err != nil {
			t.Fatalf("input %+v: %v", in, err)
		}
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		dev.mu.Lock()
		n := len(dev.inputs)
		dev.mu.Unlock()
		if n == 5 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("device got %d inputs, want 5", n)
		}
		time.Sleep(5 * time.Millisecond)
	}
	dev.mu.Lock()
	in := dev.inputs
	dev.mu.Unlock()
	if in[0].Type != "keyDown" || in[0].KeyCode != 65 || in[0].Text != "a" {
		t.Fatalf("letter key = %+v", in[0])
	}
	if in[1].Text != "\r" || in[1].KeyCode != 13 {
		t.Fatalf("enter key = %+v", in[1])
	}
	if in[2].KeyCode != 8 || in[2].Modifiers != 8 {
		t.Fatalf("shift+backspace = %+v", in[2])
	}
	if in[3].Type != "mousePressed" || in[3].Button != "left" || in[3].ClickCount != 1 || in[3].X != 10 {
		t.Fatalf("mouse down = %+v", in[3])
	}
	if in[4].Type != "mouseWheel" || in[4].DeltaY != 120 {
		t.Fatalf("scroll = %+v", in[4])
	}

	if got, err := sc.BrowserControl(context.Background(), "ws-1", "pod-1", "handback"); err != nil || got.State != "agent_active" {
		t.Fatalf("handback = %+v, %v", got, err)
	}
	if err := sc.BrowserInput("ws-1", "pod-1", WebBrowserInput{Kind: "key", Action: "down", Key: "a"}); err == nil {
		t.Fatal("input accepted after hand-back")
	}
	if _, err := sc.BrowserControl(context.Background(), "ws-2", "pod-1", "takeover"); err != ErrBrowserNotFound {
		t.Fatalf("control from another workspace = %v, want ErrBrowserNotFound", err)
	}
}

func TestBrowserSessionsCloseWithDevice(t *testing.T) {
	st := newTestStore(t, domain.WorkspaceSnapshot{Boards: []domain.Board{{
		ID: "ws-1", Name: "Main",
		Nodes: []domain.CanvasNode{{ID: "pod-1", Type: "agent", Status: "running", DeviceID: "dev-1"}},
	}}})
	sc := New(st, ws.NewHub(), false)
	sc.HandleDeviceFrame("dev-1", browserFrame(t, protocol.FrameBrowserState, "pod-1", protocol.BrowserStatus{
		State: protocol.BrowserStateAwaitingOperator, Reason: "captcha",
	}))
	if _, err := sc.BrowserControl(context.Background(), "ws-1", "pod-1", "takeover"); err != ErrBrowserOffline {
		t.Fatalf("takeover with device offline = %v, want ErrBrowserOffline", err)
	}
	sc.HandleDeviceDisconnect("dev-1")
	if got := sc.BrowserSessions("ws-1"); len(got) != 0 {
		t.Fatalf("sessions survived device disconnect: %+v", got)
	}
	if w := podWaitingOn(t, sc); strings.HasPrefix(w, browserWaitingPrefix) {
		t.Fatalf("browser waitingOn survived disconnect: %q", w)
	}
}
