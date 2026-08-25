package permit

import (
	"fmt"
	"time"

	"github.com/wyw14/cry-130/internal/injection"
	"github.com/wyw14/cry-130/internal/model"
)

type FlowGate struct {
	interlock *Interlock
	leases    func() []injection.Lease
	now       func() time.Time
}

func NewFlowGate(interlock *Interlock, leases func() []injection.Lease) *FlowGate {
	return &FlowGate{interlock: interlock, leases: leases, now: time.Now}
}

func (gate *FlowGate) AllowsInjection(wellID, generation model.ID) error {
	state, ok := gate.interlock.book.Get(wellID)
	if !ok || state.Revoked {
		return fmt.Errorf("well control permit is unavailable")
	}
	for _, lease := range gate.leases() {
		if lease.WellID == wellID && model.SameGeneration(lease.Generation, generation) && lease.Active(gate.now()) {
			return nil
		}
	}
	return fmt.Errorf("active injection capacity lease is unavailable")
}

func (gate *FlowGate) ActiveFlow(wellID model.ID) float64 {
	var flow float64
	for _, lease := range gate.leases() {
		if lease.WellID == wellID && lease.Active(gate.now()) {
			flow += lease.Flow
		}
	}
	return flow
}

func (gate *FlowGate) Ready(wellID, generation model.ID) bool {
	return gate.AllowsInjection(wellID, generation) == nil
}
