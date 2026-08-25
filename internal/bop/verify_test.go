package bop

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/wyw14/cry-130/internal/journal"
	"github.com/wyw14/cry-130/internal/model"
)

func TestBOPRetryRequiresCurrentRamClosureProof(t *testing.T) {
	store, err := journal.Open(filepath.Join(t.TempDir(), "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	coordinator := NewCoordinator(NewState(), journal.NewPublisher(store))
	wellID := model.NewID("well")
	operationID := model.NewID("operation")
	first, err := coordinator.BeginClose(context.Background(), wellID, operationID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := coordinator.MarkTimeout(context.Background(), wellID); err != nil {
		t.Fatal(err)
	}
	second, err := coordinator.BeginClose(context.Background(), wellID, operationID)
	if err != nil {
		t.Fatal(err)
	}
	ack := model.EquipmentAck{CommandID: first.Command.ID, Epoch: first.Epoch, Device: first.Command.Device, State: "closed", At: time.Now()}
	if _, err := coordinator.ApplyAck(context.Background(), wellID, ack); err == nil {
		t.Fatalf("retry epoch %d accepted acknowledgement from epoch %d with command %s", second.Epoch, first.Epoch, first.Command.ID)
	}
}
