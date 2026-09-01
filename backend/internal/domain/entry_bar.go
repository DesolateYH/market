package domain

import "time"

// FundSubscriptionCutoffHour is the hour, in market time, from which an order is
// confirmed at the NEXT trading day's net value instead of today's. Chinese
// open-end funds confirm a subscription placed before 15:00 at that day's net
// value and everything from then on at the following day's; an ETF bought on
// exchange has the same practical boundary, because the close is 15:00.
const FundSubscriptionCutoffHour = 15

/*
EntryBarDate is the earliest calendar day whose net value an order following a
piece of advice could actually have been confirmed at.

Settling advice at the day it was written is only right while the market is
still open. A run that finishes in the evening is read once the day's net value
is already fixed — and the model that wrote it had the day's close in its own
market context — so crediting it with that day's price both buys at a level
nobody could transact at and grades the call on a move it already knew about.
Measured accuracy feeds the calibration lines in both prompts, so an inflated
number does not stay a display problem: it teaches the model to be more
confident than its record deserves.

A calendar day, not a trading day. The caller resolves it against a real net
value series, and that is what knows about weekends and holidays — so a Friday
evening names Saturday and the series turns that into Monday, with no special
case here.
*/
func EntryBarDate(at time.Time, loc *time.Location) string {
	if at.IsZero() {
		return ""
	}
	local := at.In(loc)
	if local.Hour() >= FundSubscriptionCutoffHour {
		local = local.AddDate(0, 0, 1)
	}
	return local.Format("2006-01-02")
}
