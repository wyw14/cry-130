package separator

import (
	"fmt"
	"sync"
	"time"

	"github.com/wyw14/cry-130/internal/model"
)

type Route struct {
	WellID       model.ID        `json:"well_id"`
	ActiveTrain  string          `json:"active_train"`
	StandbyTrain string          `json:"standby_train,omitempty"`
	Isolated     map[string]bool `json:"isolated"`
	Pressure     float64         `json:"pressure"`
	Revision     model.ID        `json:"revision"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

type Routes struct {
	mu     sync.RWMutex
	routes map[model.ID]Route
}

func NewRoutes() *Routes {
	return &Routes{routes: make(map[model.ID]Route)}
}

func (routes *Routes) Put(route Route) error {
	if route.WellID.Empty() || route.ActiveTrain == "" || route.Revision.Empty() {
		return fmt.Errorf("separator route is incomplete")
	}
	copyIsolation := make(map[string]bool, len(route.Isolated))
	for train, isolated := range route.Isolated {
		copyIsolation[train] = isolated
	}
	route.Isolated = copyIsolation
	routes.mu.Lock()
	routes.routes[route.WellID] = route
	routes.mu.Unlock()
	return nil
}

func (routes *Routes) Get(wellID model.ID) (Route, bool) {
	routes.mu.RLock()
	defer routes.mu.RUnlock()
	route, ok := routes.routes[wellID]
	if ok {
		copyIsolation := make(map[string]bool, len(route.Isolated))
		for train, isolated := range route.Isolated {
			copyIsolation[train] = isolated
		}
		route.Isolated = copyIsolation
	}
	return route, ok
}

func (routes *Routes) List() []Route {
	routes.mu.RLock()
	defer routes.mu.RUnlock()
	items := make([]Route, 0, len(routes.routes))
	for _, route := range routes.routes {
		items = append(items, route)
	}
	return items
}

func NewRoute(wellID model.ID, active string, pressure float64, now time.Time) Route {
	return Route{WellID: wellID, ActiveTrain: active, Isolated: make(map[string]bool), Pressure: pressure, Revision: model.NewID("separator-revision"), UpdatedAt: now.UTC()}
}
