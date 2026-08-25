package circulation

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/wyw14/cry-130/internal/model"
)

type Worker struct {
	operationID model.ID
	generation  model.ID
	cancel      context.CancelFunc
	done        chan struct{}
}

type Controller struct {
	mu       sync.Mutex
	state    *State
	workers  map[model.ID]*Worker
	interval time.Duration
	now      func() time.Time
}

func NewController(state *State, interval time.Duration) *Controller {
	if interval <= 0 {
		interval = 10 * time.Millisecond
	}
	return &Controller{state: state, workers: make(map[model.ID]*Worker), interval: interval, now: time.Now}
}

func (controller *Controller) StartRamp(ctx context.Context, wellID, operationID, generation model.ID, target, step float64) (<-chan struct{}, error) {
	if wellID.Empty() || operationID.Empty() || generation.Empty() {
		return nil, fmt.Errorf("ramp ownership is incomplete")
	}
	if target <= 0 || step <= 0 {
		return nil, fmt.Errorf("positive target and step are required")
	}
	controller.mu.Lock()
	if _, exists := controller.workers[operationID]; exists {
		controller.mu.Unlock()
		return nil, fmt.Errorf("operation ramp already exists")
	}
	workerContext, cancel := context.WithCancel(ctx)
	worker := &Worker{operationID: operationID, generation: generation, cancel: cancel, done: make(chan struct{})}
	controller.workers[operationID] = worker
	controller.mu.Unlock()
	go controller.run(workerContext, wellID, worker, target, step)
	return worker.done, nil
}

func (controller *Controller) run(ctx context.Context, wellID model.ID, worker *Worker, target, step float64) {
	defer close(worker.done)
	defer func() {
		controller.mu.Lock()
		delete(controller.workers, worker.operationID)
		controller.mu.Unlock()
	}()
	ticker := time.NewTicker(controller.interval)
	defer ticker.Stop()
	current := controller.state.Flow(wellID)
	for current < target {
		select {
		case <-ctx.Done():
			controller.state.SetFlow(wellID, 0)
			return
		case <-ticker.C:
			current += step
			if current > target {
				current = target
			}
			command, err := model.NewCommand(wellID, worker.operationID, 1, "mud-pump", "set-flow", current, controller.now())
			if err != nil {
				controller.state.SetCondition(wellID, model.SignalFailed)
				return
			}
			controller.state.Record(command)
		}
	}
	controller.state.SetCondition(wellID, model.SignalReady)
}

func (controller *Controller) Stop(operationID model.ID) <-chan struct{} {
	controller.mu.Lock()
	worker := controller.workers[operationID]
	controller.mu.Unlock()
	if worker == nil {
		done := make(chan struct{})
		close(done)
		return done
	}
	worker.cancel()
	return worker.done
}

func (controller *Controller) StopAndWait(ctx context.Context, operationID model.ID) error {
	done := controller.Stop(operationID)
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (controller *Controller) Active(operationID model.ID) bool {
	controller.mu.Lock()
	defer controller.mu.Unlock()
	_, ok := controller.workers[operationID]
	return ok
}

func (controller *Controller) State() *State {
	return controller.state
}
