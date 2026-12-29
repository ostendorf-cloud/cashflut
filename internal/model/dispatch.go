// SPDX-License-Identifier: Elastic-2.0

package model

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
	ai "github.com/ostendorf-cloud/ai-go"

	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
)

// Dispatch identifies the disclosure under which the input was prepared.
type Dispatch struct {
	User, Space, Revision uuid.UUID
	People                []sqlcgen.ListPeopleNamesRow
	Reserved              func()
	Check                 func(context.Context, *sqlcgen.Queries) error
}

type (
	guardKey      struct{}
	authorization struct {
		dispatch   Dispatch
		testSource ai.Source
		denied     error
	}
)

type guardedStore struct {
	ai.Postgres
	service *Service
}

// Reserve runs after ai-go selects its actual source. The revision changes
// in the credential write itself, even if the caller of Save disconnects.
func (g guardedStore) Reserve(ctx context.Context, id string, source ai.Source, estimate int64, limits ai.Limits) (string, error) {
	auth, ok := ctx.Value(guardKey{}).(*authorization)
	if !ok {
		return "", ai.ErrOperatorDenied
	}
	d := auth.dispatch
	var receipt string
	_, err := g.service.change(ctx, d.User, d.Space, func(q *sqlcgen.Queries, o Space) error {
		if o.Revision != d.Revision || id != d.Space.String() {
			return ErrChanged
		}
		if auth.testSource != "" {
			if source != auth.testSource {
				return ErrChanged
			}
		} else if !o.Enabled || o.Source != string(source) {
			return fault.AISwitchedOff
		}
		if d.People != nil {
			current, err := q.ListPeopleNames(ctx)
			if err != nil {
				return fmt.Errorf("check names before dispatch: %w", err)
			}
			if !slices.Equal(current, d.People) {
				return ErrChanged
			}
		}
		if d.Check != nil {
			if err := d.Check(ctx, q); err != nil {
				return err
			}
		}
		var err error
		receipt, err = g.Postgres.Reserve(ctx, id, source, estimate, limits)
		if err != nil {
			return fmt.Errorf("reserve usage: %w", err)
		}
		return nil
	})
	if err != nil {
		auth.denied = err
		return "", fmt.Errorf("authorize dispatch: %w", err)
	}
	if d.Reserved != nil {
		d.Reserved()
	}
	return receipt, nil
}

// Complete sends once. No database lock waits for a provider response.
func (s *Service) Complete(ctx context.Context, d Dispatch, r ai.Request, sorting bool) (ai.Result, error) {
	o, err := s.change(ctx, d.User, d.Space, nil)
	if err != nil {
		return ai.Result{}, err
	}
	if !o.Enabled || o.Revision != d.Revision {
		return ai.Result{}, fault.AISwitchedOff
	}
	client := s.client
	if sorting {
		client = s.sorting
	}
	auth := &authorization{dispatch: d}
	result, err := client.Complete(context.WithValue(ctx, guardKey{}, auth), d.Space.String(), r)
	if auth.denied != nil {
		err = auth.denied
	}
	if err != nil {
		return result, fmt.Errorf("complete request: %w", err)
	}
	return result, nil
}

// Limited reports whether a daily allowance prevented a send.
func Limited(err error) bool {
	return errors.Is(err, ai.ErrInstallationLimit) || errors.Is(err, ai.ErrOperatorLimit) || errors.Is(err, ai.ErrOwnLimit)
}

// Tokens counts only the usage reported by the provider.
func Tokens(u ai.Usage) int64 {
	var total int64
	if u.Input != nil {
		total += int64(*u.Input)
	}
	if u.Output != nil {
		total += int64(*u.Output)
	}
	return total
}
