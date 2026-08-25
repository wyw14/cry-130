package emergency

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/wyw14/cry-130/internal/bop"
	"github.com/wyw14/cry-130/internal/circulation"
	"github.com/wyw14/cry-130/internal/journal"
	"github.com/wyw14/cry-130/internal/model"
	"github.com/wyw14/cry-130/internal/separator"
)

type delayedKillDriver struct {
	state       *circulation.State
	wellID      model.ID
	countAtCall int
}

func (driver *delayedKillDriver) SetKillFlow(context.Context, model.ID, float64) error {
	driver.countAtCall = len(driver.state.Commands(driver.wellID))
	time.Sleep(20 * time.Millisecond)
	return nil
}

func TestEmergencyKillStopsRetiredCirculationWorker(t *testing.T) {
	store, err := journal.Open(filepath.Join(t.TempDir(), "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	publisher := journal.NewPublisher(store)
	circulationState := circulation.NewState()
	controller := circulation.NewController(circulationState, time.Millisecond)
	wellID := model.NewID("well")
	operationID := model.NewID("operation")
	if _, err := controller.StartRamp(context.Background(), wellID, operationID, model.NewID("generation"), 1000, 1); err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * time.Millisecond)
	routes := separator.NewRoutes()
	if err := routes.Put(separator.NewRoute(wellID, "train-1", 100, time.Now())); err != nil {
		t.Fatal(err)
	}
	driver := &delayedKillDriver{state: circulationState, wellID: wellID}
	coordinator := NewCoordinator(NewState(), bop.NewCoordinator(bop.NewState(), publisher), controller, separator.NewRecovery(routes), driver, publisher)
	if err := coordinator.Kill(context.Background(), wellID, operationID, 50); err != nil {
		t.Fatal(err)
	}
	after := len(circulationState.Commands(wellID))
	if after != driver.countAtCall {
		t.Fatalf("retired circulation emitted %d commands while kill flow took ownership", after-driver.countAtCall)
	}
}
