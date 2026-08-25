package cement

import (
	"context"
	"fmt"
	"sync"

	"github.com/wyw14/cry-130/internal/journal"
	"github.com/wyw14/cry-130/internal/model"
)

type Registry struct {
	mu     sync.RWMutex
	proofs map[model.ID]Proof
}

func NewRegistry() *Registry {
	return &Registry{proofs: make(map[model.ID]Proof)}
}

func (registry *Registry) Register(replayer *journal.Replayer) error {
	if replayer == nil {
		return fmt.Errorf("journal replayer is required")
	}
	return replayer.Register("cement.approved", registry.apply)
}

func (registry *Registry) apply(ctx context.Context, event journal.Event) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	proof, err := journal.Decode[Proof](event)
	if err != nil {
		return err
	}
	if err := proof.Validate(); err != nil {
		return err
	}
	registry.mu.Lock()
	registry.proofs[proof.WellID] = proof
	registry.mu.Unlock()
	return nil
}

func (registry *Registry) Put(proof Proof) error {
	if err := proof.Validate(); err != nil {
		return err
	}
	registry.mu.Lock()
	registry.proofs[proof.WellID] = proof
	registry.mu.Unlock()
	return nil
}

func (registry *Registry) Latest(wellID model.ID) (Proof, bool) {
	registry.mu.RLock()
	defer registry.mu.RUnlock()
	proof, ok := registry.proofs[wellID]
	return proof, ok
}

func (registry *Registry) Approved(wellID model.ID, revision model.ID) bool {
	proof, ok := registry.Latest(wellID)
	return ok && proof.Revision == revision && proof.Validate() == nil
}

func (registry *Registry) Count() int {
	registry.mu.RLock()
	defer registry.mu.RUnlock()
	return len(registry.proofs)
}
