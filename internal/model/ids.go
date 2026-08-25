package model

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

type ID string

type Identity struct {
	ID        ID        `json:"id"`
	CreatedAt time.Time `json:"created_at"`
}

func NewID(prefix string) ID {
	clean := strings.TrimSpace(strings.ToLower(prefix))
	if clean == "" {
		clean = "entity"
	}
	return ID(clean + "-" + uuid.NewString())
}

func ParseID(value string) (ID, error) {
	value = strings.TrimSpace(value)
	parts := strings.SplitN(value, "-", 2)
	if len(parts) != 2 || parts[0] == "" {
		return "", fmt.Errorf("invalid identity %q", value)
	}
	if _, err := uuid.Parse(parts[1]); err != nil {
		return "", fmt.Errorf("invalid identity %q: %w", value, err)
	}
	return ID(value), nil
}

func NewIdentity(prefix string, now time.Time) Identity {
	return Identity{ID: NewID(prefix), CreatedAt: now.UTC()}
}

func (id ID) String() string {
	return string(id)
}

func (id ID) Empty() bool {
	return strings.TrimSpace(string(id)) == ""
}

func (identity Identity) Valid() error {
	if identity.ID.Empty() {
		return fmt.Errorf("identity id is required")
	}
	if identity.CreatedAt.IsZero() {
		return fmt.Errorf("identity creation time is required")
	}
	return nil
}

func SameGeneration(left, right ID) bool {
	return !left.Empty() && left == right
}
