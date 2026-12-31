// SPDX-License-Identifier: Elastic-2.0

package worker

import (
	"testing"

	"github.com/ostendorf-cloud/cashflut/internal/bank"
)

func TestRemainingPending(t *testing.T) {
	t.Parallel()
	booked := bank.Transaction{Booked: true, BookingDate: "2026-03-01", Amount: "-7.10", Currency: "EUR", CounterpartyName: "Shop", Purpose: "Fruit, tea"}
	pending := booked
	pending.Booked = false
	pending.Amount = "-7.1"
	pending.Purpose = "mandatereference:,creditorid:,remittanceinformation:" + booked.Purpose
	if Tuple(pending) == Tuple(booked) {
		t.Fatal("raw identity changed")
	}
	other, ref := pending, pending
	other.Amount = "7.10"
	ref.Reference = "second"
	bookedRef := booked
	bookedRef.Reference = "first"
	counts := map[string]int{paymentKey(booked): 1, paymentKey(bookedRef): 1}
	left := remainingPending([]bank.Transaction{pending, other, pending, ref}, counts)
	if len(left) != 3 || left[0].Amount != other.Amount || left[1].Purpose != pending.Purpose || left[2].Reference != ref.Reference {
		t.Fatal("lost distinct or repeated entries")
	}
	ref.Reference = "first"
	if len(remainingPending([]bank.Transaction{ref}, counts)) != 0 {
		t.Fatal("reference did not match")
	}
}
