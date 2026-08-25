package cement

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/wyw14/cry-130/internal/model"
)

type Proof struct {
	ID         model.ID  `json:"id"`
	WellID     model.ID  `json:"well_id"`
	Revision   model.ID  `json:"revision"`
	BondIndex  float64   `json:"bond_index"`
	Pressure   float64   `json:"pressure"`
	ApprovedBy string    `json:"approved_by"`
	ApprovedAt time.Time `json:"approved_at"`
	Digest     string    `json:"digest"`
}

type ProofStore interface {
	Save(Proof) error
	Load(model.ID) (Proof, error)
}

type FileStore struct {
	mu  sync.Mutex
	dir string
}

func NewFileStore(dir string) (*FileStore, error) {
	if dir == "" {
		return nil, fmt.Errorf("cement proof directory is required")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create cement proof directory: %w", err)
	}
	return &FileStore{dir: dir}, nil
}

func (store *FileStore) Save(proof Proof) error {
	if err := proof.Validate(); err != nil {
		return err
	}
	encoded, err := json.Marshal(proof)
	if err != nil {
		return err
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	temporary := filepath.Join(store.dir, proof.ID.String()+".tmp")
	final := filepath.Join(store.dir, proof.ID.String()+".json")
	if err := os.WriteFile(temporary, encoded, 0o600); err != nil {
		return fmt.Errorf("write cement proof: %w", err)
	}
	file, err := os.OpenFile(temporary, os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(temporary, final); err != nil {
		return fmt.Errorf("commit cement proof: %w", err)
	}
	return nil
}

func (store *FileStore) Load(id model.ID) (Proof, error) {
	store.mu.Lock()
	defer store.mu.Unlock()
	encoded, err := os.ReadFile(filepath.Join(store.dir, id.String()+".json"))
	if err != nil {
		return Proof{}, err
	}
	var proof Proof
	if err := json.Unmarshal(encoded, &proof); err != nil {
		return Proof{}, err
	}
	if err := proof.Validate(); err != nil {
		return Proof{}, err
	}
	return proof, nil
}

func NewProof(wellID model.ID, bondIndex, pressure float64, approvedBy string, now time.Time) Proof {
	proof := Proof{ID: model.NewID("cement-proof"), WellID: wellID, Revision: model.NewID("cement-revision"), BondIndex: bondIndex, Pressure: pressure, ApprovedBy: approvedBy, ApprovedAt: now.UTC()}
	proof.Digest = proof.digest()
	return proof
}

func (proof Proof) digest() string {
	value := fmt.Sprintf("%s|%s|%.6f|%.6f|%s|%s", proof.WellID, proof.Revision, proof.BondIndex, proof.Pressure, proof.ApprovedBy, proof.ApprovedAt.Format(time.RFC3339Nano))
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func (proof Proof) Validate() error {
	if proof.ID.Empty() || proof.WellID.Empty() || proof.Revision.Empty() || proof.ApprovedAt.IsZero() {
		return fmt.Errorf("cement proof identity is incomplete")
	}
	if proof.BondIndex < 0.8 || proof.Pressure <= 0 || proof.ApprovedBy == "" {
		return fmt.Errorf("cement proof measurements are not acceptable")
	}
	if proof.Digest != proof.digest() {
		return fmt.Errorf("cement proof digest mismatch")
	}
	return nil
}
