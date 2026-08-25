package sensor

import (
	"fmt"
	"sync"
	"time"

	"github.com/wyw14/cry-130/internal/model"
)

type Window struct {
	WellID    model.ID                 `json:"well_id"`
	Datum     model.ID                 `json:"datum"`
	Samples   []model.PressureEvidence `json:"samples"`
	StartedAt time.Time                `json:"started_at"`
	UpdatedAt time.Time                `json:"updated_at"`
}

type State struct {
	mu      sync.RWMutex
	windows map[model.ID]Window
}

func NewState() *State {
	return &State{windows: make(map[model.ID]Window)}
}

func (state *State) Add(evidence model.PressureEvidence, limit int) (Window, error) {
	if !evidence.Usable() {
		return Window{}, fmt.Errorf("pressure evidence is not usable")
	}
	if limit < 2 {
		return Window{}, fmt.Errorf("pressure window limit must be at least two")
	}
	state.mu.Lock()
	window := state.windows[evidence.WellID]
	if window.Datum != evidence.Datum {
		window = Window{WellID: evidence.WellID, Datum: evidence.Datum, StartedAt: evidence.ObservedAt}
	}
	window.Samples = append(window.Samples, evidence)
	if len(window.Samples) > limit {
		window.Samples = append([]model.PressureEvidence(nil), window.Samples[len(window.Samples)-limit:]...)
		window.StartedAt = window.Samples[0].ObservedAt
	}
	window.UpdatedAt = evidence.ObservedAt
	state.windows[evidence.WellID] = window
	state.mu.Unlock()
	return copyWindow(window), nil
}

func (state *State) ReviseDatum(wellID, datum model.ID, now time.Time) Window {
	window := Window{WellID: wellID, Datum: datum, StartedAt: now.UTC(), UpdatedAt: now.UTC()}
	state.mu.Lock()
	state.windows[wellID] = window
	state.mu.Unlock()
	return window
}

func (state *State) Window(wellID model.ID) (Window, bool) {
	state.mu.RLock()
	defer state.mu.RUnlock()
	window, ok := state.windows[wellID]
	return copyWindow(window), ok
}

func (state *State) Replace(window Window) error {
	if window.WellID.Empty() || window.Datum.Empty() {
		return fmt.Errorf("pressure window is incomplete")
	}
	state.mu.Lock()
	state.windows[window.WellID] = copyWindow(window)
	state.mu.Unlock()
	return nil
}

func (state *State) List() []Window {
	state.mu.RLock()
	defer state.mu.RUnlock()
	items := make([]Window, 0, len(state.windows))
	for _, window := range state.windows {
		items = append(items, copyWindow(window))
	}
	return items
}

func copyWindow(window Window) Window {
	window.Samples = append([]model.PressureEvidence(nil), window.Samples...)
	return window
}
