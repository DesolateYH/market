package application

import (
	"strings"
	"testing"
)

func TestParseHoldingsTextAcceptsCommonSeparators(t *testing.T) {
	drafts, problems := ParseHoldingsText("华夏成长混合\t500\n中欧医疗创新股票C,974.05\n易方达蓝筹精选混合   1200")
	if len(problems) != 0 {
		t.Fatalf("expected no problems, got %v", problems)
	}
	if len(drafts) != 3 {
		t.Fatalf("expected 3 drafts, got %+v", drafts)
	}
	if drafts[0].Name != "华夏成长混合" || drafts[0].Amount != 500 {
		t.Fatalf("unexpected first draft: %+v", drafts[0])
	}
	if drafts[1].Amount != 974.05 {
		t.Fatalf("unexpected second amount: %+v", drafts[1])
	}
	if drafts[2].Name != "易方达蓝筹精选混合" || drafts[2].Amount != 1200 {
		t.Fatalf("unexpected third draft: %+v", drafts[2])
	}
}

func TestParseHoldingsTextStripsCurrencyAndThousandSeparators(t *testing.T) {
	drafts, problems := ParseHoldingsText("华夏成长混合 ¥12,345.67")
	if len(problems) != 0 {
		t.Fatalf("expected no problems, got %v", problems)
	}
	if len(drafts) != 1 || drafts[0].Amount != 12345.67 {
		t.Fatalf("unexpected drafts: %+v", drafts)
	}
}

func TestParseHoldingsTextKeepsNamesContainingSpaces(t *testing.T) {
	drafts, _ := ParseHoldingsText("易方达 蓝筹 精选混合 1200")
	if len(drafts) != 1 || drafts[0].Name != "易方达 蓝筹 精选混合" {
		t.Fatalf("unexpected drafts: %+v", drafts)
	}
}

func TestParseHoldingsTextSkipsBlankLines(t *testing.T) {
	drafts, problems := ParseHoldingsText("\n华夏成长混合 500\n\n  \n")
	if len(drafts) != 1 || len(problems) != 0 {
		t.Fatalf("unexpected result: %+v / %v", drafts, problems)
	}
}

// Reporting the line number is what makes a paste fixable; dropping bad lines
// in silence would let a short import look complete.
func TestParseHoldingsTextReportsBadLinesWithLineNumbers(t *testing.T) {
	drafts, problems := ParseHoldingsText("华夏成长混合 500\n没有金额的一行\n中欧医疗 abc")
	if len(drafts) != 1 {
		t.Fatalf("expected 1 usable draft, got %+v", drafts)
	}
	if len(problems) != 2 {
		t.Fatalf("expected 2 problems, got %v", problems)
	}
	if !strings.Contains(problems[0], "第 2 行") {
		t.Fatalf("expected the line number in the message, got %q", problems[0])
	}
	if !strings.Contains(problems[1], "第 3 行") {
		t.Fatalf("expected the line number in the message, got %q", problems[1])
	}
}
