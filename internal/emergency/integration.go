package emergency

import (
	"context"
	"fmt"
	"sync"

	"github.com/wyw14/cry-130/internal/journal"
	"github.com/wyw14/cry-130/internal/model"
)

type MemoryKillDriver struct {
	mu       sync.RWMutex
	setpoint map[model.ID]float64
}

func NewMemoryKillDriver() *MemoryKillDriver {
	return &MemoryKillDriver{setpoint: make(map[model.ID]float64)}
}

func (driver *MemoryKillDriver) SetKillFlow(ctx context.Context, wellID model.ID, flow float64) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	if wellID.Empty() || flow <= 0 {
		return fmt.Errorf("valid well and positive kill flow are required")
	}
	driver.mu.Lock()
	driver.setpoint[wellID] = flow
	driver.mu.Unlock()
	return nil
}

func (driver *MemoryKillDriver) Setpoint(wellID model.ID) float64 {
	driver.mu.RLock()
	defer driver.mu.RUnlock()
	return driver.setpoint[wellID]
}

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
	return replayer.Register("emergency.updated", recovery.apply)
}

func (recovery *Recovery) apply(ctx context.Context, event journal.Event) error {
	incident, err := journal.Decode[Incident](event)
	if err != nil {
		return err
	}
	return recovery.state.Put(incident)
}

func (recovery *Recovery) Active(wellID model.ID) []Incident {
	var active []Incident
	for _, incident := range recovery.state.List() {
		if incident.WellID == wellID && incident.Status != model.SignalReady {
			active = append(active, incident)
		}
	}
	return active
}
