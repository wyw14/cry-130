package service

import (
	"context"
	"fmt"

	"github.com/wyw14/cry-130/internal/model"
)

type RecoveryStatus struct {
	Ready               bool     `json:"ready"`
	Wells               int      `json:"wells"`
	Operations          int      `json:"operations"`
	BarriersLoaded      bool     `json:"barriers_loaded"`
	CirculationStarted  bool     `json:"circulation_started"`
	SuspendedOperations int      `json:"suspended_operations"`
	Phases              []string `json:"phases"`
}

func (runtime *Runtime) RecoveryStatus() RecoveryStatus {
	barriersLoaded := runtime.bopRecovery.Complete()
	return RecoveryStatus{Ready: runtime.Ready(), Wells: runtime.wells.Count(), Operations: len(runtime.operations.List()), BarriersLoaded: barriersLoaded, CirculationStarted: barriersLoaded && runtime.Ready(), SuspendedOperations: len(runtime.operationRecovery.Suspended()), Phases: runtime.RecoveryPhases()}
}

func (runtime *Runtime) RecoverOperation(ctx context.Context, operationID model.ID) error {
	if err := runtime.RequireReady(); err != nil {
		return err
	}
	operationState, ok := runtime.operations.Get(operationID)
	if !ok {
		return fmt.Errorf("operation %s not found", operationID)
	}
	if operationState.Phase == model.PhaseWellControl {
		return nil
	}
	if operationState.Phase == model.PhaseSuspended && !runtime.operationRecovery.CanResume(operationID) {
		return fmt.Errorf("suspended operation cannot resume")
	}
	if runtime.bopInterlock.Closed(operationState.WellID) {
		return fmt.Errorf("restored barrier blocks operation recovery")
	}
	if !runtime.circulationRecovery.SafeToStart(operationState.WellID) {
		return fmt.Errorf("restored circulation evidence is unsafe")
	}
	return nil
}

func (runtime *Runtime) Shutdown(ctx context.Context) error {
	for _, operationState := range runtime.operations.List() {
		if operationState.Active() {
			if err := runtime.circulation.Suspend(ctx, operationState.ID); err != nil {
				return err
			}
		}
	}
	runtime.mu.Lock()
	runtime.started = false
	runtime.mu.Unlock()
	return nil
}

func (runtime *Runtime) JournalPath() string {
	return runtime.journal.Path()
}
