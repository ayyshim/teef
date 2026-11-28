package browser

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ayyshim/teef/backend/internal/protocol"
)

func TestTakeoverHappyPath(t *testing.T) {
	var states []string
	tk := newTakeover(func(state, _ string) { states = append(states, state) })

	if tk.State() != protocol.BrowserStateAgent {
		t.Fatalf("initial state = %s", tk.State())
	}
	if err := tk.RequestHelp("login wall"); err != nil {
		t.Fatal(err)
	}
	if st, reason := tk.Snapshot(); st != protocol.BrowserStateAwaitingOperator || reason != "login wall" {
		t.Fatalf("got %s/%q", st, reason)
	}
	if err := tk.Takeover(); err != nil {
		t.Fatal(err)
	}
	if err := tk.Handback(); err != nil {
		t.Fatal(err)
	}
	if st, reason := tk.Snapshot(); st != protocol.BrowserStateAgent || reason != "" {
		t.Fatalf("got %s/%q", st, reason)
	}
	want := []string{"awaiting_operator", "operator", "agent"}
	if len(states) != len(want) {
		t.Fatalf("states = %v", states)
	}
	for i := range want {
		if states[i] != want[i] {
			t.Fatalf("states = %v", states)
		}
	}
}

func TestTakeoverInvalidTransitions(t *testing.T) {
	tk := newTakeover(nil)
	if err := tk.Handback(); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("handback from agent: %v", err)
	}
	if err := tk.RequestHelp("   "); err == nil {
		t.Fatal("empty reason must be rejected")
	}
	if err := tk.RequestHelp("captcha"); err != nil {
		t.Fatal(err)
	}
	if err := tk.RequestHelp("again"); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("double request: %v", err)
	}
	if err := tk.Handback(); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("handback while awaiting: %v", err)
	}
}

func TestTakeoverBlocksAgentAndOperatorInput(t *testing.T) {
	tk := newTakeover(nil)
	if err := tk.AgentAllowed(); err != nil {
		t.Fatalf("agent state must allow agent: %v", err)
	}
	if err := tk.OperatorAllowed(); !errors.Is(err, ErrNotOperator) {
		t.Fatalf("operator input in agent state: %v", err)
	}
	_ = tk.RequestHelp("2fa")
	if err := tk.AgentAllowed(); !errors.Is(err, ErrAgentBlocked) {
		t.Fatalf("agent while awaiting: %v", err)
	}
	if err := tk.OperatorAllowed(); !errors.Is(err, ErrNotOperator) {
		t.Fatalf("operator input while awaiting: %v", err)
	}
	_ = tk.Takeover()
	if err := tk.AgentAllowed(); !errors.Is(err, ErrAgentBlocked) {
		t.Fatalf("agent while operator: %v", err)
	}
	if err := tk.OperatorAllowed(); err != nil {
		t.Fatalf("operator input in operator state: %v", err)
	}
}

func TestTakeoverProactiveAndCancel(t *testing.T) {
	tk := newTakeover(nil)
	if err := tk.Takeover(); err != nil {
		t.Fatalf("operator may take over a running agent: %v", err)
	}
	_ = tk.Handback()
	_ = tk.RequestHelp("x")
	tk.CancelHelp()
	if tk.State() != protocol.BrowserStateAgent {
		t.Fatalf("cancel help should return to agent, got %s", tk.State())
	}
	// CancelHelp is a no-op outside awaiting_operator.
	_ = tk.Takeover()
	tk.CancelHelp()
	if tk.State() != protocol.BrowserStateOperator {
		t.Fatalf("cancel must not steal operator control, got %s", tk.State())
	}
}

func TestTakeoverWaitAgent(t *testing.T) {
	tk := newTakeover(nil)
	_ = tk.RequestHelp("login")
	done := make(chan error, 1)
	go func() { done <- tk.WaitAgent(context.Background()) }()

	select {
	case err := <-done:
		t.Fatalf("WaitAgent returned early: %v", err)
	case <-time.After(30 * time.Millisecond):
	}
	_ = tk.Takeover()
	_ = tk.Handback()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("WaitAgent did not wake on handback")
	}
}

func TestTakeoverWaitAgentContextCancel(t *testing.T) {
	tk := newTakeover(nil)
	_ = tk.RequestHelp("login")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if err := tk.WaitAgent(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v", err)
	}
}

// Racing transitions must not leave a listener on a stale state.
func TestTakeoverNotifyEndsOnCurrentState(t *testing.T) {
	var mu sync.Mutex
	var last string
	var calls atomic.Int32
	stalled, release := make(chan struct{}), make(chan struct{})
	tk := newTakeover(func(state, _ string) {
		if calls.Add(1) == 1 { // hold the first callback
			close(stalled)
			<-release
		}
		mu.Lock()
		last = state
		mu.Unlock()
	})

	helpDone := make(chan struct{})
	go func() { _ = tk.RequestHelp("login"); close(helpDone) }()
	<-stalled
	takeDone := make(chan struct{})
	go func() { _ = tk.Takeover(); close(takeDone) }()
	select { // give the takeover callback a chance to run first
	case <-takeDone:
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	<-helpDone
	<-takeDone

	mu.Lock()
	defer mu.Unlock()
	if st := tk.State(); st != protocol.BrowserStateOperator || last != st {
		t.Fatalf("listener ended on %s, state is %s", last, st)
	}
}
