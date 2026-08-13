package domain

import (
	"testing"
	"time"
)

// The 3-minute window this replaced killed healthy runs: claude-code-acp does
// not stream during long reasoning, and a measured-good rebalance took 5m16s
// with several silent minutes in the middle. The floor is what keeps a future
// tidy-up from walking it back under the number that is known to fail.
func TestStallWindowClearsTheMeasuredSilentStretch(t *testing.T) {
	const measuredSilentRun = 5*time.Minute + 16*time.Second

	if acpDefaultStall <= measuredSilentRun {
		t.Fatalf("静默窗口 %s 不足以覆盖实测的 %s 静默期，健康运行会被杀",
			acpDefaultStall, measuredSilentRun)
	}
}

// The stall window is a liveness check, not the cap. If it ever reached the
// ceiling it would stop being a check at all.
func TestStallWindowStaysBelowTheAbsoluteCeiling(t *testing.T) {
	ceiling := ACPConfig{}.Timeout()

	if got := (ACPConfig{}).StallTimeout(); got >= ceiling {
		t.Fatalf("静默窗口 %s 不应达到绝对上限 %s，否则它不再是活性判据", got, ceiling)
	}
}

// A caller that sets a short ceiling means it: the liveness check must not
// outlive the cap it is nested inside.
func TestStallTimeoutNeverExceedsAShortCeiling(t *testing.T) {
	config := ACPConfig{TimeoutSeconds: 60}

	if got := config.StallTimeout(); got != time.Minute {
		t.Fatalf("上限只有 60s 时静默窗口应收敛到 60s，得到 %s", got)
	}
}
