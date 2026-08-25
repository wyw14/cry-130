package permit

import (
	"context"
	"fmt"

	"github.com/wyw14/cry-130/internal/journal"
	"github.com/wyw14/cry-130/internal/model"
)

type Interlock struct {
	book *Book
}

func NewInterlock(book *Book) *Interlock {
	return &Interlock{book: book}
}

func (interlock *Interlock) AllowsCirculation(wellID model.ID, barrierEpoch uint64, datum model.ID) error {
	state, ok := interlock.book.Get(wellID)
	if !ok {
		return fmt.Errorf("well permit is unavailable")
	}
	if state.Revoked || !state.Circulation {
		return fmt.Errorf("circulation permit is not active")
	}
	if state.BarrierEpoch != barrierEpoch || state.PressureDatum != datum {
		return fmt.Errorf("permit evidence generation changed")
	}
	if state.CementRevision.Empty() {
		return fmt.Errorf("durable cement proof is unavailable")
	}
	return nil
}

func (interlock *Interlock) AllowsRamp(wellID model.ID, condition model.SignalStatus) error {
	state, ok := interlock.book.Get(wellID)
	if !ok || state.Revoked || !state.Circulation {
		return fmt.Errorf("circulation is not permitted")
	}
	if condition != model.SignalReady {
		return fmt.Errorf("equipment condition %s blocks ramp", condition)
	}
	return nil
}

func (interlock *Interlock) Restore(replayer *journal.Replayer) error {
	if replayer == nil {
		return fmt.Errorf("journal replayer is required")
	}
	return replayer.Register("permit.updated", interlock.apply)
}

func (interlock *Interlock) apply(ctx context.Context, event journal.Event) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	state, err := journal.Decode[State](event)
	if err != nil {
		return err
	}
	return interlock.book.Replace(state)
}

func (interlock *Interlock) Book() *Book {
	return interlock.book
}
