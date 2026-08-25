package operation

import (
	"context"
	"fmt"
	"time"

	"github.com/wyw14/cry-130/internal/journal"
	"github.com/wyw14/cry-130/internal/model"
	"github.com/wyw14/cry-130/internal/well"
)

type Coordinator struct {
	book      *StateBook
	wells     *well.Registry
	publisher *journal.Publisher
	now       func() time.Time
}

func NewCoordinator(book *StateBook, wells *well.Registry, publisher *journal.Publisher) *Coordinator {
	return &Coordinator{book: book, wells: wells, publisher: publisher, now: time.Now}
}

func (coordinator *Coordinator) Create(ctx context.Context, wellID model.ID, targetFlow, targetDepth float64) (model.Operation, error) {
	state, ok := coordinator.wells.Get(wellID)
	if !ok {
		return model.Operation{}, fmt.Errorf("well %s not found", wellID)
	}
	operation, err := model.NewOperation(wellID, targetFlow, targetDepth, coordinator.now())
	if err != nil {
		return model.Operation{}, err
	}
	if err := coordinator.book.Add(operation); err != nil {
		return model.Operation{}, err
	}
	if _, err := coordinator.wells.BindOperation(wellID, state.Generation, operation.ID, coordinator.now()); err != nil {
		return model.Operation{}, err
	}
	if _, err := coordinator.publisher.Publish(ctx, operation.ID.String(), "operation.created", operation); err != nil {
		return model.Operation{}, err
	}
	return operation, nil
}

func (coordinator *Coordinator) Move(ctx context.Context, id model.ID, phase model.OperationPhase, reason string) (model.Operation, error) {
	operation, err := coordinator.book.Transition(id, phase, reason, coordinator.now())
	if err != nil {
		return model.Operation{}, err
	}
	if phase == model.PhaseSuspended || phase == model.PhaseWellControl || phase == model.PhaseCompleted {
		done := coordinator.book.StopWorker(id)
		select {
		case <-done:
		case <-ctx.Done():
			return model.Operation{}, ctx.Err()
		}
	}
	if _, err := coordinator.publisher.Publish(ctx, id.String(), "operation.transitioned", operation); err != nil {
		return model.Operation{}, err
	}
	return operation, nil
}

func (coordinator *Coordinator) Suspend(ctx context.Context, id model.ID, reason string) (model.Operation, error) {
	return coordinator.Move(ctx, id, model.PhaseSuspended, reason)
}

func (coordinator *Coordinator) EnterWellControl(ctx context.Context, id model.ID, reason string) (model.Operation, error) {
	return coordinator.Move(ctx, id, model.PhaseWellControl, reason)
}

func (coordinator *Coordinator) Get(id model.ID) (model.Operation, bool) {
	return coordinator.book.Get(id)
}

func (coordinator *Coordinator) List() []model.Operation {
	return coordinator.book.List()
}

func (coordinator *Coordinator) StateBook() *StateBook {
	return coordinator.book
}
