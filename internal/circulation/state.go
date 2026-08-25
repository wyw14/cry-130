package circulation

import (
	"fmt"
	"sync"
	"time"

	"github.com/wyw14/cry-130/internal/model"
)

type FlowSample struct {
	WellID     model.ID  `json:"well_id"`
	Source     string    `json:"source"`
	Flow       float64   `json:"flow"`
	Online     bool      `json:"online"`
	ObservedAt time.Time `json:"observed_at"`
}

type FlowEvidence struct {
	WellID     model.ID           `json:"well_id"`
	Source     string             `json:"source"`
	Samples    int                `json:"samples"`
	Minimum    float64            `json:"minimum"`
	Maximum    float64            `json:"maximum"`
	Continuous bool               `json:"continuous"`
	Stable     bool               `json:"stable"`
	Status     model.SignalStatus `json:"status"`
}

type State struct {
	mu         sync.RWMutex
	flow       map[model.ID]float64
	commands   map[model.ID][]model.EquipmentCommand
	conditions map[model.ID]model.SignalStatus
}

func NewState() *State {
	return &State{flow: make(map[model.ID]float64), commands: make(map[model.ID][]model.EquipmentCommand), conditions: make(map[model.ID]model.SignalStatus)}
}

func (state *State) SetFlow(wellID model.ID, flow float64) error {
	if wellID.Empty() || flow < 0 {
		return fmt.Errorf("valid well and nonnegative flow are required")
	}
	state.mu.Lock()
	state.flow[wellID] = flow
	state.mu.Unlock()
	return nil
}

func (state *State) Flow(wellID model.ID) float64 {
	state.mu.RLock()
	defer state.mu.RUnlock()
	return state.flow[wellID]
}

func (state *State) Record(command model.EquipmentCommand) {
	state.mu.Lock()
	state.commands[command.WellID] = append(state.commands[command.WellID], command)
	state.flow[command.WellID] = command.Setpoint
	state.mu.Unlock()
}

func (state *State) Commands(wellID model.ID) []model.EquipmentCommand {
	state.mu.RLock()
	defer state.mu.RUnlock()
	return append([]model.EquipmentCommand(nil), state.commands[wellID]...)
}

func (state *State) SetCondition(wellID model.ID, status model.SignalStatus) {
	state.mu.Lock()
	state.conditions[wellID] = status
	state.mu.Unlock()
}

func (state *State) Condition(wellID model.ID) model.SignalStatus {
	state.mu.RLock()
	defer state.mu.RUnlock()
	status, ok := state.conditions[wellID]
	if !ok {
		return model.SignalPending
	}
	return status
}

func Summarize(results []model.ComponentResult) model.SignalStatus {
	return model.WorstStatus(results)
}

func Evidence(samples []FlowSample, maxGap time.Duration, tolerance float64) FlowEvidence {
	result := FlowEvidence{Status: model.SignalPending}
	if len(samples) == 0 {
		return result
	}
	result.WellID = samples[0].WellID
	result.Source = samples[0].Source
	result.Minimum = samples[0].Flow
	result.Maximum = samples[0].Flow
	result.Continuous = true
	for index, sample := range samples {
		if sample.WellID != result.WellID || sample.Source != result.Source || !sample.Online {
			result.Continuous = false
		}
		if index > 0 && sample.ObservedAt.Sub(samples[index-1].ObservedAt) > maxGap {
			result.Continuous = false
		}
		if sample.Flow < result.Minimum {
			result.Minimum = sample.Flow
		}
		if sample.Flow > result.Maximum {
			result.Maximum = sample.Flow
		}
	}
	result.Samples = len(samples)
	result.Stable = result.Continuous && len(samples) >= 3 && result.Maximum-result.Minimum <= tolerance
	if result.Stable {
		result.Status = model.SignalReady
	}
	return result
}
