package domain

import "fmt"

/*
Both scorecards read a bounded number of rows out of an unbounded window.

The cap is there for a real reason — every row can cost a net value history — but
the rows kept are the newest ones, and the window the reader chose runs to two
years. An account running a scheduled analysis over a few books passes the cap
well inside that, and the page then reported 共 N 条 over 最近 730 天 while
actually measuring the last few months. Every count on it, and the accuracy
computed from them, described a sample nobody was told about.

Saying so is the same rule the settlement already follows one level down: a row
that produced no outcome comes back with a reason rather than quietly shrinking
the denominator. These are the rows that never reached the settlement at all.
*/
func scanCapNote(limit int) string {
	return fmt.Sprintf(
		"注意：本次只扫描了最近 %d 条记录（扫描上限），更早的记录没有计入上面的任何数字——"+
			"因此这些统计描述的是这 %d 条，而不是整个统计窗口。", limit, limit)
}

func scanCapCaveat(limit int) string {
	return fmt.Sprintf(
		"扫描上限为 %d 条且按时间倒序读取，本次已取满：更早的记录没有参与统计，窗口越长这个差距越大。", limit)
}

// NoteScanCap returns the scorecard with the fact recorded that its scan hit the
// row cap. Called only when it actually did — at the cap there is no way to tell
// "exactly this many exist" from "more exist", and saying the scan ran out is
// true either way.
func (c VerdictScorecard) NoteScanCap(limit int) VerdictScorecard {
	c.ScanTruncated, c.ScanLimit = true, limit
	c.DenominatorNote = c.DenominatorNote + " " + scanCapNote(limit)
	// Appended to a copy: Caveats is shared with the value the caller still holds.
	c.Caveats = append(append([]string{}, c.Caveats...), scanCapCaveat(limit))
	return c
}

// NoteScanCap is the rebalance side of the same disclosure.
func (c RebalanceScorecard) NoteScanCap(limit int) RebalanceScorecard {
	c.ScanTruncated, c.ScanLimit = true, limit
	c.DenominatorNote = c.DenominatorNote + " " + scanCapNote(limit)
	c.Caveats = append(append([]string{}, c.Caveats...), scanCapCaveat(limit))
	return c
}
