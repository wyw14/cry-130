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

func TestConcurrentWellsRespectInjectionPumpCapacity(t *testing.T) {
	store, err := journal.Open(filepath.Join(t.TempDir(), "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	driver := NewMemoryDriver()
	coordinator := NewCoordinator(100, time.Minute, driver, journal.NewPublisher(store))
	start := make(chan struct{})
	var wait sync.WaitGroup
	wait.Add(2)
	results := make(chan error, 2)
	for index := 0; index < 2; index++ {
		go func() {
			defer wait.Done()
			<-start
			_, err := coordinator.Reserve(context.Background(), model.NewID("well"), model.NewID("generation"), 80)
			results <- err
		}()
	}
	close(start)
	wait.Wait()
	close(results)
	successes := 0
	for err := range results {
		if err == nil {
			successes++
		}
	}
	if successes != 1 || coordinator.Used() > 100 {
		t.Fatalf("shared pump overcommitted: successes=%d used=%.1f", successes, coordinator.Used())
	}
}
