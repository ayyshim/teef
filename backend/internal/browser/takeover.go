package browser

import (
	"context"
	"errors"
	"strings"
	"sync"

	"github.com/ayyshim/teef/backend/internal/protocol"
)

var (
	ErrInvalidTransition = errors.New("invalid takeover transition")
	ErrAgentBlocked      = errors.New("browser is not in agent state: the operator has been asked to act or is in control; call request_help and wait, or retry after hand-back")
	ErrNotOperator       = errors.New("operator does not control this browser session")
)

// takeover is the per-session state machine:
//
//	agent -> awaiting_operator -> operator -> agent
//
// An operator may also take over directly from agent. Only the agent state
// lets agent actions through; only the operator state lets operator input through.
type takeover struct {
	mu       sync.Mutex
	state    string
	reason   string
	changed  chan struct{} // closed and replaced on every transition
	notifyMu sync.Mutex    // serializes onChange
	onChange func(state, reason string)
}

func newTakeover(onChange func(state, reason string)) *takeover {
	return &takeover{
		state:    protocol.BrowserStateAgent,
		changed:  make(chan struct{}),
		onChange: onChange,
	}
}

func (t *takeover) State() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.state
}

func (t *takeover) Snapshot() (state, reason string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.state, t.reason
}

// set must be called with mu held; it returns the callback to run after unlocking.
func (t *takeover) set(state, reason string) func() {
	t.state, t.reason = state, reason
	close(t.changed)
	t.changed = make(chan struct{})
	return t.notify
}

// notify reports the current state rather than the one just set, so when
// transitions race the last callback always carries the final state.
// onChange must not trigger transitions.
func (t *takeover) notify() {
	if t.onChange == nil {
		return
	}
	t.notifyMu.Lock()
	defer t.notifyMu.Unlock()
	t.onChange(t.Snapshot())
}

// RequestHelp moves agent -> awaiting_operator with a human-readable reason.
func (t *takeover) RequestHelp(reason string) error {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return errors.New("a reason is required when requesting operator help")
	}
	t.mu.Lock()
	if t.state != protocol.BrowserStateAgent {
		st := t.state
		t.mu.Unlock()
		return errors.Join(ErrInvalidTransition, errors.New("request_help from "+st))
	}
	notify := t.set(protocol.BrowserStateAwaitingOperator, reason)
	t.mu.Unlock()
	notify()
	return nil
}

// Takeover moves awaiting_operator (or agent) -> operator.
func (t *takeover) Takeover() error {
	t.mu.Lock()
	if t.state == protocol.BrowserStateOperator {
		t.mu.Unlock()
		return errors.Join(ErrInvalidTransition, errors.New("operator already in control"))
	}
	notify := t.set(protocol.BrowserStateOperator, t.reason)
	t.mu.Unlock()
	notify()
	return nil
}

// Handback moves operator -> agent.
func (t *takeover) Handback() error {
	t.mu.Lock()
	if t.state != protocol.BrowserStateOperator {
		st := t.state
		t.mu.Unlock()
		return errors.Join(ErrInvalidTransition, errors.New("handback from "+st))
	}
	notify := t.set(protocol.BrowserStateAgent, "")
	t.mu.Unlock()
	notify()
	return nil
}

// CancelHelp returns awaiting_operator -> agent (the agent gave up waiting). No-op otherwise.
func (t *takeover) CancelHelp() {
	t.mu.Lock()
	if t.state != protocol.BrowserStateAwaitingOperator {
		t.mu.Unlock()
		return
	}
	notify := t.set(protocol.BrowserStateAgent, "")
	t.mu.Unlock()
	notify()
}

func (t *takeover) AgentAllowed() error {
	if t.State() != protocol.BrowserStateAgent {
		return ErrAgentBlocked
	}
	return nil
}

func (t *takeover) OperatorAllowed() error {
	if t.State() != protocol.BrowserStateOperator {
		return ErrNotOperator
	}
	return nil
}

// WaitAgent blocks until the state is agent again or ctx ends.
func (t *takeover) WaitAgent(ctx context.Context) error {
	for {
		t.mu.Lock()
		if t.state == protocol.BrowserStateAgent {
			t.mu.Unlock()
			return nil
		}
		ch := t.changed
		t.mu.Unlock()
		select {
		case <-ch:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
