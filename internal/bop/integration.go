package bop

import (
	"fmt"
	"time"

	"github.com/wyw14/cry-130/internal/model"
)

type Interlock struct {
	state *State
}

func NewInterlock(state *State) *Interlock {
	return &Interlock{state: state}
}

func (interlock *Interlock) AllowsFlow(wellID model.ID) error {
	barrier, ok := interlock.state.Get(wellID)
	if !ok {
		return nil
	}
	if barrier.Closed {
		return fmt.Errorf("well barrier is closed")
	}
	if barrier.Status == model.SignalFailed {
		return fmt.Errorf("well barrier status failed")
	}
	return nil
}

func (interlock *Interlock) Result(wellID model.ID, now time.Time) model.ComponentResult {
	barrier, ok := interlock.state.Get(wellID)
	if !ok {
		return model.ComponentResult{Component: "bop", Status: model.SignalReady, Detail: "no active barrier", At: now.UTC()}
	}
	return barrier.Result(now)
}

func (interlock *Interlock) Closed(wellID model.ID) bool {
	return interlock.state.Closed(wellID)
}
