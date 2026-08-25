package injection

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/wyw14/cry-130/internal/journal"
	"github.com/wyw14/cry-130/internal/model"
)

type FlowDriver interface {
	SetInjectionFlow(context.Context, model.ID, float64, uint64) error
}

type Coordinator struct {
	mu        sync.Mutex
	capacity  float64
	leases    map[model.ID]Lease
	fence     uint64
	ttl       time.Duration
	driver    FlowDriver
	publisher *journal.Publisher
	now       func() time.Time
}

func NewCoordinator(capacity float64, ttl time.Duration, driver FlowDriver, publisher *journal.Publisher) *Coordinator {
	return &Coordinator{capacity: capacity, leases: make(map[model.ID]Lease), ttl: ttl, driver: driver, publisher: publisher, now: time.Now}
}

func (coordinator *Coordinator) Reserve(ctx context.Context, wellID, generation model.ID, flow float64) (Lease, error) {
	if flow <= 0 {
		return Lease{}, fmt.Errorf("requested flow must be positive")
	}
	coordinator.mu.Lock()
	now := coordinator.now()
	coordinator.removeExpiredLocked(now)
	// Capacity check and lease grant must run under a single critical section. The shared
	// injection pump has one nameplate, so every parallel lease contends for the same pool.
	// Re-checking used flow here — after acquiring the lock and dropping stale leases —
	// guarantees the committed total cannot exceed capacity, and a well that loses the
	// contest returns before any flow setpoint is issued to the driver.
	if used := coordinator.usedLocked(now); used+flow > coordinator.capacity {
		coordinator.mu.Unlock()
		return Lease{}, fmt.Errorf("shared injection pump capacity exceeded")
	}
	coordinator.fence++
	lease, err := NewLease(wellID, generation, flow, coordinator.fence, coordinator.ttl, now)
	if err != nil {
		coordinator.mu.Unlock()
		return Lease{}, err
	}
	coordinator.leases[lease.ID] = lease
	if err := coordinator.driver.SetInjectionFlow(ctx, wellID, flow, lease.Fence); err != nil {
		delete(coordinator.leases, lease.ID)
		coordinator.mu.Unlock()
		return Lease{}, fmt.Errorf("set injection flow: %w", err)
	}
	coordinator.mu.Unlock()
	if _, err := coordinator.publisher.Publish(ctx, wellID.String(), "injection.lease-granted", lease); err != nil {
		coordinator.Release(context.Background(), lease.ID)
		return Lease{}, err
	}
	return lease, nil
}

func (coordinator *Coordinator) Release(ctx context.Context, leaseID model.ID) error {
	coordinator.mu.Lock()
	lease, ok := coordinator.leases[leaseID]
	if !ok {
		coordinator.mu.Unlock()
		return nil
	}
	delete(coordinator.leases, leaseID)
	err := coordinator.driver.SetInjectionFlow(ctx, lease.WellID, 0, lease.Fence)
	coordinator.mu.Unlock()
	if err != nil {
		return err
	}
	_, err = coordinator.publisher.Publish(ctx, lease.WellID.String(), "injection.lease-released", lease)
	return err
}

func (coordinator *Coordinator) removeExpiredLocked(now time.Time) {
	for id, lease := range coordinator.leases {
		if !lease.Active(now) {
			delete(coordinator.leases, id)
		}
	}
}

func (coordinator *Coordinator) usedLocked(now time.Time) float64 {
	var used float64
	for _, lease := range coordinator.leases {
		if lease.Active(now) {
			used += lease.Flow
		}
	}
	return used
}

func (coordinator *Coordinator) Leases() []Lease {
	coordinator.mu.Lock()
	defer coordinator.mu.Unlock()
	items := make([]Lease, 0, len(coordinator.leases))
	for _, lease := range coordinator.leases {
		items = append(items, lease)
	}
	return items
}

func (coordinator *Coordinator) Used() float64 {
	coordinator.mu.Lock()
	defer coordinator.mu.Unlock()
	return coordinator.usedLocked(coordinator.now())
}
