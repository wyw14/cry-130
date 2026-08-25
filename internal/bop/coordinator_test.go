package bop

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/wyw14/cry-130/internal/journal"
	"github.com/wyw14/cry-130/internal/model"
)

func newTestPublisher(t *testing.T) *journal.Publisher {
	t.Helper()
	store, err := journal.Open(filepath.Join(t.TempDir(), "events.jsonl"))
	if err != nil {
		t.Fatalf("open journal: %v", err)
	}
	return journal.NewPublisher(store)
}

// TestBarrierRejectsStaleEpochFeedback reproduces the well-control scenario where the
// first close command times out and is re-issued. The shear ram never moved, yet the
// console reported "barrier closed" because the re-issued barrier kept the stale
// command and accepted the old command's acknowledgement. Each well-control epoch
// must only accept device feedback from the current epoch's command.
func TestBarrierRejectsStaleEpochFeedback(t *testing.T) {
	state := NewState()
	coordinator := NewCoordinator(state, newTestPublisher(t))

	wellID := model.NewID("well")
	operationID := model.NewID("operation")
	ctx := context.Background()

	// First close command: epoch 1, command C1, pending.
	first, err := coordinator.BeginClose(ctx, wellID, operationID)
	if err != nil {
		t.Fatalf("begin first close: %v", err)
	}
	if first.Epoch != 1 || first.Command.ID.Empty() || first.Status != model.SignalPending {
		t.Fatalf("first barrier unexpected state: %+v", first)
	}

	// The first command times out before the shear ram moves.
	if _, err := coordinator.MarkTimeout(ctx, wellID); err != nil {
		t.Fatalf("mark first timeout: %v", err)
	}

	// Re-issue the close command: epoch must advance and a fresh command is issued.
	second, err := coordinator.BeginClose(ctx, wellID, operationID)
	if err != nil {
		t.Fatalf("begin second close: %v", err)
	}
	if second.Epoch != 2 {
		t.Fatalf("re-issued close must advance epoch, got %d", second.Epoch)
	}
	if second.Command.ID == first.Command.ID {
		t.Fatalf("re-issued close must issue a new command, not reuse the stale one")
	}
	if second.Command.Epoch != second.Epoch {
		t.Fatalf("command epoch %d must match barrier epoch %d", second.Command.Epoch, second.Epoch)
	}

	// The stored barrier must carry the new command, not the timed-out one.
	stored, ok := coordinator.Barrier(wellID)
	if !ok {
		t.Fatalf("barrier not stored")
	}
	if stored.Command.ID != second.Command.ID {
		t.Fatalf("stored barrier carries stale command %s, expected %s", stored.Command.ID, second.Command.ID)
	}

	// Stale acknowledgement from the timed-out command (epoch 1) must be rejected:
	// the shear ram never moved under the new command, so the barrier cannot close.
	staleAck := model.EquipmentAck{
		CommandID: first.Command.ID,
		Epoch:     first.Epoch,
		Device:    first.Command.Device,
		State:     "closed",
		At:        time.Now(),
	}
	if _, err := coordinator.ApplyAck(ctx, wellID, staleAck); err == nil {
		t.Fatalf("stale epoch feedback must be rejected, barrier wrongly closed")
	}

	// Closed status must not have leaked through the rejected acknowledgement.
	if coordinator.state.Closed(wellID) {
		t.Fatalf("barrier must remain open after rejecting stale feedback")
	}

	// Acknowledgement from the current command (epoch 2) is accepted.
	currentAck := model.EquipmentAck{
		CommandID: second.Command.ID,
		Epoch:      second.Epoch,
		Device:     second.Command.Device,
		State:      "closed",
		At:         time.Now(),
	}
	closed, err := coordinator.ApplyAck(ctx, wellID, currentAck)
	if err != nil {
		t.Fatalf("current epoch feedback must be accepted: %v", err)
	}
	if !closed.Closed || closed.Status != model.SignalReady {
		t.Fatalf("barrier should be closed and ready after current-epoch ack, got %+v", closed)
	}
}

// TestBarrierRejectsAckWithMatchingCommandButStaleEpoch guards the epoch gate in
// ApplyAck directly: even if an acknowledgement somehow references the current
// command id, it must still be rejected when its epoch is stale.
func TestBarrierRejectsAckWithMatchingCommandButStaleEpoch(t *testing.T) {
	state := NewState()
	coordinator := NewCoordinator(state, newTestPublisher(t))

	wellID := model.NewID("well")
	operationID := model.NewID("operation")
	ctx := context.Background()

	first, err := coordinator.BeginClose(ctx, wellID, operationID)
	if err != nil {
		t.Fatalf("begin first close: %v", err)
	}
	if _, err := coordinator.MarkTimeout(ctx, wellID); err != nil {
		t.Fatalf("mark first timeout: %v", err)
	}
	second, err := coordinator.BeginClose(ctx, wellID, operationID)
	if err != nil {
		t.Fatalf("begin second close: %v", err)
	}

	// Ack references the new command id but carries the old epoch.
	mismatchedAck := model.EquipmentAck{
		CommandID: second.Command.ID,
		Epoch:     first.Epoch,
		Device:    second.Command.Device,
		State:     "closed",
		At:        time.Now(),
	}
	if _, err := coordinator.ApplyAck(ctx, wellID, mismatchedAck); err == nil {
		t.Fatalf("feedback with stale epoch must be rejected even when command id matches")
	}
}
