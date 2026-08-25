package model

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

type SignalStatus string

const (
	SignalReady   SignalStatus = "ready"
	SignalPending SignalStatus = "pending"
	SignalFailed  SignalStatus = "failed"
)

type EquipmentCommand struct {
	ID          ID        `json:"id"`
	WellID      ID        `json:"well_id"`
	OperationID ID        `json:"operation_id"`
	Epoch       uint64    `json:"epoch"`
	Device      string    `json:"device"`
	Action      string    `json:"action"`
	Setpoint    float64   `json:"setpoint,omitempty"`
	IssuedAt    time.Time `json:"issued_at"`
}

type EquipmentAck struct {
	CommandID ID        `json:"command_id"`
	Epoch     uint64    `json:"epoch"`
	Device    string    `json:"device"`
	State     string    `json:"state"`
	At        time.Time `json:"at"`
}

type PressureEvidence struct {
	ID          ID           `json:"id"`
	WellID      ID           `json:"well_id"`
	SourceID    string       `json:"source_id"`
	DerivedFrom string       `json:"derived_from,omitempty"`
	Datum       ID           `json:"datum"`
	Value       float64      `json:"value"`
	ObservedAt  time.Time    `json:"observed_at"`
	Status      SignalStatus `json:"status"`
}

type ComponentResult struct {
	Component string       `json:"component"`
	Status    SignalStatus `json:"status"`
	Detail    string       `json:"detail,omitempty"`
	At        time.Time    `json:"at"`
}

func NewCommand(wellID, operationID ID, epoch uint64, device, action string, setpoint float64, now time.Time) (EquipmentCommand, error) {
	if wellID.Empty() || operationID.Empty() || epoch == 0 {
		return EquipmentCommand{}, fmt.Errorf("command ownership is incomplete")
	}
	device = strings.TrimSpace(device)
	action = strings.TrimSpace(action)
	if device == "" || action == "" {
		return EquipmentCommand{}, fmt.Errorf("device and action are required")
	}
	return EquipmentCommand{ID: NewID("command"), WellID: wellID, OperationID: operationID, Epoch: epoch, Device: device, Action: action, Setpoint: setpoint, IssuedAt: now.UTC()}, nil
}

func (command EquipmentCommand) Matches(ack EquipmentAck) bool {
	return command.ID == ack.CommandID && command.Epoch == ack.Epoch && command.Device == ack.Device
}

func (evidence PressureEvidence) RootSource() string {
	if strings.TrimSpace(evidence.DerivedFrom) != "" {
		return strings.TrimSpace(evidence.DerivedFrom)
	}
	return strings.TrimSpace(evidence.SourceID)
}

func (evidence PressureEvidence) Usable() bool {
	return !evidence.WellID.Empty() && !evidence.Datum.Empty() && evidence.Status == SignalReady && evidence.RootSource() != "" && !evidence.ObservedAt.IsZero()
}

func WorstStatus(results []ComponentResult) SignalStatus {
	status := SignalReady
	for _, result := range results {
		if result.Status == SignalFailed {
			return SignalFailed
		}
		if result.Status == SignalPending {
			status = SignalPending
		}
	}
	return status
}

func SortedResults(results []ComponentResult) []ComponentResult {
	copyOf := append([]ComponentResult(nil), results...)
	sort.Slice(copyOf, func(i, j int) bool {
		if copyOf[i].Component == copyOf[j].Component {
			return copyOf[i].At.Before(copyOf[j].At)
		}
		return copyOf[i].Component < copyOf[j].Component
	})
	return copyOf
}
