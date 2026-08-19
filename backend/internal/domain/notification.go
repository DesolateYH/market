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
	// DeliveryError names the outbound channels that did not accept this, with the
	// reason each gave. Empty means every requested channel took it — the in-app
	// copy is the row itself and cannot fail.
	//
	// It lives on the notification rather than in a log because the row that says
	// 回撤超过 10% is exactly where "and the email did not go out" belongs.
	DeliveryError string `json:"delivery_error,omitempty"`
}
