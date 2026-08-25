package injection

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/wyw14/cry-130/internal/journal"
	"github.com/wyw14/cry-130/internal/model"
)

func newTestCoordinator(t *testing.T, capacity float64) (*Coordinator, *MemoryDriver, *journal.Publisher) {
	t.Helper()
	store, err := journal.Open(filepath.Join(t.TempDir(), "events.jsonl"))
	if err != nil {
		t.Fatalf("open journal: %v", err)
	}
	publisher := journal.NewPublisher(store)
	driver := NewMemoryDriver()
	coordinator := NewCoordinator(capacity, 5*time.Minute, driver, publisher)
	return coordinator, driver, publisher
}

// TestReserveCapacityRace exercises the shared pump capacity contest: two wells
// transition to injection concurrently, each requesting flow that alone fits the
// nameplate but whose sum exceeds it. Capacity is bounded, so at most one well may
// hold a lease at any instant; the losing well must not receive a flow setpoint.
func TestReserveCapacityRace(t *testing.T) {
	const capacity = 100.0
	const requested = 75.0 // 75 + 75 = 150 > 100

	// Run several rounds; a check-then-act gap in Reserve would let both goroutines read
	// the same stale `used` value and both commit, exceeding the nameplate.
	const rounds = 48
	var (
		totalViolations int
		setpointLeaks   int
		overgranted     int
	)
	for round := 0; round < rounds; round++ {
		coordinator, driver, _ := newTestCoordinator(t, capacity)

		wellA := model.NewID("well")
		wellB := model.NewID("well")
		genA := model.NewID("well-generation")
		genB := model.NewID("well-generation")

		var (
			wg     sync.WaitGroup
			mu     sync.Mutex
			leases []Lease
		)
		wg.Add(2)
		go func() {
			defer wg.Done()
			lease, err := coordinator.Reserve(context.Background(), wellA, genA, requested)
			if err == nil {
				mu.Lock()
				leases = append(leases, lease)
				mu.Unlock()
			}
		}()
		go func() {
			defer wg.Done()
			lease, err := coordinator.Reserve(context.Background(), wellB, genB, requested)
			if err == nil {
				mu.Lock()
				leases = append(leases, lease)
				mu.Unlock()
			}
		}()
		wg.Wait()

		// At most one lease may survive: requested flow already consumes most of the nameplate.
		if len(leases) > 1 {
			overgranted++
		}
		now := time.Now()
		if total := TotalFlow(coordinator.Leases(), now); total > capacity {
			totalViolations++
		}
		// The losing well must never carry a non-zero setpoint.
		if setA, setB := driver.Setpoint(wellA), driver.Setpoint(wellB); setA > 0 && setB > 0 {
			setpointLeaks++
		}
	}
	if overgranted > 0 {
		t.Fatalf("more than one lease granted in %d/%d rounds — at most one well may hold capacity", overgranted, rounds)
	}
	if totalViolations > 0 {
		t.Fatalf("capacity exceeded in %d/%d rounds — total flow must stay <= nameplate", totalViolations, rounds)
	}
	if setpointLeaks > 0 {
		t.Fatalf("losing well received a setpoint in %d/%d rounds — failed wells must not hold flow", setpointLeaks, rounds)
	}
}

// TestReserveCapacitySerial confirms the bounded path still grants the first caller and
// rejects the second when requests arrive serially — i.e. the contest is decided by
// capacity, not by always refusing.
func TestReserveCapacitySerial(t *testing.T) {
	const capacity = 100.0
	const requested = 75.0
	coordinator, driver, _ := newTestCoordinator(t, capacity)

	wellA := model.NewID("well")
	wellB := model.NewID("well")
	genA := model.NewID("well-generation")
	genB := model.NewID("well-generation")

	if _, err := coordinator.Reserve(context.Background(), wellA, genA, requested); err != nil {
		t.Fatalf("first reserve failed: %v", err)
	}
	if _, err := coordinator.Reserve(context.Background(), wellB, genB, requested); err == nil {
		t.Fatalf("second reserve must exceed capacity, but was granted")
	}
	if driver.Setpoint(wellB) != 0 {
		t.Fatalf("losing well B received setpoint %.0f — failed wells must not hold flow", driver.Setpoint(wellB))
	}
	if setA := driver.Setpoint(wellA); setA != requested {
		t.Fatalf("winning well A setpoint = %.0f, want %.0f", setA, requested)
	}
}
