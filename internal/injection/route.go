package injection

import (
	"context"
	"fmt"
	"sync"

	"github.com/wyw14/cry-130/internal/model"
)

type MemoryDriver struct {
	mu       sync.RWMutex
	setpoint map[model.ID]float64
	fence    map[model.ID]uint64
}

func NewMemoryDriver() *MemoryDriver {
	return &MemoryDriver{setpoint: make(map[model.ID]float64), fence: make(map[model.ID]uint64)}
}

func (driver *MemoryDriver) SetInjectionFlow(ctx context.Context, wellID model.ID, flow float64, fence uint64) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	if wellID.Empty() || flow < 0 || fence == 0 {
		return fmt.Errorf("invalid injection command")
	}
	driver.mu.Lock()
	if fence < driver.fence[wellID] {
		driver.mu.Unlock()
		return fmt.Errorf("stale injection fence")
	}
	driver.fence[wellID] = fence
	driver.setpoint[wellID] = flow
	driver.mu.Unlock()
	return nil
}

func (driver *MemoryDriver) Setpoint(wellID model.ID) float64 {
	driver.mu.RLock()
	defer driver.mu.RUnlock()
	return driver.setpoint[wellID]
}

func (driver *MemoryDriver) Fence(wellID model.ID) uint64 {
	driver.mu.RLock()
	defer driver.mu.RUnlock()
	return driver.fence[wellID]
}

func (driver *MemoryDriver) Snapshot() map[model.ID]float64 {
	driver.mu.RLock()
	defer driver.mu.RUnlock()
	copyOf := make(map[model.ID]float64, len(driver.setpoint))
	for id, flow := range driver.setpoint {
		copyOf[id] = flow
	}
	return copyOf
}
