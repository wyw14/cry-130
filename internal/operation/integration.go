package operation

import (
	"context"
	"fmt"

	"github.com/wyw14/cry-130/internal/model"
)

type Guard struct {
	book *StateBook
}

func NewGuard(book *StateBook) *Guard {
	return &Guard{book: book}
}

func (guard *Guard) Authorize(ctx context.Context, operationID, generation model.ID) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	operation, ok := guard.book.Get(operationID)
	if !ok {
		return fmt.Errorf("operation %s not found", operationID)
	}
	if !model.SameGeneration(operation.Generation, generation) {
		return fmt.Errorf("operation generation is stale")
	}
	if !operation.Active() {
		return fmt.Errorf("operation is no longer active")
	}
	return nil
}

func (guard *Guard) AllowsPressure(operationID model.ID) bool {
	operation, ok := guard.book.Get(operationID)
	return ok && operation.AllowsPressure()
}
