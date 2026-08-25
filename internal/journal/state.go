package journal

import (
	"encoding/json"
	"time"
)

type Event struct {
	ID       string          `json:"id"`
	Stream   string          `json:"stream"`
	Kind     string          `json:"kind"`
	Revision uint64          `json:"revision"`
	At       time.Time       `json:"at"`
	Payload  json.RawMessage `json:"payload"`
}
