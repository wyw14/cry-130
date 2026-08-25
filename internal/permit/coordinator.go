package permit

import (
	"context"
	"fmt"
	"time"

	"github.com/wyw14/cry-130/internal/journal"
	"github.com/wyw14/cry-130/internal/model"
)

type Decision struct {
	WellID      model.ID  `json:"well_id"`
	Allowed     bool      `json:"allowed"`
	Independent int       `json:"independent"`
	Sources     []string  `json:"sources"`
	Reason      string    `json:"reason"`
	At          time.Time `json:"at"`
}

type Coordinator struct {
	book      *Book
	publisher *journal.Publisher
	now       func() time.Time
}

func NewCoordinator(book *Book, publisher *journal.Publisher) *Coordinator {
	return &Coordinator{book: book, publisher: publisher, now: time.Now}
}

func (coordinator *Coordinator) EvaluatePressure(ctx context.Context, wellID model.ID, evidence []model.PressureEvidence, required int) (Decision, error) {
	if wellID.Empty() || required < 1 {
		return Decision{}, fmt.Errorf("well and required source count are required")
	}
	sources := make(map[string]struct{})
	for _, item := range evidence {
		if item.WellID != wellID || !item.Usable() {
			continue
		}
		sources[item.RootSource()] = struct{}{}
	}
	names := make([]string, 0, len(sources))
	for source := range sources {
		names = append(names, source)
	}
	decision := Decision{WellID: wellID, Independent: len(names), Sources: names, Allowed: len(names) >= required, At: coordinator.now().UTC()}
	if decision.Allowed {
		decision.Reason = "independent pressure quorum satisfied"
	} else {
		decision.Reason = "independent pressure quorum missing"
	}
	if _, err := coordinator.publisher.Publish(ctx, wellID.String(), "permit.pressure-evaluated", decision); err != nil {
		return Decision{}, err
	}
	return decision, nil
}

func (coordinator *Coordinator) GrantCirculation(ctx context.Context, wellID, cementRevision, datum model.ID, barrierEpoch uint64) (State, error) {
	if cementRevision.Empty() || datum.Empty() || barrierEpoch == 0 {
		return State{}, fmt.Errorf("permit evidence is incomplete")
	}
	state, err := coordinator.book.Update(wellID, func(state *State) error {
		if state.CementRevision != cementRevision {
			return fmt.Errorf("durable cement revision is unavailable")
		}
		if state.Revoked {
			return fmt.Errorf("permit is revoked")
		}
		state.BarrierEpoch = barrierEpoch
		state.PressureDatum = datum
		state.Circulation = true
		state.Reason = ""
		return nil
	})
	if err != nil {
		return State{}, err
	}
	if _, err := coordinator.publisher.Publish(ctx, wellID.String(), "permit.updated", state); err != nil {
		return State{}, err
	}
	return state, nil
}

func (coordinator *Coordinator) Revoke(ctx context.Context, wellID model.ID, reason string) (State, error) {
	state, err := coordinator.book.Update(wellID, func(state *State) error {
		state.Revoked = true
		state.Circulation = false
		state.Testing = false
		state.Reason = reason
		return nil
	})
	if err != nil {
		return State{}, err
	}
	_, err = coordinator.publisher.Publish(ctx, wellID.String(), "permit.updated", state)
	return state, err
}

func (coordinator *Coordinator) State(wellID model.ID) (State, bool) {
	return coordinator.book.Get(wellID)
}
