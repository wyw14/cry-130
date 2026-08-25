package well

import (
	"fmt"
	"time"

	"github.com/wyw14/cry-130/internal/model"
)

func (registry *Registry) BindOperation(wellID, generation, operationID model.ID, now time.Time) (State, error) {
	if operationID.Empty() {
		return State{}, fmt.Errorf("operation id is required")
	}
	return registry.Update(wellID, generation, func(state *State) error {
		if state.BarrierClosed {
			return fmt.Errorf("well barrier is closed")
		}
		state.OperationID = operationID
		return nil
	}, now)
}

func (registry *Registry) CloseBarrier(wellID, generation model.ID, epoch uint64, now time.Time) (State, error) {
	if epoch == 0 {
		return State{}, fmt.Errorf("barrier epoch is required")
	}
	return registry.Update(wellID, generation, func(state *State) error {
		if epoch < state.BarrierEpoch {
			return fmt.Errorf("barrier epoch is stale")
		}
		state.BarrierClosed = true
		state.BarrierEpoch = epoch
		state.CirculationFlow = 0
		return nil
	}, now)
}

func (registry *Registry) OpenBarrier(wellID, generation model.ID, epoch uint64, now time.Time) (State, error) {
	return registry.Update(wellID, generation, func(state *State) error {
		if epoch <= state.BarrierEpoch {
			return fmt.Errorf("barrier open epoch must advance")
		}
		state.BarrierClosed = false
		state.BarrierEpoch = epoch
		return nil
	}, now)
}

func (registry *Registry) SetFlow(wellID, generation model.ID, flow float64, now time.Time) (State, error) {
	if flow < 0 {
		return State{}, fmt.Errorf("circulation flow cannot be negative")
	}
	return registry.Update(wellID, generation, func(state *State) error {
		if state.BarrierClosed && flow > 0 {
			return fmt.Errorf("closed barrier blocks circulation")
		}
		state.CirculationFlow = flow
		return nil
	}, now)
}

func (registry *Registry) AdvanceGeneration(wellID, current model.ID, now time.Time) (State, error) {
	return registry.Update(wellID, current, func(state *State) error {
		state.Generation = model.NewID("well-generation")
		state.OperationID = ""
		state.InjectionLease = ""
		state.CirculationFlow = 0
		return nil
	}, now)
}
