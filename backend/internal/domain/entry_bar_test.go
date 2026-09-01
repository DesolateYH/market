package domain

import (
	"testing"
	"time"
)

func shanghai(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return time.FixedZone("CST", 8*60*60)
	}
	return loc
}

// Before the cutoff the advice can still be acted on the same day, so that day's
// net value is the one the money would really have gone in at.
func TestEntryBarDateUsesTheSameDayBeforeTheCutoff(t *testing.T) {
	loc := shanghai(t)
	for _, at := range []time.Time{
		time.Date(2026, 7, 2, 0, 0, 0, 0, loc),
		time.Date(2026, 7, 2, 9, 30, 0, 0, loc),
		time.Date(2026, 7, 2, 14, 59, 59, 0, loc),
	} {
		if got := EntryBarDate(at, loc); got != "2026-07-02" {
			t.Fatalf("%s 应入场于当日，得到 %s", at.Format(time.RFC3339), got)
		}
	}
}

/*
After the cutoff the same advice is confirmed at the next day's net value.

This is the whole point of the function. A run that finishes in the evening is
read once the day's net value is already fixed, and the model itself saw the
day's close in its market context — crediting it with that day's price both buys
at a level nobody could transact at and grades the call on a move it already
knew about.
*/
func TestEntryBarDateRollsToTheNextDayAfterTheCutoff(t *testing.T) {
	loc := shanghai(t)
	for _, at := range []time.Time{
		time.Date(2026, 7, 2, 15, 0, 0, 0, loc),
		time.Date(2026, 7, 2, 20, 30, 0, 0, loc),
		time.Date(2026, 7, 2, 23, 59, 0, 0, loc),
	} {
		if got := EntryBarDate(at, loc); got != "2026-07-03" {
			t.Fatalf("%s 已过申购确认时点，应入场于次日，得到 %s", at.Format(time.RFC3339), got)
		}
	}
}

// The instant is read in market time, not the server's. A UTC afternoon is a
// Shanghai night, and judging the cutoff on the server clock would move the
// entry bar of every run by a day depending on where the box happens to sit.
func TestEntryBarDateReadsTheCutoffInMarketTime(t *testing.T) {
	loc := shanghai(t)
	// 2026-07-02 12:00 UTC is 20:00 in Shanghai: past the cutoff.
	if got := EntryBarDate(time.Date(2026, 7, 2, 12, 0, 0, 0, time.UTC), loc); got != "2026-07-03" {
		t.Fatalf("UTG 中午即上海傍晚，应滚到次日，得到 %s", got)
	}
	// 2026-07-02 01:00 UTC is 09:00 in Shanghai: the market is open.
	if got := EntryBarDate(time.Date(2026, 7, 2, 1, 0, 0, 0, time.UTC), loc); got != "2026-07-02" {
		t.Fatalf("UTC 凌晨即上海开盘，应入场于当日，得到 %s", got)
	}
}

// A calendar day, not a trading day: the caller resolves it against a real net
// value series, which is what knows about weekends and holidays. Friday evening
// therefore names Saturday, and the series turns that into Monday.
func TestEntryBarDateReturnsACalendarDayNotATradingDay(t *testing.T) {
	loc := shanghai(t)
	friday := time.Date(2026, 7, 3, 20, 0, 0, 0, loc)
	if got := EntryBarDate(friday, loc); got != "2026-07-04" {
		t.Fatalf("应返回日历日 2026-07-04，得到 %s", got)
	}
}

// No timestamp is not a date. A zero time formats as year 1, and a settlement
// that entered there would silently score against the oldest bar on file.
func TestEntryBarDateHasNoAnswerForAZeroTime(t *testing.T) {
	if got := EntryBarDate(time.Time{}, shanghai(t)); got != "" {
		t.Fatalf("零值时间不该产生日期，得到 %q", got)
	}
}
