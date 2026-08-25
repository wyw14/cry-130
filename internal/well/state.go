package well

import (
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/wyw14/cry-130/internal/model"
)

type State struct {
	ID              model.ID  `json:"id"`
	Name            string    `json:"name"`
	Generation      model.ID  `json:"generation"`
	OperationID     model.ID  `json:"operation_id,omitempty"`
	BarrierClosed   bool      `json:"barrier_closed"`
	BarrierEpoch    uint64    `json:"barrier_epoch"`
	InjectionLease  model.ID  `json:"injection_lease,omitempty"`
	SeparatorRoute  string    `json:"separator_route,omitempty"`
	CirculationFlow float64   `json:"circulation_flow"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type Registry struct {
	mu    sync.RWMutex
	wells map[model.ID]State
}

func NewRegistry() *Registry {
	return &Registry{wells: make(map[model.ID]State)}
}

func (registry *Registry) Create(name string, now time.Time) (State, error) {
	if name == "" {
		return State{}, fmt.Errorf("well name is required")
	}
	state := State{ID: model.NewID("well"), Name: name, Generation: model.NewID("well-generation"), UpdatedAt: now.UTC()}
	registry.mu.Lock()
	registry.wells[state.ID] = state
	registry.mu.Unlock()
	return state, nil
}

func (registry *Registry) Get(id model.ID) (State, bool) {
	registry.mu.RLock()
	defer registry.mu.RUnlock()
	state, ok := registry.wells[id]
	return state, ok
}

func (registry *Registry) Update(id model.ID, expected model.ID, mutate func(*State) error, now time.Time) (State, error) {
	registry.mu.Lock()
	defer registry.mu.Unlock()
	state, ok := registry.wells[id]
	if !ok {
		return State{}, fmt.Errorf("well %s not found", id)
	}
	if !model.SameGeneration(state.Generation, expected) {
		return State{}, fmt.Errorf("well %s generation changed", id)
	}
	if mutate == nil {
		return State{}, fmt.Errorf("well mutation is required")
	}
	if err := mutate(&state); err != nil {
		return State{}, err
	}
	state.UpdatedAt = now.UTC()
	registry.wells[id] = state
	return state, nil
}

func (registry *Registry) List() []State {
	registry.mu.RLock()
	states := make([]State, 0, len(registry.wells))
	for _, state := range registry.wells {
		states = append(states, state)
	}
	registry.mu.RUnlock()
	sort.Slice(states, func(i, j int) bool { return states[i].Name < states[j].Name })
	return states
}

func (registry *Registry) Replace(state State) error {
	if state.ID.Empty() || state.Generation.Empty() {
		return fmt.Errorf("restored well is incomplete")
	}
	registry.mu.Lock()
	registry.wells[state.ID] = state
	registry.mu.Unlock()
	return nil
}

func (registry *Registry) Count() int {
	registry.mu.RLock()
	defer registry.mu.RUnlock()
	return len(registry.wells)
}
