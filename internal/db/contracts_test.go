// SPDX-License-Identifier: Elastic-2.0

package db_test

import (
	"context"
	"encoding/binary"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/dbtest"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
)

func transferAccounts(t *testing.T, owner *pgxpool.Pool) person {
	t.Helper()
	p := newPerson()
	exec(t, owner, `INSERT INTO users (id,issuer,subject,email) VALUES ($1,'i',$2,$2 || '@example.com')`, p.id, p.id.String())
	exec(t, owner, `INSERT INTO spaces (id,kind,name) VALUES ($1,'personal','p')`, p.personal)
	exec(t, owner, `INSERT INTO space_members (id,space_id,kind,user_id) VALUES (gen_random_uuid(),$1,'personal',$2)`, p.personal, p.id)
	exec(t, owner, `INSERT INTO categories (id,space_id,name,kind) VALUES ($1,$2,'Transfers','transfer')`, p.category, p.personal)
	exec(t, owner, `INSERT INTO accounts (id,space_id,managed_by,name,kind,currency)
		SELECT gen_random_uuid(),$1,$2,n::text,'current','EUR' FROM generate_series(0,7) n`, p.personal, p.id)
	exec(t, owner, `INSERT INTO balances (id,space_id,account_id,as_of,amount,currency)
		SELECT gen_random_uuid(),space_id,id,'2026-01-01',1,'EUR' FROM accounts WHERE space_id=$1`, p.personal)
	return p
}

func TestRecurringTransferPages(t *testing.T) {
	t.Parallel()
	const size = 8000
	for _, tc := range []struct {
		name              string
		matched, repeated bool
	}{
		{"unmatched", false, false},
		{"matched", true, false},
		{"repeated", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			url := dbtest.NewMigrated(t)
			owner := connect(t, url)
			app := connect(t, dbtest.AppURL(t, url))
			p := transferAccounts(t, owner)
			// Reverse the amounts on the income side so later pages need earlier counterparts.
			exec(t, owner, `INSERT INTO transactions (id,space_id,account_id,source_key,booking_date,amount,currency,category_id,category_source,raw_payload,key_id)
		SELECT lpad(to_hex(2*n+side),32,'0')::uuid,a.space_id,a.id,(2*n+side)::text,'2026-01-02',
		(CASE WHEN $3::boolean THEN 1 WHEN side=0 THEN n ELSE $2+1-n END)
		* (CASE WHEN side=0 THEN -1 WHEN $4::boolean THEN 1 ELSE 10000 END),'EUR',$5,'manual','r','k'
		FROM generate_series(1,$2::integer) n CROSS JOIN generate_series(0,1) side
		CROSS JOIN accounts a WHERE a.space_id=$1 AND a.name=((2*n+side)%8)::text`, p.personal, size, tc.repeated, tc.matched, p.category)
			exec(t, owner, "ANALYZE transactions")
			err := db.InUserTx(t.Context(), app, p.id, func(q *sqlcgen.Queries) error {
				for side := range 2 {
					params := sqlcgen.ListChargesParams{UserID: p.id, FromDate: "2026-01-01", MaxRows: 2000}
					for start := 1; start <= size; start += 2000 {
						ids, err := readTransfers(t.Context(), q, params, side, tc.matched)
						if err != nil {
							return fmt.Errorf("side %d start %d: %w", side, start, err)
						}
						if len(ids) != 2000 {
							return fmt.Errorf("side %d start %d: got %d rows", side, start, len(ids))
						}
						for i, id := range ids {
							var want uuid.UUID
							binary.BigEndian.PutUint64(want[8:], uint64(2*(start+i)+side))
							if id != want {
								return fmt.Errorf("side %d: wrong booking at %d", side, start+i)
							}
						}
						date := "2026-01-02"
						params.AfterDate, params.AfterID = &date, &ids[len(ids)-1]
					}
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func readTransfers(ctx context.Context, q *sqlcgen.Queries, p sqlcgen.ListChargesParams, side int, matched bool) ([]uuid.UUID, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var ids []uuid.UUID
	check := func(id uuid.UUID, restricted, paired bool) error {
		if !restricted || paired != matched {
			return fmt.Errorf("side %d row %d: restricted=%t paired=%t", side, len(ids), restricted, paired)
		}
		ids = append(ids, id)
		return nil
	}
	if side == 0 {
		rows, err := q.ListCharges(ctx, p)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			if err := check(r.ID, r.Restricted, r.Paired); err != nil {
				return nil, err
			}
		}
	} else {
		rows, err := q.ListIncome(ctx, sqlcgen.ListIncomeParams(p))
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			if err := check(r.ID, r.Restricted, r.Paired); err != nil {
				return nil, err
			}
		}
	}
	return ids, nil
}

func TestRecurringCounterparts(t *testing.T) {
	t.Parallel()
	url := dbtest.NewMigrated(t)
	owner := connect(t, url)
	app := connect(t, dbtest.AppURL(t, url))
	p := transferAccounts(t, owner)
	hidden := transferAccounts(t, owner)
	exec(t, owner, `UPDATE accounts SET enabled=false WHERE name='2'`)
	exec(t, owner, `UPDATE accounts SET currency='USD' WHERE name='3'`)
	exec(t, owner, `UPDATE balances SET currency='USD' WHERE account_id IN (SELECT id FROM accounts WHERE name='3')`)
	contribution := uuid.New()
	exec(t, owner, `INSERT INTO categories(id,space_id,name,kind) VALUES ($1,$2,'Contribution','contribution')`, contribution, p.personal)
	exec(t, owner, `INSERT INTO transactions (id,space_id,account_id,source_key,booking_date,amount,currency,category_id,category_source,raw_payload,key_id)
		SELECT lpad(to_hex(n),32,'0')::uuid,a.space_id,a.id,n::text,date '2026-01-02'+offset_days,amount,a.currency,
		CASE WHEN a.space_id=$1 THEN $2::uuid WHEN n=7 THEN $3::uuid ELSE $4::uuid END,'manual','r','k'
		FROM (VALUES
		(1,'0',-1,0),(2,'0',-2,0),(3,'0',-3,0),(4,'0',-4,0),(5,'0',-5,0),(6,'0',-6,0),(7,'0',-7,0),
		-- Only the second charge has a counterpart on another eligible account.
		(8,'0',1,0),(9,'0',1,0),
		(10,'0',2,0),(11,'0',2,0),(12,'1',2,0),
		(13,'1',3,1),(14,'3',4,0),(15,'2',5,0),(16,'1',6,0),(17,'1',7,0)
 ) AS v(n,account,amount,offset_days)
		JOIN accounts a ON a.name=v.account AND a.space_id=CASE WHEN n=16 THEN $1 ELSE $5::uuid END`,
		hidden.personal, hidden.category, contribution, p.category, p.personal)
	err := db.InUserTx(t.Context(), app, p.id, func(q *sqlcgen.Queries) error {
		params := sqlcgen.ListChargesParams{UserID: p.id, FromDate: "2026-01-01", MaxRows: 7}
		rows, err := q.ListCharges(t.Context(), params)
		if err != nil {
			return err
		}
		if len(rows) != 7 {
			return fmt.Errorf("got %d charges", len(rows))
		}
		for i, r := range rows {
			if !r.Restricted || r.Paired != (i == 1) {
				return fmt.Errorf("charge %d: restricted=%t paired=%t", i+1, r.Restricted, r.Paired)
			}
		}
		date := rows[5].BookingDate
		params.AfterDate, params.AfterID = &date, &rows[5].ID
		rows, err = q.ListCharges(t.Context(), params)
		if err != nil {
			return err
		}
		if len(rows) != 1 || !rows[0].Restricted || rows[0].Paired {
			return fmt.Errorf("expected only an unpaired contribution")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
