package journal

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
)

type Handler func(context.Context, Event) error

type Replayer struct {
	store    *Store
	handlers map[string][]Handler
}

func NewReplayer(store *Store) *Replayer {
	return &Replayer{store: store, handlers: make(map[string][]Handler)}
}

func (replayer *Replayer) Register(kind string, handler Handler) error {
	if kind == "" || handler == nil {
		return fmt.Errorf("replay kind and handler are required")
	}
	replayer.handlers[kind] = append(replayer.handlers[kind], handler)
	return nil
}

func (replayer *Replayer) Replay(ctx context.Context) error {
	events, err := replayer.store.ReadAll(ctx)
	if err != nil {
		return err
	}
	sort.SliceStable(events, func(i, j int) bool {
		if events[i].At.Equal(events[j].At) {
			return events[i].ID < events[j].ID
		}
		return events[i].At.Before(events[j].At)
	})
	for _, event := range events {
		for _, handler := range replayer.handlers[event.Kind] {
			if err := handler(ctx, event); err != nil {
				return fmt.Errorf("replay %s revision %d: %w", event.Stream, event.Revision, err)
			}
		}
	}
	return nil
}

func Decode[T any](event Event) (T, error) {
	var value T
	if err := json.Unmarshal(event.Payload, &value); err != nil {
		return value, fmt.Errorf("decode %s event: %w", event.Kind, err)
	}
	return value, nil
}

func FilterStream(events []Event, stream string) []Event {
	filtered := make([]Event, 0, len(events))
	for _, event := range events {
		if event.Stream == stream {
			filtered = append(filtered, event)
		}
	}
	return filtered
}

func LatestRevision(events []Event, stream string) uint64 {
	var latest uint64
	for _, event := range events {
		if event.Stream == stream && event.Revision > latest {
			latest = event.Revision
		}
	}
	return latest
}
