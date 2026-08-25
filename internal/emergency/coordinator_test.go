package emergency

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/wyw14/cry-130/internal/bop"
	"github.com/wyw14/cry-130/internal/circulation"
	"github.com/wyw14/cry-130/internal/journal"
	"github.com/wyw14/cry-130/internal/model"
	"github.com/wyw14/cry-130/internal/separator"
)

// orderingKillDriver records the kill setpoint and asserts, at the moment
// SetKillFlow is called, that the retired circulation worker has already
// exited (it is no longer registered as active on the controller). Under the
// correct ordering StopAndWait returns only after worker.done is closed, and
// run() removes the worker from the map before closing done.
type orderingKillDriver struct {
	mu          sync.RWMutex
	setpoint    map[model.ID]float64
	controller  *circulation.Controller
	operationID model.ID
}

func newOrderingKillDriver(controller *circulation.Controller, operationID model.ID) *orderingKillDriver {
	return &orderingKillDriver{setpoint: make(map[model.ID]float64), controller: controller, operationID: operationID}
}

func (driver *orderingKillDriver) SetKillFlow(ctx context.Context, wellID model.ID, flow float64) error {
	if driver.controller.Active(driver.operationID) {
		return errKillFlowWhileCirculating
	}
	driver.mu.Lock()
	driver.setpoint[wellID] = flow
	driver.mu.Unlock()
	return nil
}

func (driver *orderingKillDriver) Setpoint(wellID model.ID) float64 {
	driver.mu.RLock()
	defer driver.mu.RUnlock()
	return driver.setpoint[wellID]
}

var errKillFlowWhileCirculating = errors.New("kill flow set while circulation worker is still active")

// TestKillStopsCirculationBeforeKillFlow guards the ordering: the retired
// circulation worker must be stopped and observed to have exited before the
// kill pump setpoint is applied. Before the fix Kill() set the kill flow first
// and stopped the worker afterwards, so both pumps drove the same standpipe
// with conflicting setpoints.
func TestKillStopsCirculationBeforeKillFlow(t *testing.T) {
	wellID := model.NewID("well")
	operationID := model.NewID("operation")
	generation := model.NewID("generation")

	store := journal.NewPublisher(newMemoryStore(t))
	bopState := bop.NewState()
	bopCoordinator := bop.NewCoordinator(bopState, store)
	separators := separator.NewRecovery(separator.NewRoutes())
	circulationState := circulation.NewState()
	// Use a tiny interval so the ramp worker ticks quickly and would race a
	// wrongly-ordered Kill().
	controller := circulation.NewController(circulationState, time.Millisecond)
	killDriver := newOrderingKillDriver(controller, operationID)

	coordinator := NewCoordinator(NewState(), bopCoordinator, controller, separators, killDriver, store)

	ctx := context.Background()
	rampDone, err := controller.StartRamp(ctx, wellID, operationID, generation, 100, 1)
	if err != nil {
		t.Fatalf("start ramp: %v", err)
	}
	// Confirm the worker is in fact registered before Kill tears it down.
	if !controller.Active(operationID) {
		t.Fatalf("circulation worker was not registered")
	}

	if err := coordinator.Kill(ctx, wellID, operationID, 50); err != nil {
		t.Fatalf("kill: %v", err)
	}

	if got := killDriver.Setpoint(wellID); got != 50 {
		t.Fatalf("kill setpoint = %v, want 50", got)
	}
	// The worker's done channel must have fired by the time Kill returns.
	select {
	case <-rampDone:
	default:
		t.Fatalf("circulation worker did not exit before Kill returned")
	}
	if controller.Active(operationID) {
		t.Fatalf("circulation worker is still registered after Kill")
	}
}

// newMemoryStore returns a journal store backed by a temp file so the
// emergency coordinator can publish events without depending on disk layout.
func newMemoryStore(t *testing.T) *journal.Store {
	t.Helper()
	store, err := journal.Open(filepath.Join(t.TempDir(), "events.jsonl"))
	if err != nil {
		t.Fatalf("open journal: %v", err)
	}
	return store
}
