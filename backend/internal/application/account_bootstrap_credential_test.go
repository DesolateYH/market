package application

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

// captureBootstrapLog swaps the bootstrap logger for the duration of a test.
func captureBootstrapLog(t *testing.T) *strings.Builder {
	t.Helper()
	var buf strings.Builder
	original := bootstrapLog
	bootstrapLog = func(format string, args ...any) {
		buf.WriteString(strings.TrimSpace(fmt.Sprintf(format, args...)) + "\n")
	}
	t.Cleanup(func() { bootstrapLog = original })
	return &buf
}

// The bootstrap used to print the passphrase it had just set. Docker keeps container
// logs and the deployment ships them nowhere in particular, so a credential in there
// is a credential anyone with the box has.
func TestBootstrapNeverLogsThePassphrase(t *testing.T) {
	secret := "correct-horse-battery-staple"
	for _, tc := range []struct {
		name string
		seed func(*fakeUserStore)
	}{
		{"fresh database", func(*fakeUserStore) {}},
		{"legacy admin reset", func(us *fakeUserStore) {
			us.seed(t, BootstrapAdminID, "", "whatever", domain.RoleAdmin)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logged := captureBootstrapLog(t)
			users := newFakeUserStore()
			tc.seed(users)

			if _, err := EnsurePassphraseAdmin(context.Background(), users, newFakeFlags(), secret); err != nil {
				t.Fatalf("EnsurePassphraseAdmin: %v", err)
			}
			if strings.Contains(logged.String(), secret) {
				t.Fatalf("the passphrase reached the log: %q", logged.String())
			}
			// It still has to say something, or nobody knows the account exists.
			if strings.TrimSpace(logged.String()) == "" {
				t.Fatal("bootstrap said nothing at all")
			}
		})
	}
}
