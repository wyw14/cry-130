package separator

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/wyw14/cry-130/internal/journal"
	"github.com/wyw14/cry-130/internal/model"
)

// recordingDriver records the order of Isolate/Pressure/Connect calls and lets
// each pressure be configured per train. It is the in-memory stand-in for the
// real separator switching driver.
type recordingDriver struct {
	calls     []string
	pressures map[string]float64
}

func newRecordingDriver(pressures map[string]float64) *recordingDriver {
	return &recordingDriver{pressures: pressures}
}

func (driver *recordingDriver) Isolate(ctx context.Context, train string) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	if train == "" {
		return errors.New("separator train is required")
	}
	driver.calls = append(driver.calls, "isolate:"+train)
	return nil
}

func (driver *recordingDriver) Pressure(ctx context.Context, train string) (float64, error) {
	select {
	case <-ctx.Done():
		return 0, ctx.Err()
	default:
	}
	value, ok := driver.pressures[train]
	if !ok {
		return 0, fmt.Errorf("separator pressure for %s is unavailable", train)
	}
	driver.calls = append(driver.calls, "pressure:"+train)
	return value, nil
}

func (driver *recordingDriver) Connect(ctx context.Context, train string) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	if train == "" {
		return errors.New("separator train is required")
	}
	driver.calls = append(driver.calls, "connect:"+train)
	return nil
}

func newTestCoordinator(t *testing.T, maxDifferential float64) (*Coordinator, *Routes) {
	t.Helper()
	routes := NewRoutes()
	store, err := journal.Open(filepath.Join(t.TempDir(), "events.jsonl"))
	if err != nil {
		t.Fatalf("open journal: %v", err)
	}
	coordinator := NewCoordinator(routes, journal.NewPublisher(store), maxDifferential)
	return coordinator, routes
}

func TestSwitchIsolatesBeforeConnect(t *testing.T) {
	coordinator, routes := newTestCoordinator(t, 5)
	wellID := model.NewID("well")
	if err := routes.Put(NewRoute(wellID, "train-1", 30, coordinator.now())); err != nil {
		t.Fatal(err)
	}

	driver := newRecordingDriver(map[string]float64{"train-1": 30, "train-2": 32})
	route, err := coordinator.Switch(context.Background(), wellID, "train-2", driver)
	if err != nil {
		t.Fatalf("switch failed: %v", err)
	}

	if route.ActiveTrain != "train-2" {
		t.Fatalf("active train = %q, want train-2", route.ActiveTrain)
	}
	if route.StandbyTrain != "train-1" {
		t.Fatalf("standby train = %q, want train-1", route.StandbyTrain)
	}
	if !route.Isolated["train-1"] {
		t.Fatalf("failed train was not marked isolated")
	}

	// The standby inlet must only be connected after the failed train is
	// isolated and the pressure differential is confirmed stable. Any other
	// order briefly leaves both outlets open and reverses wellhead flow.
	isolateIndex := indexOf(driver.calls, "isolate:train-1")
	standbyPressureIndex := indexOf(driver.calls, "pressure:train-2")
	connectIndex := indexOf(driver.calls, "connect:train-2")
	if isolateIndex < 0 || standbyPressureIndex < 0 || connectIndex < 0 {
		t.Fatalf("missing expected calls, got %v", driver.calls)
	}
	if !(isolateIndex < standbyPressureIndex && standbyPressureIndex < connectIndex) {
		t.Fatalf("switch ordering unsafe: calls=%v (want isolate -> pressure -> connect)", driver.calls)
	}
}

func TestSwitchRejectsUnstableDifferentialBeforeConnect(t *testing.T) {
	coordinator, routes := newTestCoordinator(t, 5)
	wellID := model.NewID("well")
	if err := routes.Put(NewRoute(wellID, "train-1", 30, coordinator.now())); err != nil {
		t.Fatal(err)
	}

	// A 10-unit gap exceeds the 5-unit maximum, so the standby must never be
	// connected. This guards against the regression where Connect runs first.
	driver := newRecordingDriver(map[string]float64{"train-1": 30, "train-2": 40})
	if _, err := coordinator.Switch(context.Background(), wellID, "train-2", driver); err == nil {
		t.Fatalf("expected unstable differential error, got nil")
	}
	if connectIndex := indexOf(driver.calls, "connect:train-2"); connectIndex >= 0 {
		t.Fatalf("standby was connected despite unstable differential, calls=%v", driver.calls)
	}
}

func indexOf(items []string, want string) int {
	for index, item := range items {
		if item == want {
			return index
		}
	}
	return -1
}
