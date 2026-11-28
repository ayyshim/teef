package browser

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ayyshim/teef/backend/internal/protocol"
)

type stubDriver struct {
	mu      sync.Mutex
	page    Page
	dead    atomic.Bool
	inputs  []protocol.BrowserInput
	onFrame func(protocol.BrowserFramePayload)

	onTabChange func()
	closed      atomic.Bool
	viewport    [2]int
}

// stubPNG is a valid 2x1 PNG.
var stubPNG = func() []byte {
	var buf bytes.Buffer
	_ = png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 1)))
	return buf.Bytes()
}()

func (d *stubDriver) Navigate(_ context.Context, u string) (Page, error) {
	if _, err := validateURL(u); err != nil {
		return Page{}, err
	}
	d.mu.Lock()
	d.page = Page{URL: u, Title: "Stub"}
	d.mu.Unlock()
	return d.page, nil
}
func (d *stubDriver) Page(context.Context) (Page, error) {
	if d.dead.Load() {
		return Page{}, errBrowserGone
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.page, nil
}
func (d *stubDriver) Click(context.Context, string) error {
	if d.dead.Load() {
		return errBrowserGone
	}
	return nil
}
func (d *stubDriver) Type(context.Context, string, string, bool) error { return nil }
func (d *stubDriver) Text(context.Context, string) (string, error)     { return "stub text", nil }
func (d *stubDriver) DOM(context.Context, string) (string, error)      { return "<p>stub</p>", nil }
func (d *stubDriver) Screenshot(context.Context, bool) ([]byte, error) { return stubPNG, nil }
func (d *stubDriver) SetViewport(_ context.Context, w, h int) error {
	d.mu.Lock()
	d.viewport = [2]int{w, h}
	d.mu.Unlock()
	return nil
}
func (d *stubDriver) Eval(context.Context, string) (json.RawMessage, error) {
	return json.RawMessage("2"), nil
}
func (d *stubDriver) Input(_ context.Context, ev protocol.BrowserInput) error {
	d.mu.Lock()
	d.inputs = append(d.inputs, ev)
	d.mu.Unlock()
	return nil
}
func (d *stubDriver) StartScreencast(f func(protocol.BrowserFramePayload), onTabChange func()) error {
	d.onFrame, d.onTabChange = f, onTabChange
	return nil
}
func (d *stubDriver) StopScreencast() error { return nil }
func (d *stubDriver) Alive() bool           { return !d.dead.Load() && !d.closed.Load() }
func (d *stubDriver) Close()                { d.closed.Store(true) }

type recorder struct {
	mu     sync.Mutex
	states []protocol.BrowserStatus
	frames int
}

func (r *recorder) emit(frameType, _, _ string, payload any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch frameType {
	case protocol.FrameBrowserState:
		r.states = append(r.states, payload.(protocol.BrowserStatus))
	case protocol.FrameBrowserFrame:
		r.frames++
	}
}

func (r *recorder) last() protocol.BrowserStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.states) == 0 {
		return protocol.BrowserStatus{}
	}
	return r.states[len(r.states)-1]
}

func (r *recorder) saw(state string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range r.states {
		if s.State == state {
			return true
		}
	}
	return false
}

func newTestManager(t *testing.T, cfg ManagerConfig) (*Manager, *recorder, *[]*stubDriver) {
	t.Helper()
	rec := &recorder{}
	var drivers []*stubDriver
	var mu sync.Mutex
	cfg.Emit = rec.emit
	cfg.NewDriver = func(context.Context, string) (Driver, error) {
		d := &stubDriver{}
		mu.Lock()
		drivers = append(drivers, d)
		mu.Unlock()
		return d, nil
	}
	m := NewManager(cfg)
	t.Cleanup(m.CloseAll)
	return m, rec, &drivers
}

func navigate(m *Manager, u string) (Page, error) {
	return m.AgentDo(context.Background(), "ws-1", "pod-1", func(d Driver) error {
		_, err := d.Navigate(context.Background(), u)
		return err
	})
}

func TestAgentActionStartsBrowserLazily(t *testing.T) {
	m, rec, drivers := newTestManager(t, ManagerConfig{})
	if _, err := m.Status("pod-1"); !errors.Is(err, ErrNoSession) {
		t.Fatalf("status before use = %v, want ErrNoSession", err)
	}
	p, err := navigate(m, "https://example.com/")
	if err != nil || p.URL != "https://example.com/" {
		t.Fatalf("navigate = %+v, %v", p, err)
	}
	if len(*drivers) != 1 || !rec.saw(protocol.BrowserStateStarting) {
		t.Fatalf("drivers=%d sawStarting=%v", len(*drivers), rec.saw(protocol.BrowserStateStarting))
	}
	if last := rec.last(); last.State != protocol.BrowserStateAgent || last.URL != "https://example.com/" || last.NodeID != "pod-1" {
		t.Fatalf("last state = %+v", last)
	}
}

func TestHelpTakeoverAndHandback(t *testing.T) {
	m, rec, drivers := newTestManager(t, ManagerConfig{})
	if _, err := m.RequestHelp(context.Background(), "ws-1", "pod-1", "log in"); err == nil {
		t.Fatal("request_help without an open page should fail")
	}
	if _, err := navigate(m, "https://example.com/login"); err != nil {
		t.Fatal(err)
	}
	if err := m.Input(context.Background(), "pod-1", protocol.BrowserInput{Type: "keyDown"}); err == nil {
		t.Fatal("operator input accepted while the agent is in control")
	}

	helped := make(chan error, 1)
	go func() {
		_, err := m.RequestHelp(context.Background(), "ws-1", "pod-1", "SSO login needed")
		helped <- err
	}()
	waitFor(t, func() bool { return rec.last().State == protocol.BrowserStateAwaitingOperator })
	if rec.last().Reason != "SSO login needed" {
		t.Fatalf("reason = %q", rec.last().Reason)
	}
	if _, err := navigate(m, "https://example.com/other"); !errors.Is(err, ErrAgentBlocked) {
		t.Fatalf("agent action while awaiting operator = %v, want ErrAgentBlocked", err)
	}

	if st, err := m.Control("pod-1", "takeover"); err != nil || st.State != protocol.BrowserStateOperator {
		t.Fatalf("takeover = %+v, %v", st, err)
	}
	if err := m.Input(context.Background(), "pod-1", protocol.BrowserInput{Type: "keyDown", Key: "a"}); err != nil {
		t.Fatalf("operator input: %v", err)
	}
	if got := len((*drivers)[0].inputs); got != 1 {
		t.Fatalf("driver got %d inputs, want 1", got)
	}
	select {
	case <-helped:
		t.Fatal("request_help returned before hand-back")
	case <-time.After(50 * time.Millisecond):
	}
	if st, err := m.Control("pod-1", "handback"); err != nil || st.State != protocol.BrowserStateAgent {
		t.Fatalf("handback = %+v, %v", st, err)
	}
	if err := <-helped; err != nil {
		t.Fatalf("request_help after hand-back: %v", err)
	}
	if _, err := navigate(m, "https://example.com/after"); err != nil {
		t.Fatalf("agent action after hand-back: %v", err)
	}
}

func TestHelpTimesOutAndCloseWakesWaiter(t *testing.T) {
	m, _, _ := newTestManager(t, ManagerConfig{HelpTimeout: 30 * time.Millisecond})
	if _, err := navigate(m, "https://example.com/"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.RequestHelp(context.Background(), "ws-1", "pod-1", "captcha"); err == nil || !strings.Contains(err.Error(), "did not take over") {
		t.Fatalf("timeout error = %v", err)
	}
	if _, err := navigate(m, "https://example.com/"); err != nil {
		t.Fatalf("agent blocked after help timed out: %v", err)
	}

	m2, _, _ := newTestManager(t, ManagerConfig{})
	if _, err := navigate(m2, "https://example.com/"); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := m2.RequestHelp(context.Background(), "ws-1", "pod-1", "2fa")
		done <- err
	}()
	time.Sleep(20 * time.Millisecond)
	if _, err := m2.Control("pod-1", "takeover"); err != nil {
		t.Fatal(err)
	}
	m2.Close("pod-1")
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "closed") {
			t.Fatalf("waiter error after close = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("request_help still waiting after the session closed")
	}
}

func TestCrashedBrowserRestartsOnNextAction(t *testing.T) {
	m, _, drivers := newTestManager(t, ManagerConfig{})
	if _, err := navigate(m, "https://example.com/"); err != nil {
		t.Fatal(err)
	}
	(*drivers)[0].dead.Store(true)
	if _, err := navigate(m, "https://example.com/again"); err != nil {
		t.Fatalf("navigate after crash: %v", err)
	}
	if len(*drivers) != 2 || !(*drivers)[0].closed.Load() {
		t.Fatalf("drivers=%d firstClosed=%v", len(*drivers), (*drivers)[0].closed.Load())
	}
}

func TestIdleSessionClosesAndFramesAreCapped(t *testing.T) {
	m, rec, drivers := newTestManager(t, ManagerConfig{IdleTimeout: 40 * time.Millisecond})
	if _, err := navigate(m, "https://example.com/"); err != nil {
		t.Fatal(err)
	}
	d := (*drivers)[0]
	for i := 0; i < 20; i++ {
		d.onFrame(protocol.BrowserFramePayload{Data: "x"})
	}
	rec.mu.Lock()
	frames := rec.frames
	rec.mu.Unlock()
	if frames != 1 {
		t.Fatalf("burst of 20 frames emitted %d, want 1 (rate cap)", frames)
	}
	waitFor(t, func() bool { return rec.last().State == protocol.BrowserStateClosed })
	if !d.closed.Load() {
		t.Fatal("idle session did not close its browser")
	}
	if _, err := m.Status("pod-1"); !errors.Is(err, ErrNoSession) {
		t.Fatalf("status after idle close = %v", err)
	}
}

func TestReportAllReEmitsOpenSessions(t *testing.T) {
	m, rec, _ := newTestManager(t, ManagerConfig{})
	if _, err := navigate(m, "https://example.com/"); err != nil {
		t.Fatal(err)
	}
	rec.mu.Lock()
	before := len(rec.states)
	rec.mu.Unlock()
	m.ReportAll()
	if last := rec.last(); len(rec.states) != before+1 || last.State != protocol.BrowserStateAgent || last.URL != "https://example.com/" {
		t.Fatalf("ReportAll emitted %d states, last %+v", len(rec.states)-before, last)
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met in time")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestTabChangeReportsTheNewPage(t *testing.T) {
	m, rec, drivers := newTestManager(t, ManagerConfig{IdleTimeout: time.Minute})
	if _, err := navigate(m, "https://example.com/"); err != nil {
		t.Fatal(err)
	}
	d := (*drivers)[0]
	if d.onTabChange == nil {
		t.Fatal("session did not register a tab-change callback")
	}
	// A popup opens: the driver's active page changes and it calls back.
	d.mu.Lock()
	d.page = Page{URL: "https://login.example.com/popup", Title: "Sign in"}
	d.mu.Unlock()
	d.onTabChange()
	if st := rec.last(); st.URL != "https://login.example.com/popup" || st.Title != "Sign in" {
		t.Fatalf("state after tab change = %+v, want the popup's url and title", st)
	}
}
