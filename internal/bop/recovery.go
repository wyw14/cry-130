package bop

import (
	"context"
	"fmt"

	"github.com/wyw14/cry-130/internal/journal"
)

type Recovery struct {
	state *State
}

func NewRecovery(state *State) *Recovery {
	return &Recovery{state: state}
}

func (recovery *Recovery) Register(replayer *journal.Replayer) error {
	if replayer == nil {
		return fmt.Errorf("journal replayer is required")
	}
	for _, kind := range []string{"bop.close-commanded", "bop.closed", "bop.timeout"} {
		if err := replayer.Register(kind, recovery.apply); err != nil {
			return err
		}
	}
	return nil
}

func (recovery *Recovery) apply(ctx context.Context, event journal.Event) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	barrier, err := journal.Decode[Barrier](event)
	if err != nil {
		return err
	}
	return recovery.state.Put(barrier)
}

func (recovery *Recovery) Complete() bool {
	for _, barrier := range recovery.state.List() {
		if barrier.Status == "" {
			return false
		}
	}
	return true
}

func (recovery *Recovery) State() *State {
	return recovery.state
}
