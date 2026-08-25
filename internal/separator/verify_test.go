package separator

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/wyw14/cry-130/internal/journal"
	"github.com/wyw14/cry-130/internal/model"
)

type failingPressureReader struct{}

func (failingPressureReader) Read(context.Context, string) (float64, error) {
	return 0, errors.New("transducer disconnected")
}

func TestSeparatorPressureFailureBlocksCirculationRamp(t *testing.T) {
	store, err := journal.Open(filepath.Join(t.TempDir(), "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	coordinator := NewCoordinator(NewRoutes(), journal.NewPublisher(store), 5)
	result := coordinator.ReadPressure(context.Background(), "train-1", failingPressureReader{})
	if result.Status != model.SignalFailed {
		t.Fatalf("pressure failure collapsed into %s", result.Status)
	}
}
