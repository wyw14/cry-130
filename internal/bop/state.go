package bop

import (
	"fmt"
	"sync"
	"time"

	"github.com/wyw14/cry-130/internal/model"
)

type Barrier struct {
	WellID       model.ID               `json:"well_id"`
	OperationID  model.ID               `json:"operation_id"`
	Epoch        uint64                 `json:"epoch"`
	Command      model.EquipmentCommand `json:"command"`
	Closed       bool                   `json:"closed"`
	LastFeedback time.Time              `json:"last_feedback"`
	Status       model.SignalStatus     `json:"status"`
}

type State struct {
	mu       sync.RWMutex
	barriers map[model.ID]Barrier
}

func NewState() *State {
	return &State{barriers: make(map[model.ID]Barrier)}
}

func (state *State) Put(barrier Barrier) error {
	if barrier.WellID.Empty() || barrier.OperationID.Empty() || barrier.Epoch == 0 {
		return fmt.Errorf("barrier ownership is incomplete")
	}
	state.mu.Lock()
	current, exists := state.barriers[barrier.WellID]
	if exists && barrier.Epoch < current.Epoch {
		state.mu.Unlock()
		return fmt.Errorf("barrier epoch cannot move backwards")
	}
	state.barriers[barrier.WellID] = barrier
	state.mu.Unlock()
	return nil
}

func (state *State) Get(wellID model.ID) (Barrier, bool) {
	state.mu.RLock()
	defer state.mu.RUnlock()
	barrier, ok := state.barriers[wellID]
	return barrier, ok
}

func (state *State) Closed(wellID model.ID) bool {
	state.mu.RLock()
	defer state.mu.RUnlock()
	barrier, ok := state.barriers[wellID]
	return ok && barrier.Closed
}

func (state *State) List() []Barrier {
	state.mu.RLock()
	defer state.mu.RUnlock()
	items := make([]Barrier, 0, len(state.barriers))
	for _, barrier := range state.barriers {
		items = append(items, barrier)
	}
	return items
}

func (barrier Barrier) Result(now time.Time) model.ComponentResult {
	status := barrier.Status
	if barrier.Closed {
		status = model.SignalReady
	}
	return model.ComponentResult{Component: "bop", Status: status, Detail: fmt.Sprintf("epoch=%d closed=%t", barrier.Epoch, barrier.Closed), At: now.UTC()}
}
