package journal

import (
	"context"
	"fmt"
	"sort"
	"sync"
)

type Publisher struct {
	store *Store
	mu    sync.RWMutex
	seen  map[string]Event
}

func NewPublisher(store *Store) *Publisher {
	return &Publisher{store: store, seen: make(map[string]Event)}
}

func (publisher *Publisher) Publish(ctx context.Context, stream, kind string, payload any) (Event, error) {
	event, err := publisher.store.Append(ctx, stream, kind, payload)
	if err != nil {
		return Event{}, err
	}
	publisher.mu.Lock()
	publisher.seen[event.ID] = event
	publisher.mu.Unlock()
	return event, nil
}

func (publisher *Publisher) Lookup(id string) (Event, bool) {
	publisher.mu.RLock()
	defer publisher.mu.RUnlock()
	event, ok := publisher.seen[id]
	return event, ok
}

func (publisher *Publisher) Restore(ctx context.Context) error {
	events, err := publisher.store.ReadAll(ctx)
	if err != nil {
		return err
	}
	publisher.mu.Lock()
	defer publisher.mu.Unlock()
	for _, event := range events {
		if event.ID == "" {
			return fmt.Errorf("journal contains event without identity")
		}
		publisher.seen[event.ID] = event
	}
	return nil
}

func (publisher *Publisher) Count() int {
	publisher.mu.RLock()
	defer publisher.mu.RUnlock()
	return len(publisher.seen)
}

func (publisher *Publisher) Events() []Event {
	publisher.mu.RLock()
	events := make([]Event, 0, len(publisher.seen))
	for _, event := range publisher.seen {
		events = append(events, event)
	}
	publisher.mu.RUnlock()
	sort.Slice(events, func(i, j int) bool {
		if events[i].At.Equal(events[j].At) {
			return events[i].ID < events[j].ID
		}
		return events[i].At.Before(events[j].At)
	})
	return events
}

func (publisher *Publisher) Store() *Store {
	return publisher.store
}
