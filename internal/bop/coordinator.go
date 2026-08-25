package bop

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/wyw14/cry-130/internal/journal"
	"github.com/wyw14/cry-130/internal/model"
)

type Coordinator struct {
	mu        sync.Mutex
	state     *State
	publisher *journal.Publisher
	now       func() time.Time
}

func NewCoordinator(state *State, publisher *journal.Publisher) *Coordinator {
	return &Coordinator{state: state, publisher: publisher, now: time.Now}
}

func (coordinator *Coordinator) BeginClose(ctx context.Context, wellID, operationID model.ID) (Barrier, error) {
	coordinator.mu.Lock()
	current, exists := coordinator.state.Get(wellID)
	epoch := uint64(1)
	if exists {
		epoch = current.Epoch + 1
	}
	command, err := model.NewCommand(wellID, operationID, epoch, "bop-shear-ram", "close", 0, coordinator.now())
	if err != nil {
		coordinator.mu.Unlock()
		return Barrier{}, err
	}
	barrier := Barrier{WellID: wellID, OperationID: operationID, Epoch: epoch, Command: command, Status: model.SignalPending}
	if exists {
		barrier.Command = current.Command
	}
	if err := coordinator.state.Put(barrier); err != nil {
		coordinator.mu.Unlock()
		return Barrier{}, err
	}
	coordinator.mu.Unlock()
	if _, err := coordinator.publisher.Publish(ctx, wellID.String(), "bop.close-commanded", barrier); err != nil {
		return Barrier{}, err
	}
	return barrier, nil
}

func (coordinator *Coordinator) ApplyAck(ctx context.Context, wellID model.ID, ack model.EquipmentAck) (Barrier, error) {
	coordinator.mu.Lock()
	barrier, ok := coordinator.state.Get(wellID)
	if !ok {
		coordinator.mu.Unlock()
		return Barrier{}, fmt.Errorf("barrier command not found")
	}
	if !barrier.Command.Matches(ack) || ack.State != "closed" {
		coordinator.mu.Unlock()
		return Barrier{}, fmt.Errorf("feedback does not belong to current barrier command")
	}
	barrier.Closed = true
	barrier.Status = model.SignalReady
	barrier.LastFeedback = ack.At.UTC()
	if err := coordinator.state.Put(barrier); err != nil {
		coordinator.mu.Unlock()
		return Barrier{}, err
	}
	coordinator.mu.Unlock()
	if _, err := coordinator.publisher.Publish(ctx, wellID.String(), "bop.closed", barrier); err != nil {
		return Barrier{}, err
	}
	return barrier, nil
}

func (coordinator *Coordinator) MarkTimeout(ctx context.Context, wellID model.ID) (Barrier, error) {
	coordinator.mu.Lock()
	barrier, ok := coordinator.state.Get(wellID)
	if !ok {
		coordinator.mu.Unlock()
		return Barrier{}, fmt.Errorf("barrier command not found")
	}
	barrier.Status = model.SignalFailed
	if err := coordinator.state.Put(barrier); err != nil {
		coordinator.mu.Unlock()
		return Barrier{}, err
	}
	coordinator.mu.Unlock()
	_, err := coordinator.publisher.Publish(ctx, wellID.String(), "bop.timeout", barrier)
	return barrier, err
}

func (coordinator *Coordinator) Barrier(wellID model.ID) (Barrier, bool) {
	return coordinator.state.Get(wellID)
}

func (coordinator *Coordinator) State() *State {
	return coordinator.state
}
