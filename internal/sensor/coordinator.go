package sensor

import (
	"context"
	"fmt"
	"time"

	"github.com/wyw14/cry-130/internal/journal"
	"github.com/wyw14/cry-130/internal/model"
)

type Coordinator struct {
	receiver  *Receiver
	state     *State
	publisher *journal.Publisher
	limit     int
	now       func() time.Time
}

func NewCoordinator(receiver *Receiver, state *State, publisher *journal.Publisher, limit int) *Coordinator {
	return &Coordinator{receiver: receiver, state: state, publisher: publisher, limit: limit, now: time.Now}
}

func (coordinator *Coordinator) Observe(ctx context.Context, reading Reading) (model.PressureEvidence, error) {
	evidence, err := coordinator.receiver.Accept(reading)
	if err != nil {
		return model.PressureEvidence{}, err
	}
	window, err := coordinator.state.Add(evidence, coordinator.limit)
	if err != nil {
		return model.PressureEvidence{}, err
	}
	if _, err := coordinator.publisher.Publish(ctx, reading.WellID.String(), "sensor.pressure-window", window); err != nil {
		return model.PressureEvidence{}, err
	}
	return evidence, nil
}

func (coordinator *Coordinator) ObserveWithEstimate(ctx context.Context, reading Reading, hydrostatic float64) ([]model.PressureEvidence, error) {
	raw, err := coordinator.Observe(ctx, reading)
	if err != nil {
		return nil, err
	}
	estimate, err := coordinator.receiver.DeriveBottomhole(raw, hydrostatic)
	if err != nil {
		return nil, err
	}
	return []model.PressureEvidence{raw, estimate}, nil
}

func (coordinator *Coordinator) ReviseDatum(ctx context.Context, wellID model.ID) (Window, error) {
	if wellID.Empty() {
		return Window{}, fmt.Errorf("well id is required")
	}
	window := coordinator.state.ReviseDatum(wellID, model.NewID("datum"), coordinator.now())
	if _, err := coordinator.publisher.Publish(ctx, wellID.String(), "sensor.datum-revised", window); err != nil {
		return Window{}, err
	}
	return window, nil
}

func (coordinator *Coordinator) Stable(wellID model.ID, minimumSamples int, tolerance float64) bool {
	window, ok := coordinator.state.Window(wellID)
	if !ok || len(window.Samples) < minimumSamples {
		return false
	}
	minimum := window.Samples[0].Value
	maximum := minimum
	for _, sample := range window.Samples {
		if sample.Datum != window.Datum || !sample.Usable() {
			return false
		}
		if sample.Value < minimum {
			minimum = sample.Value
		}
		if sample.Value > maximum {
			maximum = sample.Value
		}
	}
	return maximum-minimum <= tolerance
}

func (coordinator *Coordinator) Register(replayer *journal.Replayer) error {
	if err := replayer.Register("sensor.pressure-window", coordinator.applyWindow); err != nil {
		return err
	}
	return replayer.Register("sensor.datum-revised", coordinator.applyWindow)
}

func (coordinator *Coordinator) applyWindow(ctx context.Context, event journal.Event) error {
	window, err := journal.Decode[Window](event)
	if err != nil {
		return err
	}
	return coordinator.state.Replace(window)
}

func (coordinator *Coordinator) Window(wellID model.ID) (Window, bool) {
	return coordinator.state.Window(wellID)
}

func (coordinator *Coordinator) Range() (float64, float64) {
	return coordinator.receiver.Range()
}
