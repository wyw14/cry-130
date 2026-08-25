package permit

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/wyw14/cry-130/internal/model"
)

type State struct {
	WellID         model.ID  `json:"well_id"`
	CementRevision model.ID  `json:"cement_revision,omitempty"`
	BarrierEpoch   uint64    `json:"barrier_epoch"`
	PressureDatum  model.ID  `json:"pressure_datum,omitempty"`
	Circulation    bool      `json:"circulation"`
	Testing        bool      `json:"testing"`
	Revoked        bool      `json:"revoked"`
	Reason         string    `json:"reason,omitempty"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type Book struct {
	mu     sync.RWMutex
	states map[model.ID]State
	now    func() time.Time
}

func NewBook() *Book {
	return &Book{states: make(map[model.ID]State), now: time.Now}
}

func (book *Book) CommitCement(ctx context.Context, wellID, revision model.ID) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	if wellID.Empty() || revision.Empty() {
		return fmt.Errorf("cement permit ownership is incomplete")
	}
	book.mu.Lock()
	state := book.states[wellID]
	state.WellID = wellID
	state.CementRevision = revision
	state.UpdatedAt = book.now().UTC()
	book.states[wellID] = state
	book.mu.Unlock()
	return nil
}

func (book *Book) RevokeCement(ctx context.Context, wellID, revision model.ID) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	book.mu.Lock()
	state := book.states[wellID]
	if state.CementRevision == revision {
		state.CementRevision = ""
		state.Circulation = false
		state.Reason = "cement proof unavailable"
		state.UpdatedAt = book.now().UTC()
		book.states[wellID] = state
	}
	book.mu.Unlock()
	return nil
}

func (book *Book) Update(wellID model.ID, mutate func(*State) error) (State, error) {
	book.mu.Lock()
	defer book.mu.Unlock()
	state := book.states[wellID]
	state.WellID = wellID
	if err := mutate(&state); err != nil {
		return State{}, err
	}
	state.UpdatedAt = book.now().UTC()
	book.states[wellID] = state
	return state, nil
}

func (book *Book) Get(wellID model.ID) (State, bool) {
	book.mu.RLock()
	defer book.mu.RUnlock()
	state, ok := book.states[wellID]
	return state, ok
}

func (book *Book) Replace(state State) error {
	if state.WellID.Empty() {
		return fmt.Errorf("permit state well is required")
	}
	book.mu.Lock()
	book.states[state.WellID] = state
	book.mu.Unlock()
	return nil
}

func (book *Book) List() []State {
	book.mu.RLock()
	defer book.mu.RUnlock()
	items := make([]State, 0, len(book.states))
	for _, state := range book.states {
		items = append(items, state)
	}
	return items
}
