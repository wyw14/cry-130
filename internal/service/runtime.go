package service

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"github.com/wyw14/cry-130/internal/bop"
	"github.com/wyw14/cry-130/internal/cement"
	"github.com/wyw14/cry-130/internal/circulation"
	"github.com/wyw14/cry-130/internal/emergency"
	"github.com/wyw14/cry-130/internal/injection"
	"github.com/wyw14/cry-130/internal/journal"
	"github.com/wyw14/cry-130/internal/model"
	"github.com/wyw14/cry-130/internal/operation"
	"github.com/wyw14/cry-130/internal/permit"
	"github.com/wyw14/cry-130/internal/sensor"
	"github.com/wyw14/cry-130/internal/separator"
	"github.com/wyw14/cry-130/internal/well"
)

type Runtime struct {
	mu                  sync.RWMutex
	started             bool
	recoveryPhases      []string
	dataDir             string
	journal             *journal.Store
	publisher           *journal.Publisher
	wells               *well.Registry
	wellRecovery        *well.Recovery
	operations          *operation.Coordinator
	operationRecovery   *operation.Recovery
	circulation         *circulation.Coordinator
	circulationRecovery *circulation.Recovery
	bop                 *bop.Coordinator
	bopRecovery         *bop.Recovery
	bopInterlock        *bop.Interlock
	separators          *separator.Coordinator
	separatorRecovery   *separator.Recovery
	separatorDriver     *separator.MemoryDriver
	injection           *injection.Coordinator
	injectionDriver     *injection.MemoryDriver
	cement              *cement.Coordinator
	cementRegistry      *cement.Registry
	permits             *permit.Coordinator
	permitInterlock     *permit.Interlock
	flowGate            *permit.FlowGate
	sensors             *sensor.Coordinator
	emergency           *emergency.Coordinator
	emergencyRecovery   *emergency.Recovery
	killDriver          *emergency.MemoryKillDriver
}

func Open(dataDir string) (*Runtime, error) {
	store, err := journal.Open(filepath.Join(dataDir, "events.jsonl"))
	if err != nil {
		return nil, err
	}
	publisher := journal.NewPublisher(store)
	wells := well.NewRegistry()
	book := operation.NewStateBook()
	operationCoordinator := operation.NewCoordinator(book, wells, publisher)
	operationGuard := operation.NewGuard(book)
	circulationState := circulation.NewState()
	circulationController := circulation.NewController(circulationState, 20*time.Millisecond)
	circulationCoordinator := circulation.NewCoordinator(circulationController, operationGuard, publisher, 30*time.Second, 3)
	bopState := bop.NewState()
	bopCoordinator := bop.NewCoordinator(bopState, publisher)
	bopInterlock := bop.NewInterlock(bopState)
	separatorRoutes := separator.NewRoutes()
	separatorCoordinator := separator.NewCoordinator(separatorRoutes, publisher, 5)
	separatorRecovery := separator.NewRecovery(separatorRoutes)
	separatorDriver := separator.NewMemoryDriver()
	injectionDriver := injection.NewMemoryDriver()
	injectionCoordinator := injection.NewCoordinator(100, 5*time.Minute, injectionDriver, publisher)
	permitBook := permit.NewBook()
	permitCoordinator := permit.NewCoordinator(permitBook, publisher)
	permitInterlock := permit.NewInterlock(permitBook)
	cementStore, err := cement.NewFileStore(filepath.Join(dataDir, "cement"))
	if err != nil {
		return nil, err
	}
	cementCoordinator := cement.NewCoordinator(cementStore, permitBook, publisher)
	sensorState := sensor.NewState()
	sensorCoordinator := sensor.NewCoordinator(sensor.NewReceiver(0, 100000), sensorState, publisher, 12)
	emergencyState := emergency.NewState()
	killDriver := emergency.NewMemoryKillDriver()
	emergencyCoordinator := emergency.NewCoordinator(emergencyState, bopCoordinator, circulationController, separatorRecovery, killDriver, publisher)
	runtime := &Runtime{
		dataDir: dataDir, journal: store, publisher: publisher, wells: wells,
		wellRecovery: well.NewRecovery(wells), operations: operationCoordinator, operationRecovery: operation.NewRecovery(book),
		circulation: circulationCoordinator, circulationRecovery: circulation.NewRecovery(circulationState, bopInterlock.Closed),
		bop: bopCoordinator, bopRecovery: bop.NewRecovery(bopState), bopInterlock: bopInterlock,
		separators: separatorCoordinator, separatorRecovery: separatorRecovery, separatorDriver: separatorDriver,
		injection: injectionCoordinator, injectionDriver: injectionDriver,
		cement: cementCoordinator, cementRegistry: cement.NewRegistry(), permits: permitCoordinator, permitInterlock: permitInterlock,
		sensors: sensorCoordinator, emergency: emergencyCoordinator, emergencyRecovery: emergency.NewRecovery(emergencyState), killDriver: killDriver,
	}
	runtime.flowGate = permit.NewFlowGate(permitInterlock, runtime.injection.Leases)
	return runtime, nil
}

func (runtime *Runtime) Start(ctx context.Context) error {
	runtime.mu.Lock()
	if runtime.started {
		runtime.mu.Unlock()
		return nil
	}
	runtime.mu.Unlock()
	if err := runtime.publisher.Restore(ctx); err != nil {
		return err
	}
	if err := runtime.recoverFoundation(ctx); err != nil {
		return err
	}
	runtime.recordRecoveryPhase("foundation")
	if err := runtime.recoverBarriers(ctx); err != nil {
		return err
	}
	runtime.recordRecoveryPhase("barriers")
	if err := runtime.recoverEvidence(ctx); err != nil {
		return err
	}
	runtime.recordRecoveryPhase("evidence")
	if err := runtime.recoverCirculation(ctx); err != nil {
		return err
	}
	runtime.recordRecoveryPhase("circulation")
	runtime.mu.Lock()
	runtime.started = true
	runtime.mu.Unlock()
	return nil
}

func (runtime *Runtime) recordRecoveryPhase(phase string) {
	runtime.mu.Lock()
	runtime.recoveryPhases = append(runtime.recoveryPhases, phase)
	runtime.mu.Unlock()
}

func (runtime *Runtime) RecoveryPhases() []string {
	runtime.mu.RLock()
	defer runtime.mu.RUnlock()
	return append([]string(nil), runtime.recoveryPhases...)
}

func (runtime *Runtime) recoverFoundation(ctx context.Context) error {
	replayer := journal.NewReplayer(runtime.journal)
	if err := runtime.wellRecovery.Register(replayer); err != nil {
		return err
	}
	if err := runtime.operationRecovery.Register(replayer); err != nil {
		return err
	}
	return replayer.Replay(ctx)
}

func (runtime *Runtime) recoverBarriers(ctx context.Context) error {
	replayer := journal.NewReplayer(runtime.journal)
	if err := runtime.bopRecovery.Register(replayer); err != nil {
		return err
	}
	if err := runtime.permitInterlock.Restore(replayer); err != nil {
		return err
	}
	return replayer.Replay(ctx)
}

func (runtime *Runtime) recoverEvidence(ctx context.Context) error {
	replayer := journal.NewReplayer(runtime.journal)
	if err := runtime.cementRegistry.Register(replayer); err != nil {
		return err
	}
	if err := runtime.sensors.Register(replayer); err != nil {
		return err
	}
	if err := runtime.separatorRecovery.Register(replayer); err != nil {
		return err
	}
	if err := runtime.emergencyRecovery.Register(replayer); err != nil {
		return err
	}
	return replayer.Replay(ctx)
}

func (runtime *Runtime) recoverCirculation(ctx context.Context) error {
	replayer := journal.NewReplayer(runtime.journal)
	if err := runtime.circulationRecovery.Register(replayer); err != nil {
		return err
	}
	return replayer.Replay(ctx)
}

func (runtime *Runtime) Ready() bool {
	runtime.mu.RLock()
	started := runtime.started
	runtime.mu.RUnlock()
	return started && runtime.wellRecovery.Ready() && runtime.bopRecovery.Complete()
}

func (runtime *Runtime) RequireReady() error {
	if !runtime.Ready() {
		return fmt.Errorf("GeoWell runtime is not ready")
	}
	return nil
}

func (runtime *Runtime) Publisher() *journal.Publisher {
	return runtime.publisher
}

func (runtime *Runtime) DataDir() string {
	return runtime.dataDir
}

func (runtime *Runtime) NewOperationContext(parent context.Context, operationID model.ID) (context.Context, context.CancelFunc, chan struct{}, error) {
	if _, ok := runtime.operations.Get(operationID); !ok {
		return nil, nil, nil, fmt.Errorf("operation %s not found", operationID)
	}
	workerContext, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	if err := runtime.operations.StateBook().AttachWorker(operationID, cancel, done); err != nil {
		cancel()
		return nil, nil, nil, err
	}
	return workerContext, cancel, done, nil
}
