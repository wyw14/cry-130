package separator

import (
	"context"
	"fmt"
	"time"

	"github.com/wyw14/cry-130/internal/journal"
	"github.com/wyw14/cry-130/internal/model"
)

type Recovery struct {
	routes *Routes
}

func NewRecovery(routes *Routes) *Recovery {
	return &Recovery{routes: routes}
}

func (recovery *Recovery) Register(replayer *journal.Replayer) error {
	if replayer == nil {
		return fmt.Errorf("journal replayer is required")
	}
	return replayer.Register("separator.switched", recovery.apply)
}

func (recovery *Recovery) apply(ctx context.Context, event journal.Event) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	route, err := journal.Decode[Route](event)
	if err != nil {
		return err
	}
	return recovery.routes.Put(route)
}

func (recovery *Recovery) Result(wellID model.ID, now time.Time) model.ComponentResult {
	route, ok := recovery.routes.Get(wellID)
	if !ok {
		return model.ComponentResult{Component: "separator", Status: model.SignalPending, Detail: "route unavailable", At: now.UTC()}
	}
	if route.ActiveTrain == "" {
		return model.ComponentResult{Component: "separator", Status: model.SignalFailed, Detail: "active train unavailable", At: now.UTC()}
	}
	return model.ComponentResult{Component: "separator", Status: model.SignalReady, Detail: route.ActiveTrain, At: now.UTC()}
}

func (recovery *Recovery) Routes() []Route {
	return recovery.routes.List()
}
