//go:build live

package marketdata

import (
	"context"
	"testing"
	"time"
)

// One-off smoke against the real endpoint: go test -tags live -run TestLiveSectorFlows
func TestLiveSectorFlows(t *testing.T) {
	p := NewSectorFlowProvider(SectorFlowArgs{Timeout: 15 * time.Second})
	got, err := p.SectorFlows(context.Background())
	if err != nil {
		t.Fatalf("SectorFlows: %v", err)
	}
	t.Logf("as_of=%s note=%s", got.AsOf, got.Note)
	for i, f := range got.TopInflows {
		t.Logf("in  #%d %s %+.2f%% 主力 %+.2f亿 占比 %+.2f%%", i+1, f.Name, f.ChangePct, f.MainInflowYi, f.InflowPct)
	}
	for i, f := range got.TopOutflows {
		t.Logf("out #%d %s %+.2f%% 主力 %+.2f亿 占比 %+.2f%%", i+1, f.Name, f.ChangePct, f.MainInflowYi, f.InflowPct)
	}
	if len(got.TopInflows) == 0 || len(got.TopOutflows) == 0 {
		t.Fatal("expected non-empty boards")
	}
}
