package separator

import (
	"context"
	"fmt"
	"time"

	"github.com/wyw14/cry-130/internal/journal"
	"github.com/wyw14/cry-130/internal/model"
)

type SwitchDriver interface {
	Isolate(context.Context, string) error
	Pressure(context.Context, string) (float64, error)
	Connect(context.Context, string) error
}

type PressureReader interface {
	Read(context.Context, string) (float64, error)
}

type Coordinator struct {
	routes          *Routes
	publisher       *journal.Publisher
	maxDifferential float64
	now             func() time.Time
}

func NewCoordinator(routes *Routes, publisher *journal.Publisher, maxDifferential float64) *Coordinator {
	return &Coordinator{routes: routes, publisher: publisher, maxDifferential: maxDifferential, now: time.Now}
}

func (coordinator *Coordinator) Switch(ctx context.Context, wellID model.ID, standby string, driver SwitchDriver) (Route, error) {
	route, ok := coordinator.routes.Get(wellID)
	if !ok {
		return Route{}, fmt.Errorf("separator route for well %s not found", wellID)
	}
	if standby == "" || standby == route.ActiveTrain {
		return Route{}, fmt.Errorf("distinct standby separator is required")
	}
	failed := route.ActiveTrain
	// Isolate the failed train and confirm the pressure differential has
	// stabilized before opening the standby inlet. Connecting the standby
	// while the failed outlet is still live reverses wellhead flow; doing so
	// before the differential settles risks a surge on cut-over.
	if err := driver.Isolate(ctx, failed); err != nil {
		return Route{}, fmt.Errorf("isolate failed train: %w", err)
	}
	route.Isolated[failed] = true
	failedPressure, err := driver.Pressure(ctx, failed)
	if err != nil {
		return Route{}, fmt.Errorf("read failed train pressure: %w", err)
	}
	standbyPressure, err := driver.Pressure(ctx, standby)
	if err != nil {
		return Route{}, fmt.Errorf("read standby pressure: %w", err)
	}
	if absolute(failedPressure-standbyPressure) > coordinator.maxDifferential {
		return Route{}, fmt.Errorf("separator pressure differential is not stable")
	}
	if err := driver.Connect(ctx, standby); err != nil {
		return Route{}, fmt.Errorf("connect standby train: %w", err)
	}
	route.StandbyTrain = failed
	route.ActiveTrain = standby
	route.Pressure = standbyPressure
	route.Revision = model.NewID("separator-revision")
	route.UpdatedAt = coordinator.now().UTC()
	if err := coordinator.routes.Put(route); err != nil {
		return Route{}, err
	}
	if _, err := coordinator.publisher.Publish(ctx, wellID.String(), "separator.switched", route); err != nil {
		return Route{}, err
	}
	return route, nil
}

func (coordinator *Coordinator) ReadPressure(ctx context.Context, train string, reader PressureReader) model.ComponentResult {
	value, err := reader.Read(ctx, train)
	if err != nil {
		return model.ComponentResult{Component: "separator-pressure", Status: model.SignalFailed, Detail: err.Error(), At: coordinator.now().UTC()}
	}
	return model.ComponentResult{Component: "separator-pressure", Status: model.SignalReady, Detail: fmt.Sprintf("%.2f", value), At: coordinator.now().UTC()}
}

func (coordinator *Coordinator) Route(wellID model.ID) (Route, bool) {
	return coordinator.routes.Get(wellID)
}

func (coordinator *Coordinator) AddRoute(route Route) error {
	return coordinator.routes.Put(route)
}

func absolute(value float64) float64 {
	if value < 0 {
		return -value
	}
	return value
}
