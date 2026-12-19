package update

import (
	"context"
	"os"
	"sync"
	"time"
)

type State struct {
	Phase, Current, Latest, Error string
}

// Monitor serializes automatic and manual checks. It only prepares a package
// after an explicit click. The UI takes the prepared plan on its own thread.
type Monitor struct {
	mu      sync.Mutex
	state   State
	plan    *Plan
	pending sync.WaitGroup
	check   func(context.Context, string) (string, error)
	prepare func(context.Context, string, string) (*Plan, error)
}

func New(current string) *Monitor {
	return &Monitor{state: State{Phase: "idle", Current: current}, check: Latest, prepare: Prepare}
}
func (m *Monitor) State() State { m.mu.Lock(); defer m.mu.Unlock(); return m.state }

func (m *Monitor) Watch(ctx context.Context) {
	if os.Getenv("PHONE_MIC_NO_UPDATE_CHECK") == "1" {
		return
	}
	m.Check(ctx, true)
	tick := time.NewTicker(24 * time.Hour)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			m.Check(ctx, true)
		}
	}
}
func (m *Monitor) Check(ctx context.Context, automatic bool) {
	m.mu.Lock()
	switch m.state.Phase {
	case "checking", "downloading", "staged", "installing", "done":
		m.mu.Unlock()
		return
	}
	current := m.state.Current
	previous := m.state
	m.state.Phase = "checking"
	m.mu.Unlock()
	latest, err := m.check(ctx, current)
	m.mu.Lock()
	defer m.mu.Unlock()
	if err != nil && automatic {
		// No startup alert or disruption on a disconnected LAN.
		m.state = previous
		return
	}
	m.state = State{Phase: "current", Current: current, Latest: latest, Error: Code(err)}
	if err != nil {
		m.state.Phase = "error"
	} else if latest != "" {
		m.state.Phase = "available"
	}
}

func (m *Monitor) Click(ctx context.Context, busy bool) {
	m.mu.Lock()
	if m.state.Phase != "available" {
		m.mu.Unlock()
		go m.Check(ctx, false)
		return
	}
	if busy {
		m.state.Error = "busy"
		m.mu.Unlock()
		return
	}
	v := m.state
	m.state.Phase = "downloading"
	m.state.Error = ""
	m.mu.Unlock()
	m.pending.Add(1)
	go func() {
		defer m.pending.Done()
		plan, err := m.prepare(ctx, v.Current, v.Latest)
		m.mu.Lock()
		defer m.mu.Unlock()
		if err != nil {
			m.state = State{Phase: "error", Current: v.Current, Error: Code(err)}
			return
		}
		m.plan = plan
		m.state.Phase = "staged"
	}()
}

func (m *Monitor) Take() *Plan {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.plan
	if p != nil {
		m.plan = nil
		m.state.Phase = "installing"
	}
	return p
}

func (m *Monitor) Finish(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.state.Error = Code(err)
	switch {
	case err == nil:
		m.state.Phase = "done"
	case m.state.Error == "busy":
		m.state.Phase = "available"
	default:
		m.state.Phase = "error"
	}
}

// Discard must follow cancellation of the context passed to Click.
func (m *Monitor) Discard() {
	m.pending.Wait()
	if p := m.Take(); p != nil {
		p.Close()
	}
}
