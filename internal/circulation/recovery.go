package circulation

import (
	"context"
	"fmt"

	"github.com/wyw14/cry-130/internal/journal"
	"github.com/wyw14/cry-130/internal/model"
)

type Recovery struct {
	state    *State
	barriers func(model.ID) bool
}

func NewRecovery(state *State, barriers func(model.ID) bool) *Recovery {
	return &Recovery{state: state, barriers: barriers}
}

func (recovery *Recovery) Register(replayer *journal.Replayer) error {
	if replayer == nil {
		return fmt.Errorf("journal replayer is required")
	}
	return replayer.Register("circulation.flow-observed", recovery.applyEvidence)
}

func (recovery *Recovery) applyEvidence(ctx context.Context, event journal.Event) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	evidence, err := journal.Decode[FlowEvidence](event)
	if err != nil {
		return err
	}
	if recovery.barriers != nil && recovery.barriers(evidence.WellID) {
		recovery.state.SetFlow(evidence.WellID, 0)
		recovery.state.SetCondition(evidence.WellID, model.SignalFailed)
		return nil
	}
	recovery.state.SetCondition(evidence.WellID, evidence.Status)
	return nil
}

func (recovery *Recovery) SafeToStart(wellID model.ID) bool {
	if recovery.barriers != nil && recovery.barriers(wellID) {
		return false
	}
	return recovery.state.Condition(wellID) != model.SignalFailed
}

func (recovery *Recovery) State() *State {
	return recovery.state
}
