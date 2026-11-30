package domain

import (
	"math"
	"testing"
	"time"
)

type severeFixtureBar struct {
	day   string
	close float64
}

// 新浪日线，2026-11-05 到 11-30。
var (
	severeIndexBars = []severeFixtureBar{
		{"2026-11-05", 2285.166}, {"2026-11-06", 2233.631}, {"2026-11-09", 2232.61},
		{"2026-11-10", 2258.908}, {"2026-11-11", 2285.028}, {"2026-11-12", 2248.077},
		{"2026-11-13", 2200.531}, {"2026-11-16", 2147.258}, {"2026-11-17", 2127.975},
		{"2026-11-18", 2120.94}, {"2026-11-19", 2089.842}, {"2026-11-20", 2013.801},
		{"2026-11-23", 2060.857}, {"2026-11-24", 2056.252}, {"2026-11-25", 1985.205},
		{"2026-11-26", 1981.386}, {"2026-11-27", 2123.721}, {"2026-11-30", 2196.997},
	}
	severeBeiwei = []severeFixtureBar{ // 002148 北纬科技
		{"2026-11-05", 6.02}, {"2026-11-06", 5.88}, {"2026-11-09", 5.82},
		{"2026-11-10", 5.97}, {"2026-11-11", 6.57}, {"2026-11-12", 7.23},
		{"2026-11-13", 7.95}, {"2026-11-16", 8.75}, {"2026-11-17", 8.11},
		{"2026-11-18", 8.92}, {"2026-11-19", 9.3}, {"2026-11-20", 10.06},
		{"2026-11-23", 11.07}, {"2026-11-24", 11.41}, {"2026-11-25", 10.27},
		{"2026-11-26", 11.3}, {"2026-11-27", 10.66}, {"2026-11-30", 11.02},
	}
	severeHuadong = []severeFixtureBar{ // 002685 华东重机
		{"2026-11-05", 4.7}, {"2026-11-06", 4.62}, {"2026-11-09", 4.69},
		{"2026-11-10", 4.83}, {"2026-11-11", 4.81}, {"2026-11-12", 5.04},
		{"2026-11-13", 5.54}, {"2026-11-16", 6.09}, {"2026-11-17", 6.7},
		{"2026-11-18", 7.37}, {"2026-11-19", 7.67}, {"2026-11-20", 7.4},
		{"2026-11-23", 8.14}, {"2026-11-24", 8.95}, {"2026-11-25", 8.99},
		{"2026-11-26", 8.09}, {"2026-11-27", 7.71}, {"2026-11-30", 8.26},
	}
	severeZhenshitong = []severeFixtureBar{ // 002771 真视通
		{"2026-11-05", 10.92}, {"2026-11-06", 10.62}, {"2026-11-09", 10.47},
		{"2026-11-10", 10.77}, {"2026-11-11", 10.96}, {"2026-11-12", 10.83},
		{"2026-11-13", 10.76}, {"2026-11-16", 10.8}, {"2026-11-17", 11.88},
		{"2026-11-18", 13.07}, {"2026-11-19", 14.38}, {"2026-11-20", 15.82},
		{"2026-11-23", 17.4}, {"2026-11-24", 17.33}, {"2026-11-25", 18.73},
		{"2026-11-26", 19.6}, {"2026-11-27", 21.1}, {"2026-11-30", 21.84},
	}
)

// severeCloses 截到 until 那一天（含）。
func severeCloses(t *testing.T, bars []severeFixtureBar, until string) []IndexClose {
	t.Helper()
	var out []IndexClose
	for _, bar := range bars {
		if bar.day > until {
			break
		}
		date, err := time.Parse("2006-01-02", bar.day)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, IndexClose{Date: date, Close: bar.close})
	}
	return out
}

func TestComputeSevereMoveMatchesExchangeAnnouncements(t *testing.T) {
	cases := []struct {
		name      string
		bars      []severeFixtureBar
		day       string
		deviation float64
		critical  float64
		triggered bool
	}{
		{"北纬 11-24 触发", severeBeiwei, "2026-11-24", 100.09, 11.404, true},
		{"华东 11-25 触发", severeHuadong, "2026-11-25", 100.02, 8.989, true},
		{"真视通 11-26 未触发", severeZhenshitong, "2026-11-26", 92.84, 20.375, false},
		{"真视通 11-27 未触发", severeZhenshitong, "2026-11-27", 99.59, 21.144, false},
		{"真视通 11-30 未触发", severeZhenshitong, "2026-11-30", 99.91, 21.850, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ComputeSevereMove(severeCloses(t, tc.bars, tc.day), severeCloses(t, severeIndexBars, tc.day))
			if !ok {
				t.Fatal("expected a result")
			}
			if math.Abs(got.DeviationPct-tc.deviation) > 0.01 {
				t.Errorf("deviation = %.2f, want %.2f", got.DeviationPct, tc.deviation)
			}
			if math.Abs(got.CriticalPrice-tc.critical) > 0.001 {
				t.Errorf("critical = %.3f, want %.3f", got.CriticalPrice, tc.critical)
			}
			if got.Triggered != tc.triggered {
				t.Errorf("triggered = %v, want %v", got.Triggered, tc.triggered)
			}
			if got.WindowDays != SevereMoveWindowDays {
				t.Errorf("window = %d, want %d", got.WindowDays, SevereMoveWindowDays)
			}
			if (got.HeadroomPct <= 0) != tc.triggered {
				t.Errorf("headroom = %.2f disagrees with triggered = %v", got.HeadroomPct, tc.triggered)
			}
		})
	}
}

// 他 11-26 收盘后说真视通「明天要继续卡异动，4个点空间」：指数平盘时 11-27 的临界价
// 是 20.45，即 +4.33%。
func TestComputeSevereMoveNextDayFlatIndex(t *testing.T) {
	got, _ := ComputeSevereMove(severeCloses(t, severeZhenshitong, "2026-11-26"), severeCloses(t, severeIndexBars, "2026-11-26"))
	if math.Abs(got.NextCriticalFlat-20.45) > 0.005 {
		t.Errorf("next critical = %.3f, want 20.45", got.NextCriticalFlat)
	}
	if math.Abs(got.NextHeadroomPct-4.33) > 0.01 {
		t.Errorf("next headroom = %.2f, want 4.33", got.NextHeadroomPct)
	}
}

// 触发之后重新起算：北纬 11-24 触发，11-30 的窗口只能从 11-24 的收盘价起，
// 不能再用 11-16 那个更低的起点（那样会算出 23.63%）。
func TestComputeSevereMoveRestartsAfterTrigger(t *testing.T) {
	got, _ := ComputeSevereMove(severeCloses(t, severeBeiwei, "2026-11-30"), severeCloses(t, severeIndexBars, "2026-11-30"))
	if got.ResetAfter != "2026-11-24" {
		t.Fatalf("reset after = %q, want 2026-11-24", got.ResetAfter)
	}
	if got.WindowDays > 4 {
		t.Errorf("window = %d, want at most the 4 sessions since the trigger", got.WindowDays)
	}
	if math.Abs(got.DeviationPct-(-0.07)) > 0.01 {
		t.Errorf("deviation = %.2f, want -0.07", got.DeviationPct)
	}
	// 没触发过的票不该带这个字段。
	clean, _ := ComputeSevereMove(severeCloses(t, severeZhenshitong, "2026-11-30"), severeCloses(t, severeIndexBars, "2026-11-30"))
	if clean.ResetAfter != "" {
		t.Errorf("reset after = %q on a stock that never triggered", clean.ResetAfter)
	}
}

func TestComputeSevereMoveNeedsTwoSharedBars(t *testing.T) {
	stock := severeCloses(t, severeBeiwei, "2026-11-05")
	if _, ok := ComputeSevereMove(stock, severeCloses(t, severeIndexBars, "2026-11-30")); ok {
		t.Error("one bar should not produce a result")
	}
	// 指数缺的那些天不占窗口，也不该让它崩。
	if _, ok := ComputeSevereMove(severeCloses(t, severeBeiwei, "2026-11-30"), nil); ok {
		t.Error("no index bars should not produce a result")
	}
}
