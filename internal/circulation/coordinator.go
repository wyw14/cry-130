package circulation

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/wyw14/cry-130/internal/journal"
	"github.com/wyw14/cry-130/internal/model"
	"github.com/wyw14/cry-130/internal/operation"
)

type Coordinator struct {
	controller *Controller
	guard      *operation.Guard
	publisher  *journal.Publisher
	mu         sync.Mutex
	windows    map[model.ID][]FlowSample
	maxGap     time.Duration
	tolerance  float64
}

func NewCoordinator(controller *Controller, guard *operation.Guard, publisher *journal.Publisher, maxGap time.Duration, tolerance float64) *Coordinator {
	return &Coordinator{controller: controller, guard: guard, publisher: publisher, windows: make(map[model.ID][]FlowSample), maxGap: maxGap, tolerance: tolerance}
}

func (coordinator *Coordinator) Start(ctx context.Context, wellID, operationID, generation model.ID, target, step float64) (<-chan struct{}, error) {
	if err := coordinator.guard.Authorize(ctx, operationID, generation); err != nil {
		return nil, err
	}
	if !coordinator.guard.AllowsPressure(operationID) {
		return nil, fmt.Errorf("operation phase does not allow circulation pressure")
	}
	done, err := coordinator.controller.StartRamp(ctx, wellID, operationID, generation, target, step)
	if err != nil {
		return nil, err
	}
	_, err = coordinator.publisher.Publish(ctx, operationID.String(), "circulation.started", map[string]any{"well_id": wellID, "target": target, "generation": generation})
	if err != nil {
		coordinator.controller.Stop(operationID)
		return nil, err
	}
	return done, nil
}

func (coordinator *Coordinator) Suspend(ctx context.Context, operationID model.ID) error {
	if err := coordinator.controller.StopAndWait(ctx, operationID); err != nil {
		return err
	}
	_, err := coordinator.publisher.Publish(ctx, operationID.String(), "circulation.stopped", map[string]any{"operation_id": operationID})
	return err
}

func (coordinator *Coordinator) Observe(ctx context.Context, sample FlowSample) (FlowEvidence, error) {
	if sample.WellID.Empty() || sample.Source == "" || sample.ObservedAt.IsZero() {
		return FlowEvidence{}, fmt.Errorf("flow sample is incomplete")
	}
	coordinator.mu.Lock()
	window := coordinator.windows[sample.WellID]
	if !sample.Online || len(window) > 0 && sample.ObservedAt.Sub(window[len(window)-1].ObservedAt) > coordinator.maxGap {
		window = nil
	}
	window = append(window, sample)
	if len(window) > 12 {
		window = append([]FlowSample(nil), window[len(window)-12:]...)
	}
	coordinator.windows[sample.WellID] = window
	evidence := Evidence(window, coordinator.maxGap, coordinator.tolerance)
	coordinator.mu.Unlock()
	coordinator.controller.state.SetCondition(sample.WellID, evidence.Status)
	if _, err := coordinator.publisher.Publish(ctx, sample.WellID.String(), "circulation.flow-observed", evidence); err != nil {
		return FlowEvidence{}, err
	}
	return evidence, nil
}

func (coordinator *Coordinator) Window(wellID model.ID) []FlowSample {
	coordinator.mu.Lock()
	defer coordinator.mu.Unlock()
	return append([]FlowSample(nil), coordinator.windows[wellID]...)
}

func (coordinator *Coordinator) Controller() *Controller {
	return coordinator.controller
}
