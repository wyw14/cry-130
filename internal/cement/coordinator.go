package cement

import (
	"context"
	"fmt"
	"time"

	"github.com/wyw14/cry-130/internal/journal"
	"github.com/wyw14/cry-130/internal/model"
)

type PermitCommitter interface {
	CommitCement(context.Context, model.ID, model.ID) error
	RevokeCement(context.Context, model.ID, model.ID) error
}

type Coordinator struct {
	store     ProofStore
	permits   PermitCommitter
	publisher *journal.Publisher
	now       func() time.Time
}

func NewCoordinator(store ProofStore, permits PermitCommitter, publisher *journal.Publisher) *Coordinator {
	return &Coordinator{store: store, permits: permits, publisher: publisher, now: time.Now}
}

func (coordinator *Coordinator) Approve(ctx context.Context, wellID model.ID, bondIndex, pressure float64, approvedBy string) (Proof, error) {
	proof := NewProof(wellID, bondIndex, pressure, approvedBy, coordinator.now())
	if err := proof.Validate(); err != nil {
		return Proof{}, err
	}
	if err := coordinator.store.Save(proof); err != nil {
		return Proof{}, fmt.Errorf("persist cement proof before permit: %w", err)
	}
	loaded, err := coordinator.store.Load(proof.ID)
	if err != nil {
		return Proof{}, fmt.Errorf("read back cement proof: %w", err)
	}
	if loaded.Digest != proof.Digest {
		return Proof{}, fmt.Errorf("cement proof changed during persistence")
	}
	if err := coordinator.permits.CommitCement(ctx, wellID, proof.Revision); err != nil {
		return Proof{}, fmt.Errorf("commit cement permit: %w", err)
	}
	if _, err := coordinator.publisher.Publish(ctx, wellID.String(), "cement.approved", proof); err != nil {
		coordinator.permits.RevokeCement(context.Background(), wellID, proof.Revision)
		return Proof{}, err
	}
	return proof, nil
}

func (coordinator *Coordinator) Verify(id model.ID) (Proof, error) {
	proof, err := coordinator.store.Load(id)
	if err != nil {
		return Proof{}, err
	}
	if err := proof.Validate(); err != nil {
		return Proof{}, err
	}
	return proof, nil
}

func (coordinator *Coordinator) Store() ProofStore {
	return coordinator.store
}
