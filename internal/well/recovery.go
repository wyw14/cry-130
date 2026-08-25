package well

import (
	"context"
	"fmt"

	"github.com/wyw14/cry-130/internal/journal"
)

type Recovery struct {
	registry *Registry
}

func NewRecovery(registry *Registry) *Recovery {
	return &Recovery{registry: registry}
}

func (recovery *Recovery) Register(replayer *journal.Replayer) error {
	if replayer == nil {
		return fmt.Errorf("journal replayer is required")
	}
	if err := replayer.Register("well.created", recovery.applyState); err != nil {
		return err
	}
	if err := replayer.Register("well.updated", recovery.applyState); err != nil {
		return err
	}
	return replayer.Register("well.barrier", recovery.applyState)
}

func (recovery *Recovery) applyState(ctx context.Context, event journal.Event) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	state, err := journal.Decode[State](event)
	if err != nil {
		return err
	}
	return recovery.registry.Replace(state)
}

func (recovery *Recovery) Snapshot() []State {
	return recovery.registry.List()
}

func (recovery *Recovery) Ready() bool {
	for _, state := range recovery.registry.List() {
		if state.ID.Empty() || state.Generation.Empty() {
			return false
		}
	}
	return true
}
