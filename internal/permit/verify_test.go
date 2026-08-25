package permit

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/wyw14/cry-130/internal/journal"
	"github.com/wyw14/cry-130/internal/model"
)

func TestWellControlVoteNeedsIndependentPressureSources(t *testing.T) {
	store, err := journal.Open(filepath.Join(t.TempDir(), "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	wellID := model.NewID("well")
	datum := model.NewID("datum")
	raw := model.PressureEvidence{ID: model.NewID("pressure"), WellID: wellID, SourceID: "standpipe-1", Datum: datum, Value: 100, ObservedAt: time.Now(), Status: model.SignalReady}
	derived := model.PressureEvidence{ID: model.NewID("pressure"), WellID: wellID, SourceID: "bottomhole-estimate", DerivedFrom: "standpipe-1", Datum: datum, Value: 130, ObservedAt: time.Now(), Status: model.SignalReady}
	coordinator := NewCoordinator(NewBook(), journal.NewPublisher(store))
	decision, err := coordinator.EvaluatePressure(context.Background(), wellID, []model.PressureEvidence{raw, derived}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if decision.Allowed || decision.Independent != 1 {
		t.Fatalf("derived evidence counted as independent source: %+v", decision)
	}
}
