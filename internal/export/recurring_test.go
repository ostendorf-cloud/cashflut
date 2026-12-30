// SPDX-License-Identifier: Elastic-2.0

package export_test

import (
	"bytes"
	"encoding/csv"
	"math/big"
	"testing"
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/contract"
	"github.com/ostendorf-cloud/cashflut/internal/export"
)

func TestRecurringPageIncludesEachEstimateOnce(t *testing.T) {
	t.Parallel()
	day := time.Date(2026, time.March, 1, 0, 0, 0, 0, time.UTC)
	states, _ := contract.Follow([]contract.Contract{{Terms: contract.Terms{Due: day, Interval: contract.Monthly, Name: "Salary", Amount: "100", Currency: "EUR"}}}, nil, nil, day)
	entry := contract.Entry{State: states[0], Estimate: true, Part: big.NewRat(50, 1), Monthly: big.NewRat(50, 1)}
	income := &contract.Group{Cadence: contract.Cadence{Income: true, Interval: contract.Monthly, Currency: "EUR"}, Items: []contract.Entry{entry}}
	bonus := entry
	bonus.Estimate = false
	bonus.Interval = contract.Quarterly
	bonus.Name = "Bonus"
	bonus.Monthly = big.NewRat(1667, 100)
	quarterly := &contract.Group{Cadence: contract.Cadence{Income: true, Interval: contract.Quarterly, Currency: "EUR"}, Items: []contract.Entry{bonus}}
	data, err := export.Recurring(contract.Report{Groups: []*contract.Group{income, quarterly}, Page: []*contract.Group{quarterly, income}})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || len(rows[1]) != 13 || rows[1][7] != "Bonus" || rows[1][11] != "false" || rows[2][0] != "income" || rows[2][8] != "50.00" || rows[2][11] != "true" {
		t.Fatal("expected the confirmed bonus before the estimate with its share and flag")
	}
}
