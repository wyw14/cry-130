package injection

import (
	"fmt"
	"time"

	"github.com/wyw14/cry-130/internal/model"
)

type Lease struct {
	ID         model.ID  `json:"id"`
	WellID     model.ID  `json:"well_id"`
	Generation model.ID  `json:"generation"`
	Flow       float64   `json:"flow"`
	Fence      uint64    `json:"fence"`
	GrantedAt  time.Time `json:"granted_at"`
	ExpiresAt  time.Time `json:"expires_at"`
}

func NewLease(wellID, generation model.ID, flow float64, fence uint64, ttl time.Duration, now time.Time) (Lease, error) {
	if wellID.Empty() || generation.Empty() || flow <= 0 || fence == 0 {
		return Lease{}, fmt.Errorf("lease ownership, flow and fence are required")
	}
	if ttl <= 0 {
		return Lease{}, fmt.Errorf("lease ttl must be positive")
	}
	return Lease{ID: model.NewID("lease"), WellID: wellID, Generation: generation, Flow: flow, Fence: fence, GrantedAt: now.UTC(), ExpiresAt: now.Add(ttl).UTC()}, nil
}

func (lease Lease) Active(now time.Time) bool {
	return !lease.ID.Empty() && now.Before(lease.ExpiresAt)
}

func (lease Lease) Owns(wellID, generation model.ID, fence uint64, now time.Time) bool {
	return lease.WellID == wellID && model.SameGeneration(lease.Generation, generation) && lease.Fence == fence && lease.Active(now)
}

func TotalFlow(leases []Lease, now time.Time) float64 {
	var total float64
	for _, lease := range leases {
		if lease.Active(now) {
			total += lease.Flow
		}
	}
	return total
}

func ActiveLeases(leases []Lease, now time.Time) []Lease {
	active := make([]Lease, 0, len(leases))
	for _, lease := range leases {
		if lease.Active(now) {
			active = append(active, lease)
		}
	}
	return active
}
