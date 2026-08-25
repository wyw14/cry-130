package journal

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/google/uuid"
)

type Store struct {
	mu       sync.Mutex
	path     string
	revision map[string]uint64
}

func Open(path string) (*Store, error) {
	if path == "" {
		return nil, fmt.Errorf("journal path is required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create journal directory: %w", err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open journal: %w", err)
	}
	if err := file.Close(); err != nil {
		return nil, fmt.Errorf("close journal: %w", err)
	}
	store := &Store{path: path, revision: make(map[string]uint64)}
	events, err := store.ReadAll(context.Background())
	if err != nil {
		return nil, err
	}
	for _, event := range events {
		if event.Revision > store.revision[event.Stream] {
			store.revision[event.Stream] = event.Revision
		}
	}
	return store, nil
}

func (store *Store) Append(ctx context.Context, stream, kind string, payload any) (Event, error) {
	select {
	case <-ctx.Done():
		return Event{}, ctx.Err()
	default:
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return Event{}, fmt.Errorf("encode event payload: %w", err)
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	return store.appendLocked(stream, kind, encoded, time.Now().UTC())
}

func (store *Store) appendLocked(stream, kind string, payload []byte, now time.Time) (Event, error) {
	if stream == "" || kind == "" {
		return Event{}, fmt.Errorf("event stream and kind are required")
	}
	event := Event{ID: uuid.NewString(), Stream: stream, Kind: kind, Revision: store.revision[stream] + 1, At: now, Payload: payload}
	encoded, err := json.Marshal(event)
	if err != nil {
		return Event{}, err
	}
	file, err := os.OpenFile(store.path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return Event{}, fmt.Errorf("open journal for append: %w", err)
	}
	if _, err := file.Write(append(encoded, '\n')); err != nil {
		file.Close()
		return Event{}, fmt.Errorf("append journal event: %w", err)
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return Event{}, fmt.Errorf("sync journal event: %w", err)
	}
	if err := file.Close(); err != nil {
		return Event{}, fmt.Errorf("close journal event: %w", err)
	}
	store.revision[stream] = event.Revision
	return event, nil
}

func (store *Store) ReadAll(ctx context.Context) ([]Event, error) {
	file, err := os.Open(store.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open journal for read: %w", err)
	}
	defer file.Close()
	var events []Event
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}
		var event Event
		if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
			return nil, fmt.Errorf("decode journal event: %w", err)
		}
		events = append(events, event)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan journal: %w", err)
	}
	return events, nil
}

func (store *Store) Revision(stream string) uint64 {
	store.mu.Lock()
	defer store.mu.Unlock()
	return store.revision[stream]
}

func (store *Store) Path() string {
	return store.path
}
