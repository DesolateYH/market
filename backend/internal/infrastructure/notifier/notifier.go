package notifier

import (
	"context"

	"market-backend/internal/domain"
)

// Channel delivers a notification over one transport (e.g. smtp). In-app delivery
// is handled directly by the notification repository, not via a Channel.
type Channel interface {
	Name() string
	Send(ctx context.Context, n domain.Notification) error
}
