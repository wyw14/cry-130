package sensor

import (
	"fmt"
	"time"

	"github.com/wyw14/cry-130/internal/model"
)

type Reading struct {
	WellID     model.ID  `json:"well_id"`
	SourceID   string    `json:"source_id"`
	Datum      model.ID  `json:"datum"`
	Pressure   float64   `json:"pressure"`
	ObservedAt time.Time `json:"observed_at"`
}

type Receiver struct {
	minimum float64
	maximum float64
}

func NewReceiver(minimum, maximum float64) *Receiver {
	return &Receiver{minimum: minimum, maximum: maximum}
}

func (receiver *Receiver) Accept(reading Reading) (model.PressureEvidence, error) {
	if reading.WellID.Empty() || reading.SourceID == "" || reading.Datum.Empty() || reading.ObservedAt.IsZero() {
		return model.PressureEvidence{}, fmt.Errorf("pressure reading ownership is incomplete")
	}
	if reading.Pressure < receiver.minimum || reading.Pressure > receiver.maximum {
		return model.PressureEvidence{}, fmt.Errorf("pressure reading %.2f is outside calibrated range", reading.Pressure)
	}
	return model.PressureEvidence{ID: model.NewID("pressure"), WellID: reading.WellID, SourceID: reading.SourceID, Datum: reading.Datum, Value: reading.Pressure, ObservedAt: reading.ObservedAt.UTC(), Status: model.SignalReady}, nil
}

func (receiver *Receiver) DeriveBottomhole(source model.PressureEvidence, hydrostatic float64) (model.PressureEvidence, error) {
	if !source.Usable() {
		return model.PressureEvidence{}, fmt.Errorf("source pressure is not usable")
	}
	if hydrostatic < 0 {
		return model.PressureEvidence{}, fmt.Errorf("hydrostatic adjustment cannot be negative")
	}
	return model.PressureEvidence{ID: model.NewID("pressure"), WellID: source.WellID, SourceID: source.SourceID + ":bottomhole", DerivedFrom: source.RootSource(), Datum: source.Datum, Value: source.Value + hydrostatic, ObservedAt: source.ObservedAt, Status: model.SignalReady}, nil
}

func (receiver *Receiver) Range() (float64, float64) {
	return receiver.minimum, receiver.maximum
}
