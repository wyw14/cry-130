package emergency

import (
	"context"
	"fmt"
	"time"

	"github.com/wyw14/cry-130/internal/bop"
	"github.com/wyw14/cry-130/internal/circulation"
	"github.com/wyw14/cry-130/internal/journal"
	"github.com/wyw14/cry-130/internal/model"
	"github.com/wyw14/cry-130/internal/separator"
)

type KillDriver interface {
	SetKillFlow(context.Context, model.ID, float64) error
}

type Coordinator struct {
	state       *State
	bop         *bop.Coordinator
	circulation *circulation.Controller
	separators  *separator.Recovery
	kill        KillDriver
	publisher   *journal.Publisher
	now         func() time.Time
}

func NewCoordinator(state *State, bopController *bop.Coordinator, circulationController *circulation.Controller, separators *separator.Recovery, kill KillDriver, publisher *journal.Publisher) *Coordinator {
	return &Coordinator{state: state, bop: bopController, circulation: circulationController, separators: separators, kill: kill, publisher: publisher, now: time.Now}
}

func (coordinator *Coordinator) Secure(ctx context.Context, wellID, operationID model.ID) (Incident, error) {
	incident := NewIncident(wellID, operationID, "well-control", coordinator.now())
	barrier, err := coordinator.bop.BeginClose(ctx, wellID, operationID)
	if err != nil {
		return Incident{}, err
	}
	incident.Results = append(incident.Results, barrier.Result(coordinator.now()))
	incident.Results = append(incident.Results, coordinator.separators.Result(wellID, coordinator.now()))
	incident.Status = Aggregate(incident.Results)
	incident.UpdatedAt = coordinator.now().UTC()
	if err := coordinator.state.Put(incident); err != nil {
		return Incident{}, err
	}
	if _, err := coordinator.publisher.Publish(ctx, wellID.String(), "emergency.updated", incident); err != nil {
		return Incident{}, err
	}
	return incident, nil
}

func (coordinator *Coordinator) Complete(ctx context.Context, incidentID model.ID, results ...model.ComponentResult) (Incident, error) {
	incident, ok := coordinator.state.Get(incidentID)
	if !ok {
		return Incident{}, fmt.Errorf("incident %s not found", incidentID)
	}
	incident.Results = append(incident.Results, results...)
	incident.Status = Aggregate(incident.Results)
	incident.UpdatedAt = coordinator.now().UTC()
	if err := coordinator.state.Put(incident); err != nil {
		return Incident{}, err
	}
	_, err := coordinator.publisher.Publish(ctx, incident.WellID.String(), "emergency.updated", incident)
	return incident, err
}

func (coordinator *Coordinator) Kill(ctx context.Context, wellID, operationID model.ID, flow float64) error {
	// Stop the retired circulation worker and wait for it to exit before
	// establishing the kill flow. Otherwise the mud-pump ramp keeps issuing
	// set-flow commands on the same standpipe while the kill pump takes over,
	// driving both pumps to conflicting setpoints.
	if err := coordinator.circulation.StopAndWait(ctx, operationID); err != nil {
		return fmt.Errorf("stop retired circulation worker: %w", err)
	}
	if err := coordinator.kill.SetKillFlow(ctx, wellID, flow); err != nil {
		return fmt.Errorf("set kill flow: %w", err)
	}
	_, err := coordinator.publisher.Publish(ctx, wellID.String(), "emergency.kill-flow", map[string]any{"operation_id": operationID, "flow": flow})
	return err
}

func (coordinator *Coordinator) Incidents() []Incident {
	return coordinator.state.List()
}

func (coordinator *Coordinator) State() *State {
	return coordinator.state
}
