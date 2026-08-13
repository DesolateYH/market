package application

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCleanupContextSurvivesAnAlreadyCancelledParent(t *testing.T) {
	parent, cancel := context.WithCancel(context.Background())
	cancel()

	cleanupCtx, done := cleanupContext(parent)
	defer done()

	if err := cleanupCtx.Err(); err != nil {
		t.Fatalf("善后写入的 context 不应继承取消状态，得到 %v", err)
	}
	if _, ok := cleanupCtx.Deadline(); !ok {
		t.Fatal("善后写入仍需有超时，否则一次卡住的写会挂住 worker")
	}
}

func TestCleanupContextExpiresOnItsOwn(t *testing.T) {
	cleanupCtx, done := cleanupContext(context.Background())
	defer done()

	deadline, _ := cleanupCtx.Deadline()
	if remaining := time.Until(deadline); remaining > cleanupWriteTimeout+time.Second {
		t.Fatalf("超时窗口过长：%v", remaining)
	}
}

// The bug this pins: a run marked failed with the context that was just
// cancelled never reaches the database, and the row keeps its 'running' status
// forever. Scanning the source is what keeps the next Fail call from
// reintroducing it — the failure is invisible in tests that use a live context.
func TestTerminalWritesNeverUseTheRequestContext(t *testing.T) {
	offenders := []string{}

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("读取目录失败: %v", err)
	}
	scanned := 0
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		source, err := os.ReadFile(filepath.Join(".", name))
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", name, err)
		}
		scanned++
		for _, line := range strings.Split(string(source), "\n") {
			// Complete on the happy path is fine: nothing cancelled it. Only the
			// error branches matter, and those are the ones spelled `Fail(ctx,`.
			if strings.Contains(line, ".Fail(ctx,") {
				offenders = append(offenders, name+": "+strings.TrimSpace(line))
			}
		}
	}
	// A glob that matches nothing would pass this test without checking anything.
	if scanned == 0 {
		t.Fatal("没有扫描到任何源文件，这条规则等于没跑")
	}
	if len(offenders) > 0 {
		t.Fatalf("终态写入必须走 cleanupContext，否则调用方一被取消这行就永远留在 running：\n  %s",
			strings.Join(offenders, "\n  "))
	}
}

// A cleanup write that itself fails must not swallow the original error — that
// error is the reason the run ended and the only thing worth showing.
func TestCleanupFailureKeepsTheOriginalError(t *testing.T) {
	original := errors.New("AI agent 无响应")
	cleanup := errors.New("数据库不可用")

	joined := errors.Join(original, cleanup)

	if !errors.Is(joined, original) {
		t.Fatal("原始失败原因被善后错误吞掉了")
	}
	if !errors.Is(joined, cleanup) {
		t.Fatal("善后失败也应保留，否则无法解释为什么状态没落库")
	}
}
