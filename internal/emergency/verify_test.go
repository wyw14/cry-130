package emergency

import (
	"testing"
	"time"

	"github.com/wyw14/cry-130/internal/model"
)

func TestWellSecuredResultPreservesBOPTimeout(t *testing.T) {
	results := []model.ComponentResult{
		{Component: "bop", Status: model.SignalFailed, Detail: "barrier timeout", At: time.Now()},
		{Component: "separator", Status: model.SignalReady, Detail: "stopped", At: time.Now()},
	}
	if status := Aggregate(results); status != model.SignalFailed {
		t.Fatalf("barrier timeout was hidden by later component result: %s", status)
	}
}
