package model

import (
	"fmt"
	"strings"
	"time"
)

type OperationPhase string

const (
	PhasePrepared    OperationPhase = "prepared"
	PhaseCirculating OperationPhase = "circulating"
	PhaseDrilling    OperationPhase = "drilling"
	PhaseTesting     OperationPhase = "testing"
	PhaseSuspended   OperationPhase = "suspended"
	PhaseCompleted   OperationPhase = "completed"
	PhaseWellControl OperationPhase = "well-control"
)

type Operation struct {
	Identity
	WellID      ID             `json:"well_id"`
	Generation  ID             `json:"generation"`
	Phase       OperationPhase `json:"phase"`
	TargetFlow  float64        `json:"target_flow"`
	TargetDepth float64        `json:"target_depth"`
	UpdatedAt   time.Time      `json:"updated_at"`
	Reason      string         `json:"reason,omitempty"`
}

func NewOperation(wellID ID, targetFlow, targetDepth float64, now time.Time) (Operation, error) {
	if wellID.Empty() {
		return Operation{}, fmt.Errorf("well id is required")
	}
	if targetFlow <= 0 || targetDepth <= 0 {
		return Operation{}, fmt.Errorf("positive target flow and depth are required")
	}
	return Operation{
		Identity:    NewIdentity("operation", now),
		WellID:      wellID,
		Generation:  NewID("generation"),
		Phase:       PhasePrepared,
		TargetFlow:  targetFlow,
		TargetDepth: targetDepth,
		UpdatedAt:   now.UTC(),
	}, nil
}

func (operation Operation) Validate() error {
	if err := operation.Identity.Valid(); err != nil {
		return err
	}
	if operation.WellID.Empty() || operation.Generation.Empty() {
		return fmt.Errorf("well and generation are required")
	}
	if !ValidPhase(operation.Phase) {
		return fmt.Errorf("unknown operation phase %q", operation.Phase)
	}
	if operation.TargetFlow <= 0 || operation.TargetDepth <= 0 {
		return fmt.Errorf("operation targets must be positive")
	}
	return nil
}

func ValidPhase(phase OperationPhase) bool {
	switch phase {
	case PhasePrepared, PhaseCirculating, PhaseDrilling, PhaseTesting, PhaseSuspended, PhaseCompleted, PhaseWellControl:
		return true
	default:
		return false
	}
}

func CanTransition(from, to OperationPhase) bool {
	if from == PhaseWellControl {
		return false
	}
	if to == PhaseWellControl {
		return from != PhaseCompleted
	}
	switch from {
	case PhasePrepared:
		return to == PhaseCirculating || to == PhaseSuspended
	case PhaseCirculating:
		return to == PhaseDrilling || to == PhaseSuspended
	case PhaseDrilling:
		return to == PhaseTesting || to == PhaseSuspended
	case PhaseTesting:
		return to == PhaseCompleted || to == PhaseSuspended
	case PhaseSuspended:
		return to == PhaseCirculating || to == PhaseCompleted
	default:
		return false
	}
}

func (operation Operation) WithPhase(phase OperationPhase, reason string, now time.Time) (Operation, error) {
	if !CanTransition(operation.Phase, phase) {
		return Operation{}, fmt.Errorf("operation cannot move from %s to %s", operation.Phase, phase)
	}
	operation.Phase = phase
	operation.Reason = strings.TrimSpace(reason)
	operation.UpdatedAt = now.UTC()
	return operation, nil
}

func (operation Operation) Active() bool {
	return operation.Phase != PhaseCompleted && operation.Phase != PhaseWellControl
}

func (operation Operation) AllowsPressure() bool {
	return operation.Phase == PhaseCirculating || operation.Phase == PhaseDrilling || operation.Phase == PhaseTesting
}
