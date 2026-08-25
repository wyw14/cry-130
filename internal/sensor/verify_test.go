package sensor

import (
	"testing"
	"time"

	"github.com/wyw14/cry-130/internal/model"
)

func TestDepthDatumRevisionInvalidatesPressureWindow(t *testing.T) {
	state := NewState()
	wellID := model.NewID("well")
	firstDatum := model.NewID("datum")
	secondDatum := model.NewID("datum")
	first := model.PressureEvidence{ID: model.NewID("pressure"), WellID: wellID, SourceID: "downhole-1", Datum: firstDatum, Value: 100, ObservedAt: time.Now(), Status: model.SignalReady}
	second := model.PressureEvidence{ID: model.NewID("pressure"), WellID: wellID, SourceID: "downhole-1", Datum: secondDatum, Value: 101, ObservedAt: time.Now().Add(time.Second), Status: model.SignalReady}
	if _, err := state.Add(first, 10); err != nil {
		t.Fatal(err)
	}
	window, err := state.Add(second, 10)
	if err != nil {
		t.Fatal(err)
	}
	if window.Datum != secondDatum || len(window.Samples) != 1 || window.Samples[0].Datum != secondDatum {
		t.Fatalf("pressure samples crossed datum revision: %+v", window)
	}
}
