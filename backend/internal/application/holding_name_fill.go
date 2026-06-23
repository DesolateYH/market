package application

import (
	"context"
	"strings"
	"sync"
	"time"

	"market-backend/internal/domain"
)

// HoldingNameResolver resolves a security code to its Chinese display name.
type HoldingNameResolver interface {
	ResolveName(ctx context.Context, code string) (string, error)
}

// fillMissingHoldingNames fills the Name of any holding whose Name is empty by
// concurrently resolving it. Best-effort: a nil resolver is a no-op, and any
// failure/timeout leaves that name empty without returning an error. Holdings is
// mutated in place and returned for convenience.
func fillMissingHoldingNames(ctx context.Context, resolver HoldingNameResolver, holdings []domain.Holding) []domain.Holding {
	if resolver == nil {
		return holdings
	}
	missing := make([]int, 0, len(holdings))
	for i := range holdings {
		if strings.TrimSpace(holdings[i].Name) == "" {
			missing = append(missing, i)
		}
	}
	if len(missing) == 0 {
		return holdings
	}

	resolveCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	resolved := make([]string, len(missing))
	var wg sync.WaitGroup
	for j, idx := range missing {
		wg.Add(1)
		go func(j, idx int) {
			defer wg.Done()
			name, err := resolver.ResolveName(resolveCtx, holdings[idx].Code)
			if err == nil {
				resolved[j] = strings.TrimSpace(name)
			}
		}(j, idx)
	}
	wg.Wait()

	for j, idx := range missing {
		if resolved[j] != "" {
			holdings[idx].Name = resolved[j]
		}
	}
	return holdings
}
