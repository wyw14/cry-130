package separator

import (
	"context"
	"fmt"
	"sync"
)

type MemoryDriver struct {
	mu        sync.RWMutex
	isolated  map[string]bool
	connected map[string]bool
	pressure  map[string]float64
}

func NewMemoryDriver() *MemoryDriver {
	return &MemoryDriver{isolated: make(map[string]bool), connected: make(map[string]bool), pressure: make(map[string]float64)}
}

func (driver *MemoryDriver) Isolate(ctx context.Context, train string) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	if train == "" {
		return fmt.Errorf("separator train is required")
	}
	driver.mu.Lock()
	driver.isolated[train] = true
	driver.connected[train] = false
	driver.mu.Unlock()
	return nil
}

func (driver *MemoryDriver) Pressure(ctx context.Context, train string) (float64, error) {
	select {
	case <-ctx.Done():
		return 0, ctx.Err()
	default:
	}
	driver.mu.RLock()
	pressure, ok := driver.pressure[train]
	driver.mu.RUnlock()
	if !ok {
		return 0, fmt.Errorf("separator pressure for %s is unavailable", train)
	}
	return pressure, nil
}

func (driver *MemoryDriver) Read(ctx context.Context, train string) (float64, error) {
	return driver.Pressure(ctx, train)
}

func (driver *MemoryDriver) Connect(ctx context.Context, train string) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	if train == "" {
		return fmt.Errorf("separator train is required")
	}
	driver.mu.Lock()
	if _, ok := driver.pressure[train]; !ok {
		driver.mu.Unlock()
		return fmt.Errorf("separator train %s has no pressure evidence", train)
	}
	driver.connected[train] = true
	driver.isolated[train] = false
	driver.mu.Unlock()
	return nil
}

func (driver *MemoryDriver) SetPressure(train string, pressure float64) error {
	if train == "" || pressure < 0 {
		return fmt.Errorf("valid separator train and pressure are required")
	}
	driver.mu.Lock()
	driver.pressure[train] = pressure
	driver.mu.Unlock()
	return nil
}

func (driver *MemoryDriver) Connected(train string) bool {
	driver.mu.RLock()
	defer driver.mu.RUnlock()
	return driver.connected[train]
}
