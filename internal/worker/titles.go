// SPDX-License-Identifier: Elastic-2.0

package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/account"
	"github.com/ostendorf-cloud/cashflut/internal/category"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/events"
	"github.com/ostendorf-cloud/cashflut/internal/title"
)

const (
	// titleBatch is how many stored entries get a title in one transaction.
	titleBatch = 200
	// titlesEvery is how often all people are looked at again. An older server that still runs stores
	// entries without a title.
	titlesEvery = time.Hour
)

// titlePass is where the pass over the stored entries is. It lives in memory: after a restart the pass
// begins again and finds only the entries that still have no title.
type titlePass struct {
	// next is when a pass may begin.
	next time.Time
	// user is the person whose entries are read, or the last one that is done while active is false.
	user   uuid.UUID
	active bool
	// after is the last entry that was looked at, also when it could not be read.
	after uuid.UUID
	// changed counts the entries of the person that got a title.
	changed int64
}

// titleKind is the kind that is stored: what the bank says, else the direction of the amount. It is
// never empty, which marks an entry as read.
func titleKind(kind, amount string) string {
	if kind != "" {
		return kind
	}
	return title.Direction(amount)
}

func fallback(text string) *string {
	if text = title.First(clean(text)); text == "" {
		return nil
	}
	return &text
}

// EnrichOnce gives one batch of stored bank entries the title that a sync gives a new one, from the
// sealed answer of the bank and without a request to it. It also renews the suggested names of the
// accounts of a person. An entry that cannot be opened keeps what it has and is tried again in the next
// pass.
func (w *Worker) EnrichOnce(ctx context.Context) error {
	p := &w.titles
	if !p.active {
		if w.o.Now().Before(p.next) {
			return nil
		}
		var user uuid.UUID
		err := db.InTx(ctx, w.o.Pool, func(q *sqlcgen.Queries) (err error) {
			user, err = q.NextUser(ctx, p.user)
			return err
		})
		if db.IsNoRows(err) {
			*p = titlePass{next: w.o.Now().Add(titlesEvery)}
			return nil
		}
		if err != nil {
			return fmt.Errorf("find the next person: %w", err)
		}
		*p = titlePass{user: user, active: true}
	}
	next := *p
	err := db.InUserTx(ctx, w.o.Pool, p.user, func(q *sqlcgen.Queries) (err error) {
		next, err = w.enrich(ctx, q, *p)
		return err
	})
	if err != nil {
		// The others go on. This person is tried again in the next pass.
		*p = titlePass{user: p.user}
		return err
	}
	*p = next
	return nil
}

func (w *Worker) enrich(ctx context.Context, q *sqlcgen.Queries, p titlePass) (titlePass, error) {
	// The locks of a sort, a sync and a move, in their order.
	if err := account.LockLinked(ctx, q, p.user); err != nil {
		return p, err
	}
	renamed := false
	if p.after == uuid.Nil {
		var err error
		if renamed, err = account.SuggestNames(ctx, q, p.user); err != nil {
			return p, err
		}
	}
	rows, err := q.ListUntitledTransactions(ctx, sqlcgen.ListUntitledTransactionsParams{ManagedBy: p.user, After: p.after, MaxRows: titleBatch})
	if err != nil {
		return p, fmt.Errorf("list the entries without a title: %w", err)
	}
	batch := sqlcgen.SetTitlesParams{}
	for _, row := range rows {
		p.after = row.ID
		raw, err := w.o.Cipher.OpenBytes(row.RawPayload, row.KeyID, "transaction:"+row.ID.String())
		if err != nil {
			continue
		}
		text, kind, err := w.o.Connections.StoredTitle(json.RawMessage(raw))
		if err != nil {
			continue
		}
		batch.Ids = append(batch.Ids, row.ID)
		batch.Fallbacks = append(batch.Fallbacks, title.First(clean(text)))
		batch.Kinds = append(batch.Kinds, titleKind(kind, row.Amount))
	}
	if skipped := len(rows) - len(batch.Ids); skipped > 0 {
		w.o.Logger.WarnContext(ctx, "stored entries could not be read for a title", "count", skipped)
	}
	if len(batch.Ids) > 0 {
		n, err := q.SetTitles(ctx, batch)
		if err != nil {
			return p, fmt.Errorf("store the titles: %w", err)
		}
		p.changed += n
	}
	p.active = len(rows) == titleBatch
	if !p.active && p.changed > 0 {
		// A rule may match a title that the entries did not have.
		if err := category.SortPerson(ctx, q, p.user); err != nil {
			return p, err
		}
	}
	if renamed || len(batch.Ids) > 0 {
		return p, events.Announce(ctx, q, p.user)
	}
	return p, nil
}
