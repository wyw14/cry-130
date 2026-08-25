package service

import (
	"context"
	"fmt"
	"time"

	"github.com/wyw14/cry-130/internal/circulation"
	"github.com/wyw14/cry-130/internal/emergency"
	"github.com/wyw14/cry-130/internal/injection"
	"github.com/wyw14/cry-130/internal/model"
	"github.com/wyw14/cry-130/internal/permit"
	"github.com/wyw14/cry-130/internal/sensor"
	"github.com/wyw14/cry-130/internal/separator"
	"github.com/wyw14/cry-130/internal/well"
)

type CreateOperationInput struct {
	WellID      model.ID `json:"well_id"`
	TargetFlow  float64  `json:"target_flow"`
	TargetDepth float64  `json:"target_depth"`
}

type StartCirculationInput struct {
	OperationID model.ID `json:"operation_id"`
	Target      float64  `json:"target"`
	Step        float64  `json:"step"`
}

type PressureInput struct {
	WellID      model.ID `json:"well_id"`
	SourceID    string   `json:"source_id"`
	Datum       model.ID `json:"datum"`
	Pressure    float64  `json:"pressure"`
	Hydrostatic float64  `json:"hydrostatic"`
}

func (runtime *Runtime) CreateWell(ctx context.Context, name string) (well.State, error) {
	if err := runtime.RequireReady(); err != nil {
		return well.State{}, err
	}
	state, err := runtime.wells.Create(name, time.Now())
	if err != nil {
		return well.State{}, err
	}
	if _, err := runtime.publisher.Publish(ctx, state.ID.String(), "well.created", state); err != nil {
		return well.State{}, err
	}
	return state, nil
}

func (runtime *Runtime) CreateOperation(ctx context.Context, input CreateOperationInput) (model.Operation, error) {
	if err := runtime.RequireReady(); err != nil {
		return model.Operation{}, err
	}
	return runtime.operations.Create(ctx, input.WellID, input.TargetFlow, input.TargetDepth)
}

func (runtime *Runtime) StartCirculation(ctx context.Context, input StartCirculationInput) error {
	operationState, ok := runtime.operations.Get(input.OperationID)
	if !ok {
		return fmt.Errorf("operation %s not found", input.OperationID)
	}
	if err := runtime.bopInterlock.AllowsFlow(operationState.WellID); err != nil {
		return err
	}
	if _, err := runtime.operations.Move(ctx, input.OperationID, model.PhaseCirculating, "circulation requested"); err != nil {
		return err
	}
	workerContext, _, workerDone, err := runtime.NewOperationContext(ctx, input.OperationID)
	if err != nil {
		return err
	}
	rampDone, err := runtime.circulation.Start(workerContext, operationState.WellID, input.OperationID, operationState.Generation, input.Target, input.Step)
	if err != nil {
		close(workerDone)
		return err
	}
	go func() {
		<-rampDone
		close(workerDone)
	}()
	return nil
}

func (runtime *Runtime) SuspendOperation(ctx context.Context, operationID model.ID, reason string) (model.Operation, error) {
	if err := runtime.circulation.Suspend(ctx, operationID); err != nil {
		return model.Operation{}, err
	}
	return runtime.operations.Suspend(ctx, operationID, reason)
}

func (runtime *Runtime) ObservePressure(ctx context.Context, input PressureInput) ([]model.PressureEvidence, permit.Decision, error) {
	evidence, err := runtime.sensors.ObserveWithEstimate(ctx, sensor.Reading{WellID: input.WellID, SourceID: input.SourceID, Datum: input.Datum, Pressure: input.Pressure, ObservedAt: time.Now()}, input.Hydrostatic)
	if err != nil {
		return nil, permit.Decision{}, err
	}
	decision, err := runtime.permits.EvaluatePressure(ctx, input.WellID, evidence, 2)
	return evidence, decision, err
}

func (runtime *Runtime) ReviseDatum(ctx context.Context, wellID model.ID) (sensor.Window, error) {
	return runtime.sensors.ReviseDatum(ctx, wellID)
}

func (runtime *Runtime) ReserveInjection(ctx context.Context, wellID, generation model.ID, flow float64) (injection.Lease, error) {
	if err := runtime.bopInterlock.AllowsFlow(wellID); err != nil {
		return injection.Lease{}, err
	}
	lease, err := runtime.injection.Reserve(ctx, wellID, generation, flow)
	if err != nil {
		return injection.Lease{}, err
	}
	if err := runtime.flowGate.AllowsInjection(wellID, generation); err != nil {
		runtime.injection.Release(context.Background(), lease.ID)
		return injection.Lease{}, err
	}
	return lease, nil
}

func (runtime *Runtime) EnterEmergency(ctx context.Context, wellID, operationID model.ID) (emergency.Incident, error) {
	if _, err := runtime.operations.EnterWellControl(ctx, operationID, "well-control incident"); err != nil {
		return emergency.Incident{}, err
	}
	if _, err := runtime.permits.Revoke(ctx, wellID, "well-control incident"); err != nil {
		return emergency.Incident{}, err
	}
	return runtime.emergency.Secure(ctx, wellID, operationID)
}

func (runtime *Runtime) StartKill(ctx context.Context, wellID, operationID model.ID, flow float64) error {
	return runtime.emergency.Kill(ctx, wellID, operationID, flow)
}

func (runtime *Runtime) AddSeparatorRoute(wellID model.ID, train string, pressure float64) error {
	return runtime.separators.AddRoute(separator.NewRoute(wellID, train, pressure, time.Now()))
}

func (runtime *Runtime) ObserveReturnFlow(ctx context.Context, sample circulation.FlowSample) (circulation.FlowEvidence, error) {
	return runtime.circulation.Observe(ctx, sample)
}

func (runtime *Runtime) Operations() []model.Operation {
	return runtime.operations.List()
}

func (runtime *Runtime) Wells() []well.State {
	return runtime.wells.List()
}

func (runtime *Runtime) Incidents() []emergency.Incident {
	incidents := runtime.emergency.Incidents()
	for index := range incidents {
		incidents[index].Results = model.SortedResults(incidents[index].Results)
	}
	return incidents
}
