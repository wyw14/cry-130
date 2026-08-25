package operation

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/wyw14/cry-130/internal/model"
)

type StateBook struct {
	mu         sync.RWMutex
	operations map[model.ID]model.Operation
	cancel     map[model.ID]context.CancelFunc
	finished   map[model.ID]chan struct{}
}

func NewStateBook() *StateBook {
	return &StateBook{operations: make(map[model.ID]model.Operation), cancel: make(map[model.ID]context.CancelFunc), finished: make(map[model.ID]chan struct{})}
}

func (book *StateBook) Add(operation model.Operation) error {
	if err := operation.Validate(); err != nil {
		return err
	}
	book.mu.Lock()
	defer book.mu.Unlock()
	if _, exists := book.operations[operation.ID]; exists {
		return fmt.Errorf("operation %s already exists", operation.ID)
	}
	book.operations[operation.ID] = operation
	return nil
}

func (book *StateBook) Get(id model.ID) (model.Operation, bool) {
	book.mu.RLock()
	defer book.mu.RUnlock()
	operation, ok := book.operations[id]
	return operation, ok
}

func (book *StateBook) Replace(operation model.Operation) error {
	if err := operation.Validate(); err != nil {
		return err
	}
	book.mu.Lock()
	book.operations[operation.ID] = operation
	book.mu.Unlock()
	return nil
}

func (book *StateBook) Transition(id model.ID, phase model.OperationPhase, reason string, now time.Time) (model.Operation, error) {
	book.mu.Lock()
	defer book.mu.Unlock()
	current, ok := book.operations[id]
	if !ok {
		return model.Operation{}, fmt.Errorf("operation %s not found", id)
	}
	next, err := current.WithPhase(phase, reason, now)
	if err != nil {
		return model.Operation{}, err
	}
	book.operations[id] = next
	return next, nil
}

func (book *StateBook) AttachWorker(id model.ID, cancel context.CancelFunc, finished chan struct{}) error {
	if cancel == nil || finished == nil {
		return fmt.Errorf("worker controls are required")
	}
	book.mu.Lock()
	defer book.mu.Unlock()
	if _, ok := book.operations[id]; !ok {
		return fmt.Errorf("operation %s not found", id)
	}
	book.cancel[id] = cancel
	book.finished[id] = finished
	return nil
}

func (book *StateBook) StopWorker(id model.ID) <-chan struct{} {
	book.mu.Lock()
	cancel := book.cancel[id]
	done := book.finished[id]
	delete(book.cancel, id)
	delete(book.finished, id)
	book.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done == nil {
		closed := make(chan struct{})
		close(closed)
		return closed
	}
	return done
}

func (book *StateBook) List() []model.Operation {
	book.mu.RLock()
	defer book.mu.RUnlock()
	items := make([]model.Operation, 0, len(book.operations))
	for _, operation := range book.operations {
		items = append(items, operation)
	}
	return items
}
