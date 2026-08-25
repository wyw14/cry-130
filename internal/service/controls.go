package service

import (
	"context"
	"fmt"
	"time"

	"github.com/wyw14/cry-130/internal/bop"
	"github.com/wyw14/cry-130/internal/cement"
	"github.com/wyw14/cry-130/internal/circulation"
	"github.com/wyw14/cry-130/internal/injection"
	"github.com/wyw14/cry-130/internal/journal"
	"github.com/wyw14/cry-130/internal/model"
	"github.com/wyw14/cry-130/internal/permit"
	"github.com/wyw14/cry-130/internal/separator"
	"github.com/wyw14/cry-130/internal/well"
)

type CementApprovalInput struct {
	WellID     model.ID `json:"well_id"`
	BondIndex  float64  `json:"bond_index"`
	Pressure   float64  `json:"pressure"`
	ApprovedBy string   `json:"approved_by"`
}

type CirculationPermitInput struct {
	WellID       model.ID `json:"well_id"`
	BarrierEpoch uint64   `json:"barrier_epoch"`
}

type InjectionInput struct {
	WellID     model.ID `json:"well_id"`
	Generation model.ID `json:"generation"`
	Flow       float64  `json:"flow"`
}

type SeparatorRouteInput struct {
	WellID   model.ID `json:"well_id"`
	Train    string   `json:"train"`
	Pressure float64  `json:"pressure"`
}

type SeparatorSwitchInput struct {
	WellID          model.ID `json:"well_id"`
	Standby         string   `json:"standby"`
	StandbyPressure float64  `json:"standby_pressure"`
}

type BOPAckInput struct {
	WellID    model.ID `json:"well_id"`
	CommandID model.ID `json:"command_id"`
	Epoch     uint64   `json:"epoch"`
	Device    string   `json:"device"`
	State     string   `json:"state"`
}

type KillInput struct {
	WellID      model.ID `json:"well_id"`
	OperationID model.ID `json:"operation_id"`
	Flow        float64  `json:"flow"`
}

func (runtime *Runtime) ApproveCement(ctx context.Context, input CementApprovalInput) (cement.Proof, error) {
	proof, err := runtime.cement.Approve(ctx, input.WellID, input.BondIndex, input.Pressure, input.ApprovedBy)
	if err != nil {
		return cement.Proof{}, err
	}
	verified, err := runtime.cement.Verify(proof.ID)
	if err != nil {
		return cement.Proof{}, err
	}
	if err := runtime.cementRegistry.Put(verified); err != nil {
		return cement.Proof{}, err
	}
	return verified, nil
}

func (runtime *Runtime) GrantCirculation(ctx context.Context, input CirculationPermitInput) (permit.State, error) {
	proof, ok := runtime.cementRegistry.Latest(input.WellID)
	if !ok || !runtime.cementRegistry.Approved(input.WellID, proof.Revision) {
		return permit.State{}, fmt.Errorf("verified cement proof is unavailable")
	}
	window, ok := runtime.sensors.Window(input.WellID)
	if !ok || window.Datum.Empty() {
		return permit.State{}, fmt.Errorf("pressure datum is unavailable")
	}
	state, err := runtime.permits.GrantCirculation(ctx, input.WellID, proof.Revision, window.Datum, input.BarrierEpoch)
	if err != nil {
		return permit.State{}, err
	}
	if err := runtime.permitInterlock.AllowsCirculation(input.WellID, input.BarrierEpoch, window.Datum); err != nil {
		return permit.State{}, err
	}
	return state, nil
}

func (runtime *Runtime) CheckRamp(wellID model.ID) error {
	return runtime.permitInterlock.AllowsRamp(wellID, runtime.circulation.Controller().State().Condition(wellID))
}

func (runtime *Runtime) ReserveInjectionFlow(ctx context.Context, input InjectionInput) (injection.Lease, error) {
	lease, err := runtime.ReserveInjection(ctx, input.WellID, input.Generation, input.Flow)
	if err != nil {
		return injection.Lease{}, err
	}
	if !lease.Owns(input.WellID, input.Generation, lease.Fence, time.Now()) {
		return injection.Lease{}, fmt.Errorf("injection lease ownership failed")
	}
	return lease, nil
}

func (runtime *Runtime) ConfigureSeparator(input SeparatorRouteInput) (separator.Route, error) {
	if err := runtime.separatorDriver.SetPressure(input.Train, input.Pressure); err != nil {
		return separator.Route{}, err
	}
	if err := runtime.separatorDriver.Connect(context.Background(), input.Train); err != nil {
		return separator.Route{}, err
	}
	if !runtime.separatorDriver.Connected(input.Train) {
		return separator.Route{}, fmt.Errorf("separator train did not connect")
	}
	if err := runtime.AddSeparatorRoute(input.WellID, input.Train, input.Pressure); err != nil {
		return separator.Route{}, err
	}
	route, ok := runtime.separators.Route(input.WellID)
	if !ok {
		return separator.Route{}, fmt.Errorf("separator route was not stored")
	}
	return route, nil
}

func (runtime *Runtime) SwitchSeparator(ctx context.Context, input SeparatorSwitchInput) (separator.Route, error) {
	if err := runtime.separatorDriver.SetPressure(input.Standby, input.StandbyPressure); err != nil {
		return separator.Route{}, err
	}
	return runtime.separators.Switch(ctx, input.WellID, input.Standby, runtime.separatorDriver)
}

func (runtime *Runtime) SeparatorPressure(ctx context.Context, train string) model.ComponentResult {
	return runtime.separators.ReadPressure(ctx, train, runtime.separatorDriver)
}

func (runtime *Runtime) ApplyBOPAck(ctx context.Context, input BOPAckInput) (bop.Barrier, error) {
	barrier, err := runtime.bop.ApplyAck(ctx, input.WellID, model.EquipmentAck{CommandID: input.CommandID, Epoch: input.Epoch, Device: input.Device, State: input.State, At: time.Now()})
	if err != nil {
		return bop.Barrier{}, err
	}
	state, ok := runtime.wells.Get(input.WellID)
	if !ok {
		return bop.Barrier{}, fmt.Errorf("well %s not found", input.WellID)
	}
	if _, err := runtime.wells.CloseBarrier(input.WellID, state.Generation, barrier.Epoch, time.Now()); err != nil {
		return bop.Barrier{}, err
	}
	return barrier, nil
}

func (runtime *Runtime) MarkBOPTimeout(ctx context.Context, wellID model.ID) (bop.Barrier, error) {
	return runtime.bop.MarkTimeout(ctx, wellID)
}

func (runtime *Runtime) StartKillFlow(ctx context.Context, input KillInput) error {
	return runtime.StartKill(ctx, input.WellID, input.OperationID, input.Flow)
}

func (runtime *Runtime) OpenWellBarrier(wellID model.ID, epoch uint64) (well.State, error) {
	state, ok := runtime.wells.Get(wellID)
	if !ok {
		return well.State{}, fmt.Errorf("well %s not found", wellID)
	}
	return runtime.wells.OpenBarrier(wellID, state.Generation, epoch, time.Now())
}

func (runtime *Runtime) AdvanceWellGeneration(wellID model.ID) (well.State, error) {
	state, ok := runtime.wells.Get(wellID)
	if !ok {
		return well.State{}, fmt.Errorf("well %s not found", wellID)
	}
	return runtime.wells.AdvanceGeneration(wellID, state.Generation, time.Now())
}

type EventStream struct {
	Stream         string          `json:"stream"`
	LatestRevision uint64          `json:"latest_revision"`
	Events         []journal.Event `json:"events"`
}

func (runtime *Runtime) Event(id string) (journal.Event, bool) {
	return runtime.publisher.Lookup(id)
}

func (runtime *Runtime) Events(stream string) EventStream {
	events := runtime.publisher.Events()
	if stream != "" {
		events = journal.FilterStream(events, stream)
	}
	return EventStream{Stream: stream, LatestRevision: journal.LatestRevision(events, stream), Events: events}
}

func (runtime *Runtime) ObserveReturns(ctx context.Context, sample circulation.FlowSample) (circulation.FlowEvidence, error) {
	return runtime.ObserveReturnFlow(ctx, sample)
}
