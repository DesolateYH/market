package domain

import (
	"encoding/json"
	"time"
)

type NotificationKind string

const (
	NotificationKindAlert  NotificationKind = "alert"
	NotificationKindSystem NotificationKind = "system"
)

// Notification is an in-app message; it is also the archive that other channels mirror.
type Notification struct {
	ID        string           `json:"id"`
	Kind      NotificationKind `json:"kind"`
	Severity  AlertSeverity    `json:"severity"`
	Title     string           `json:"title"`
	BodyMD    string           `json:"body_md"`
	Payload   json.RawMessage  `json:"payload"`
	ReadAt    *time.Time       `json:"read_at,omitempty"`
	CreatedAt time.Time        `json:"created_at"`
}
