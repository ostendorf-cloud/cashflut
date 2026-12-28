// SPDX-License-Identifier: Elastic-2.0

package worker

import (
	"maps"
	"slices"
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/bank"
)

// closing is what one booking says about a balance. amount is empty when it gives none.
type closing struct {
	// at is zero when the bank gives no time.
	at     time.Time
	amount string
}

// day holds the bookings of the latest day of one currency.
type day struct {
	date     string
	bookings []closing
}

// balance returns the balance after the last booking of the day, or nothing when that is open. Only
// times order the bookings of a day, not the order of the answer. A booking without a time may be the
// last one, so it has to agree with the latest of the others.
func (d day) balance() string {
	var last time.Time
	for _, c := range d.bookings {
		if c.at.After(last) {
			last = c.at
		}
	}
	amount, found := "", false
	for _, c := range d.bookings {
		if !c.at.IsZero() && c.at.Before(last) {
			continue
		}
		if found && canonical(c.amount) != canonical(amount) {
			return ""
		}
		amount, found = c.amount, true
	}
	return amount
}

// evidence collects over all pages of a read what the latest booking of each currency says about the
// balance. An entry that is stored already counts as well.
type evidence struct {
	// currency is the one of the account, or empty when the account has none of its own.
	currency string
	latest   map[string]day
}

func newEvidence(currency string) *evidence {
	if currency == "XXX" {
		currency = ""
	}
	return &evidence{currency: currency, latest: map[string]day{}}
}

// add takes a booked entry. In an account without a currency of its own it counts for its own currency
// and for the one of its balance.
func (e *evidence) add(t bank.Transaction) {
	if !t.Booked {
		return
	}
	units := []string{e.currency}
	if e.currency == "" {
		units[0] = t.Currency
		if t.BalanceAfter != nil && t.BalanceAfter.Currency != t.Currency {
			units = append(units, t.BalanceAfter.Currency)
		}
	}
	for _, unit := range units {
		booking := closing{at: t.BookedAt}
		if t.BalanceAfter != nil && t.BalanceAfter.Currency == unit {
			booking.amount = t.BalanceAfter.Amount
		}
		last := e.latest[unit]
		if t.BookingDate > last.date {
			last = day{date: t.BookingDate}
		}
		if t.BookingDate == last.date {
			last.bookings = append(last.bookings, booking)
		}
		e.latest[unit] = last
	}
}

// balances returns the balances that the latest bookings give in the currencies that miss one.
func (e *evidence) balances(supplied map[string]bool) []bank.Balance {
	var out []bank.Balance
	for _, unit := range slices.Sorted(maps.Keys(e.latest)) {
		last := e.latest[unit]
		if amount := last.balance(); amount != "" && !supplied[unit] {
			out = append(out, bank.Balance{Amount: amount, Currency: unit, Date: last.date})
		}
	}
	return out
}
