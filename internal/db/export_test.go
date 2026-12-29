// SPDX-License-Identifier: Elastic-2.0

package db_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/dbtest"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
)

func TestRepaymentExportIsolation(t *testing.T) {
	t.Parallel()
	url := dbtest.NewMigrated(t)
	owner, app := connect(t, url), connect(t, dbtest.AppURL(t, url))
	h := uuid.New()
	exec(t, owner, "INSERT INTO spaces (id,kind,name) VALUES ($1,'household','h')", h)
	a, b := newPerson(), newPerson()
	seed(t, owner, a, h)
	seed(t, owner, b, h)
	// One shared link has a different manager at each end.
	exec(t, owner, "UPDATE repayment_allocations SET payment_id=$1 WHERE payment_id=$2", b.sharedTransaction, a.sharedTransaction)
	for _, p := range []person{a, b} {
		err := db.InUserTx(t.Context(), app, p.id, func(q *sqlcgen.Queries) error {
			rows, err := q.ExportRepayments(t.Context(), p.id)
			if err != nil {
				return err
			}
			var personal, shared int
			for _, row := range rows {
				switch {
				case row.SpaceID == p.personal && row.PaymentID == p.transaction:
					personal++
				case row.SpaceID == h && row.PaymentID == p.sharedTransaction && p.id == b.id:
					shared++
				default:
					t.Error("exported a link without managing both accounts")
				}
			}
			wantShared := 0
			if p.id == b.id {
				wantShared = 1
			}
			if personal != 1 || shared != wantShared {
				t.Error("wrong number of exported links")
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
