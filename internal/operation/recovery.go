package operation

import (
	"context"
	"fmt"

	"github.com/wyw14/cry-130/internal/journal"
	"github.com/wyw14/cry-130/internal/model"
)

type Recovery struct {
	book *StateBook
}

func NewRecovery(book *StateBook) *Recovery {
	return &Recovery{book: book}
}

func (recovery *Recovery) Register(replayer *journal.Replayer) error {
	if replayer == nil {
		return fmt.Errorf("journal replayer is required")
	}
	if err := replayer.Register("operation.created", recovery.apply); err != nil {
		return err
	}
	return replayer.Register("operation.transitioned", recovery.apply)
}

func (recovery *Recovery) apply(ctx context.Context, event journal.Event) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	operation, err := journal.Decode[model.Operation](event)
	if err != nil {
		return err
	}
	return recovery.book.Replace(operation)
}

func (recovery *Recovery) Suspended() []model.Operation {
	var suspended []model.Operation
	for _, operation := range recovery.book.List() {
		if operation.Phase == model.PhaseSuspended || operation.Phase == model.PhaseWellControl {
			suspended = append(suspended, operation)
		}
	}
	return suspended
}

func (recovery *Recovery) CanResume(id model.ID) bool {
	operation, ok := recovery.book.Get(id)
	return ok && operation.Phase == model.PhaseSuspended
}
