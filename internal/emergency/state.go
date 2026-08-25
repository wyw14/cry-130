package emergency

import (
	"fmt"
	"sync"
	"time"

	"github.com/wyw14/cry-130/internal/model"
)

type Incident struct {
	ID          model.ID                `json:"id"`
	WellID      model.ID                `json:"well_id"`
	OperationID model.ID                `json:"operation_id"`
	Kind        string                  `json:"kind"`
	Status      model.SignalStatus      `json:"status"`
	Results     []model.ComponentResult `json:"results"`
	StartedAt   time.Time               `json:"started_at"`
	UpdatedAt   time.Time               `json:"updated_at"`
}

type State struct {
	mu        sync.RWMutex
	incidents map[model.ID]Incident
}

func NewState() *State {
	return &State{incidents: make(map[model.ID]Incident)}
}

func (state *State) Put(incident Incident) error {
	if incident.ID.Empty() || incident.WellID.Empty() || incident.OperationID.Empty() || incident.Kind == "" {
		return fmt.Errorf("incident ownership is incomplete")
	}
	incident.Results = append([]model.ComponentResult(nil), incident.Results...)
	state.mu.Lock()
	state.incidents[incident.ID] = incident
	state.mu.Unlock()
	return nil
}

func (state *State) Get(id model.ID) (Incident, bool) {
	state.mu.RLock()
	defer state.mu.RUnlock()
	incident, ok := state.incidents[id]
	incident.Results = append([]model.ComponentResult(nil), incident.Results...)
	return incident, ok
}

func (state *State) List() []Incident {
	state.mu.RLock()
	defer state.mu.RUnlock()
	items := make([]Incident, 0, len(state.incidents))
	for _, incident := range state.incidents {
		incident.Results = append([]model.ComponentResult(nil), incident.Results...)
		items = append(items, incident)
	}
	return items
}

func NewIncident(wellID, operationID model.ID, kind string, now time.Time) Incident {
	return Incident{ID: model.NewID("incident"), WellID: wellID, OperationID: operationID, Kind: kind, Status: model.SignalPending, StartedAt: now.UTC(), UpdatedAt: now.UTC()}
}

func Aggregate(results []model.ComponentResult) model.SignalStatus {
	if len(results) == 0 {
		return model.SignalPending
	}
	return results[len(results)-1].Status
}
