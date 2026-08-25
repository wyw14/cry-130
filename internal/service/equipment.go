package service

import (
	"time"

	"github.com/wyw14/cry-130/internal/circulation"
	"github.com/wyw14/cry-130/internal/injection"
	"github.com/wyw14/cry-130/internal/model"
)

type EquipmentSnapshot struct {
	Wells          int                  `json:"wells"`
	Operations     int                  `json:"operations"`
	JournalEvents  int                  `json:"journal_events"`
	InjectionUsed  float64              `json:"injection_used"`
	InjectionFlows map[model.ID]float64 `json:"injection_flows"`
	Circulation    map[model.ID]float64 `json:"circulation"`
	KillFlows      map[model.ID]float64 `json:"kill_flows"`
	CommandCounts  map[model.ID]int     `json:"command_counts"`
	ActiveLeases   int                  `json:"active_leases"`
	SensorMinimum  float64              `json:"sensor_minimum"`
	SensorMaximum  float64              `json:"sensor_maximum"`
	CapturedAt     time.Time            `json:"captured_at"`
}

type InterlockSnapshot struct {
	WellID             model.ID           `json:"well_id"`
	BarrierClosed      bool               `json:"barrier_closed"`
	CirculationStatus  model.SignalStatus `json:"circulation_status"`
	CirculationAllowed bool               `json:"circulation_allowed"`
	InjectionFlow      float64            `json:"injection_flow"`
	PermitReason       string             `json:"permit_reason,omitempty"`
}

func (runtime *Runtime) Equipment() EquipmentSnapshot {
	circulationFlows := make(map[model.ID]float64)
	killFlows := make(map[model.ID]float64)
	commandCounts := make(map[model.ID]int)
	for _, state := range runtime.wells.List() {
		circulationFlows[state.ID] = runtime.circulation.Controller().State().Flow(state.ID)
		killFlows[state.ID] = runtime.killDriver.Setpoint(state.ID)
		commandCounts[state.ID] = len(runtime.circulation.Controller().State().Commands(state.ID))
	}
	minimum, maximum := runtime.sensors.Range()
	leases := injection.ActiveLeases(runtime.injection.Leases(), time.Now())
	used := runtime.injection.Used()
	if activeUsed := injection.TotalFlow(leases, time.Now()); activeUsed > used {
		used = activeUsed
	}
	return EquipmentSnapshot{Wells: runtime.wells.Count(), Operations: len(runtime.operations.List()), JournalEvents: runtime.publisher.Count(), InjectionUsed: used, InjectionFlows: runtime.injectionDriver.Snapshot(), Circulation: circulationFlows, KillFlows: killFlows, CommandCounts: commandCounts, ActiveLeases: len(leases), SensorMinimum: minimum, SensorMaximum: maximum, CapturedAt: time.Now().UTC()}
}

func (runtime *Runtime) Interlocks() []InterlockSnapshot {
	items := make([]InterlockSnapshot, 0, runtime.wells.Count())
	for _, state := range runtime.wells.List() {
		permitState, ok := runtime.permits.State(state.ID)
		condition := runtime.circulation.Controller().State().Condition(state.ID)
		status := circulation.Summarize([]model.ComponentResult{runtime.bopInterlock.Result(state.ID, time.Now()), {Component: "circulation", Status: condition, At: time.Now()}})
		item := InterlockSnapshot{WellID: state.ID, BarrierClosed: runtime.bopInterlock.Closed(state.ID), CirculationStatus: status, InjectionFlow: runtime.flowGate.ActiveFlow(state.ID)}
		if ok {
			item.CirculationAllowed = permitState.Circulation && !permitState.Revoked
			item.PermitReason = permitState.Reason
		}
		items = append(items, item)
	}
	return items
}

func (runtime *Runtime) Health() map[string]any {
	return map[string]any{"status": "ok", "ready": runtime.Ready(), "wells": runtime.wells.Count(), "events": runtime.publisher.Count(), "data_dir": runtime.DataDir(), "journal": runtime.JournalPath(), "time": time.Now().UTC()}
}

func (runtime *Runtime) BarrierResult(wellID model.ID) model.ComponentResult {
	return runtime.bopInterlock.Result(wellID, time.Now())
}
