package separator

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/wyw14/cry-130/internal/journal"
	"github.com/wyw14/cry-130/internal/model"
)

type orderedSwitchDriver struct {
	actions []string
}

func (driver *orderedSwitchDriver) Isolate(ctx context.Context, train string) error {
	driver.actions = append(driver.actions, "isolate:"+train)
	return nil
}

func (driver *orderedSwitchDriver) Pressure(ctx context.Context, train string) (float64, error) {
	driver.actions = append(driver.actions, "pressure:"+train)
	return 100, nil
}

func (driver *orderedSwitchDriver) Connect(ctx context.Context, train string) error {
	driver.actions = append(driver.actions, "connect:"+train)
	return nil
}

func TestSeparatorSwitchIsolatesFailedTrainBeforeStandby(t *testing.T) {
	store, err := journal.Open(filepath.Join(t.TempDir(), "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	routes := NewRoutes()
	wellID := model.NewID("well")
	if err := routes.Put(NewRoute(wellID, "train-1", 100, time.Now())); err != nil {
		t.Fatal(err)
	}
	driver := &orderedSwitchDriver{}
	coordinator := NewCoordinator(routes, journal.NewPublisher(store), 5)
	if _, err := coordinator.Switch(context.Background(), wellID, "train-2", driver); err != nil {
		t.Fatal(err)
	}
	if len(driver.actions) == 0 || driver.actions[0] != "isolate:train-1" {
		t.Fatalf("standby connected before failed train isolation: %v", driver.actions)
	}
}
