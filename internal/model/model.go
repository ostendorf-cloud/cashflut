// SPDX-License-Identifier: Elastic-2.0

// Package model authorizes model settings and dispatch for one space.
package model

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	ai "github.com/ostendorf-cloud/ai-go"

	"github.com/ostendorf-cloud/cashflut/internal/config"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/events"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
)

var (
	// ErrChanged requires a fresh disclosure before resuming.
	ErrChanged  = &fault.Error{Status: 409, Code: "ai_changed"}
	forbidden   = &fault.Error{Status: 403, Code: "ai_forbidden"}
	unconfirmed = &fault.Error{Status: 409, Code: "ai_unconfirmed"}
	limited     = &fault.Error{Status: 429, Code: "ai_limit"}
)

// Service keeps the library transactions on their own pool so that concurrent
// space locks cannot exhaust the connections needed by the library.
type Service struct {
	store           ai.Postgres
	pool            *pgxpool.Pool
	policy          config.AI
	client, sorting *ai.Service
}

// New configures both daily thresholds against the same usage ledger.
func New(pool, storage *pgxpool.Pool, policy config.AI, key []byte, executor ai.Executor) (*Service, error) {
	cfg := policy.OperatorConfig()
	cfg.AllowOwn = policy.AllowOwn
	cfg.Executor = executor
	store := ai.Postgres{Pool: storage}
	s := &Service{store: store, pool: pool, policy: policy}
	newClient := func(sorting bool) (*ai.Service, error) {
		client, err := ai.NewWithAdmission(cfg, store, ai.NewSecret(string(key)), policy.Admission(guardedStore{store, s}, sorting))
		if err != nil {
			return nil, fmt.Errorf("configure model: %w", err)
		}
		return client, nil
	}
	var err error
	s.client, err = newClient(false)
	if err != nil {
		return nil, err
	}
	s.sorting, err = newClient(true)
	if err != nil {
		return nil, err
	}
	return s, nil
}

// Space describes the effective recipient and the current consent of a member.
type Space struct {
	household                                            bool
	AutoApply                                            bool
	Threshold                                            int
	AutomationConfirmed, AutomationPending               bool
	ID, Revision                                         uuid.UUID
	Source, Provider, Destination, Model                 string
	Supplier                                             *uuid.UUID
	AllowOwn, AllowOperator, Enabled, Confirmed, Pending bool
	Used                                                 int64
	Limit                                                *int64
}

// Status combines installation usage with the spaces of one person.
type Status struct {
	Available               bool
	Model                   string
	DailyTokens, TokensUsed int64
	Spaces                  []Space
}

// Status refreshes the disclosure when the operator changes the destination.
func (s *Service) Status(ctx context.Context, user uuid.UUID) (Status, error) {
	status := Status{Available: s.policy.Enabled(), Model: s.policy.Model, DailyTokens: s.policy.DailyTokens, Spaces: []Space{}}
	var rows []sqlcgen.ListAISpacesRow
	err := db.InUserTx(ctx, s.pool, user, func(q *sqlcgen.Queries) error {
		var err error
		rows, err = q.ListAISpaces(ctx, user)
		if err != nil {
			return fmt.Errorf("list spaces: %w", err)
		}
		status.TokensUsed, err = q.ModelUsage(ctx, sqlcgen.ModelUsageParams{})
		if err != nil {
			return fmt.Errorf("read usage: %w", err)
		}
		return nil
	})
	if err != nil {
		return Status{}, err
	}
	for _, r := range rows {
		space, err := s.change(ctx, user, r.SpaceID, nil)
		if err != nil {
			return Status{}, err
		}
		status.Spaces = append(status.Spaces, space)
	}
	return status, nil
}

type operation func(*sqlcgen.Queries, Space) error

func (s *Service) change(ctx context.Context, user, id uuid.UUID, fn operation) (Space, error) {
	var out Space
	var refusal error
	err := db.InUserTx(ctx, s.pool, user, func(q *sqlcgen.Queries) error {
		if _, err := q.LockSpace(ctx, id); err != nil {
			if db.IsNoRows(err) {
				return fault.NotFound
			}
			return fmt.Errorf("lock space: %w", err)
		}
		membership, err := q.GetOwnSpace(ctx, sqlcgen.GetOwnSpaceParams{ID: id, UserID: user})
		if err != nil {
			if db.IsNoRows(err) {
				return fault.NotFound
			}
			return fmt.Errorf("check membership: %w", err)
		}
		out, err = s.current(ctx, q, id)
		out.household = membership.Kind == "household"
		if err != nil || fn == nil {
			return err
		}
		if err = fn(q, out); err != nil {
			var f *fault.Error
			if errors.As(err, &f) {
				refusal = f
				return nil
			}
			return err
		}
		out, err = s.current(ctx, q, id)
		return err
	})
	if err != nil {
		return Space{}, err
	}
	return out, refusal
}

func (s *Service) current(ctx context.Context, q *sqlcgen.Queries, id uuid.UUID) (Space, error) {
	subject := id.String()
	listed := s.policy.OperatorSubjects == nil || slices.Contains(s.policy.OperatorSubjects, subject)
	allowed := s.policy.SubjectDailyTokens == nil || *s.policy.SubjectDailyTokens > 0
	o := Space{ID: id, Source: "none", AllowOwn: s.policy.AllowOwn, AllowOperator: s.policy.Enabled() && listed && allowed}
	choice, err := s.client.Resolve(ctx, subject)
	unreadable := errors.Is(err, ai.ErrKey)
	if err != nil && !unreadable && !errors.Is(err, ai.ErrNoModel) {
		return Space{}, fault.Unavailable
	}
	// Keep the supplier visible for removal, but never fall back on a key error.
	if unreadable {
		choice = ai.Choice{}
	}
	if !o.AllowOwn || unreadable {
		record, err := s.store.Read(ctx, subject)
		if err != nil {
			return Space{}, fault.Unavailable
		}
		if record != nil {
			uid, err := uuid.Parse(record.SupplierID())
			if err != nil {
				return Space{}, fault.Unavailable
			}
			o.Supplier = &uid
		}
	}
	if choice.Source == ai.Operator && !o.AllowOperator {
		choice = ai.Choice{}
	}
	if choice.Source != "" {
		o.Source, o.Model, o.Provider = string(choice.Source), choice.Model.Name, string(choice.Model.Provider)
		endpoint, err := url.Parse(choice.Model.Endpoint)
		if err != nil {
			return Space{}, fault.Unavailable
		}
		o.Destination = endpoint.Scheme + "://" + endpoint.Host
		if choice.Source == ai.Own {
			_, supplier, err := s.client.SettingsWithSupplier(ctx, subject)
			uid, parseErr := uuid.Parse(supplier)
			if err != nil || parseErr != nil {
				return Space{}, fault.Unavailable
			}
			o.Supplier = &uid
			o.Destination = choice.Model.Endpoint
		} else {
			o.Limit = s.policy.SubjectDailyTokens
		}
		o.Used, err = q.ModelUsage(ctx, sqlcgen.ModelUsageParams{SpaceID: &id, Source: o.Source})
		if err != nil {
			return Space{}, fmt.Errorf("read space usage: %w", err)
		}
	}
	// Bump the version when the data sent to the provider changes.
	raw, err := json.Marshal([]any{"v1", choice, o.Supplier})
	if err != nil {
		return Space{}, fault.Unavailable
	}
	identity := fmt.Sprintf("%x", sha256.Sum256(raw))
	d, err := q.ReadDisclosure(ctx, id)
	if err != nil && !db.IsNoRows(err) {
		return Space{}, fmt.Errorf("read disclosure: %w", err)
	}
	o.AutoApply, o.Threshold = d.AutoApply, int(d.AutoApplyThreshold)
	if db.IsNoRows(err) {
		o.AutoApply, o.Threshold = true, 95
	}
	if d.DisclosureIdentity == nil || *d.DisclosureIdentity != identity || d.DisclosureRevision == nil {
		o.Revision = uuid.Must(uuid.NewV7())
		o.Pending, o.AutomationPending = true, true
		if err := q.ReplaceDisclosure(ctx, sqlcgen.ReplaceDisclosureParams{ID: uuid.Must(uuid.NewV7()), SpaceID: id, Revision: &o.Revision, Identity: &identity}); err != nil {
			return Space{}, fmt.Errorf("replace disclosure: %w", err)
		}
		return o, nil
	}
	o.AutomationConfirmed, o.AutomationPending = d.AutomationConfirmed, d.AutomationPending
	o.Revision, o.Confirmed, o.Pending, o.Enabled = *d.DisclosureRevision, d.Confirmed, d.Pending, d.Enabled && !d.Pending && o.Source != "none"
	return o, nil
}

func (s *Service) update(ctx context.Context, user, id uuid.UUID, fn operation) (Space, error) {
	return s.change(ctx, user, id, func(q *sqlcgen.Queries, o Space) error {
		if err := fn(q, o); err != nil {
			return err
		}
		return events.Announce(ctx, q, user)
	})
}

// Confirm records only the current member’s decision for this revision.
func (s *Service) Confirm(ctx context.Context, user, id, revision uuid.UUID, automation bool) (Space, error) {
	return s.update(ctx, user, id, func(q *sqlcgen.Queries, o Space) error {
		if revision != o.Revision {
			return ErrChanged
		}
		if o.Source == "none" {
			return fault.AIUnavailable
		}
		ok, err := q.ConfirmModel(ctx, sqlcgen.ConfirmModelParams{SpaceID: id, Revision: revision})
		if err != nil {
			return fmt.Errorf("confirm model: %w", err)
		}
		if !ok {
			return ErrChanged
		}
		if automation {
			acknowledged, err := q.AcknowledgeAutomation(ctx, sqlcgen.AcknowledgeAutomationParams{SpaceID: id, Revision: revision})
			if err != nil {
				return fmt.Errorf("acknowledge automatic sorting: %w", err)
			}
			if !acknowledged {
				return ErrChanged
			}
		}
		return switchModel(ctx, q, id, true)
	})
}

func switchModel(ctx context.Context, q *sqlcgen.Queries, id uuid.UUID, on bool) error {
	if err := q.SetAISpace(ctx, sqlcgen.SetAISpaceParams{ID: uuid.Must(uuid.NewV7()), SpaceID: id, Enabled: on}); err != nil {
		return fmt.Errorf("set model switch: %w", err)
	}
	if !on {
		if err := q.CloseProposals(ctx, sqlcgen.CloseProposalsParams{SpaceID: id, Disabled: true}); err != nil {
			return fmt.Errorf("close proposals: %w", err)
		}
		if err := q.ClearSuggestionsOfSpace(ctx, id); err != nil {
			return fmt.Errorf("clear suggestions: %w", err)
		}
	}
	return nil
}

// Switch requires confirmation to enable and invalidates consent on withdrawal.
func (s *Service) Switch(ctx context.Context, user, id uuid.UUID, on bool, autoApply *bool, threshold *int) (Space, error) {
	return s.update(ctx, user, id, func(q *sqlcgen.Queries, o Space) error {
		if on && o.Source == "none" {
			return fault.AIUnavailable
		}
		if on && o.Pending {
			return unconfirmed
		}
		if autoApply != nil || threshold != nil {
			params := sqlcgen.SetAutomationParams{SpaceID: id, Active: autoApply}
			if threshold != nil {
				if *threshold < 0 || *threshold > 100 {
					return fault.Invalid
				}
				n := int16(*threshold)
				params.Threshold = &n
			}
			if err := q.SetAutomation(ctx, params); err != nil {
				return fmt.Errorf("save automatic sorting settings: %w", err)
			}
		}
		renew := o.household && threshold != nil && *threshold != o.Threshold
		if !on || renew {
			rev := uuid.Must(uuid.NewV7())
			d, err := q.ReadDisclosure(ctx, id)
			if err != nil {
				return fmt.Errorf("read revision: %w", err)
			}
			if err := q.ReplaceDisclosure(ctx, sqlcgen.ReplaceDisclosureParams{ID: uuid.Must(uuid.NewV7()), SpaceID: id, Revision: &rev, Identity: d.DisclosureIdentity}); err != nil {
				return fmt.Errorf("renew disclosure: %w", err)
			}
		}
		if on && renew {
			return nil
		}
		return switchModel(ctx, q, id, on)
	})
}

// Draft carries write-only settings tied to the revision the person saw.
type Draft struct {
	Selected    bool
	Revision    uuid.UUID
	Credentials ai.Credentials
}

func validate(d Draft) error {
	m := d.Credentials.Model
	if len(m.Name) > 256 || len(m.Endpoint) > 2048 || strings.ContainsAny(m.Endpoint, "\\ \t\r\n") || !strings.HasPrefix(m.Endpoint, "https://") {
		return fault.Invalid
	}
	// Reject obvious local destinations without resolving a draft. The
	// transport checks the actual address again when it connects.
	u, err := url.Parse(m.Endpoint)
	if err != nil || u.Hostname() == "" || u.User != nil || strings.ContainsAny(m.Endpoint, "?#") {
		return fault.Invalid
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if ip, err := netip.ParseAddr(host); err == nil {
		if !ip.Unmap().IsGlobalUnicast() || ip.Unmap().IsPrivate() {
			return fault.Invalid
		}
	} else if !strings.Contains(host, ".") || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return fault.Invalid
	}
	return nil
}

func safe(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ai.ErrForbidden), errors.Is(err, ai.ErrOperatorDenied):
		return forbidden
	case errors.Is(err, ai.ErrInvalid):
		return fault.Invalid
	case errors.Is(err, ai.ErrInstallationLimit), errors.Is(err, ai.ErrOperatorLimit), errors.Is(err, ai.ErrOwnLimit):
		return limited
	default:
		return fault.Unavailable
	}
}

// Save changes the model and its supplier without sending data.
func (s *Service) Save(ctx context.Context, user, id uuid.UUID, d Draft) (Space, error) {
	return s.update(ctx, user, id, func(_ *sqlcgen.Queries, o Space) error {
		if d.Revision != o.Revision {
			return ErrChanged
		}
		if err := validate(d); err != nil {
			return err
		}
		if d.Selected {
			return fault.Invalid
		}
		return safe(s.client.SaveWithSupplier(ctx, id.String(), user.String(), d.Credentials))
	})
}

// Remove deletes the saved key even if own models are no longer allowed.
func (s *Service) Remove(ctx context.Context, user, id, revision uuid.UUID) (Space, error) {
	return s.update(ctx, user, id, func(_ *sqlcgen.Queries, o Space) error {
		if revision != o.Revision {
			return ErrChanged
		}
		return safe(s.client.Remove(ctx, id.String()))
	})
}

// Test uses synthetic inputs and returns only a fixed diagnostic.
func (s *Service) Test(ctx context.Context, user, id uuid.UUID, d Draft) (string, error) {
	for _, feature := range []ai.Capability{ai.CapabilityJSONSchema, ai.CapabilityTools} {
		o, err := s.change(ctx, user, id, nil)
		if err != nil {
			return "", err
		}
		if d.Revision != o.Revision {
			return "", ErrChanged
		}
		auth := &authorization{dispatch: Dispatch{User: user, Space: id, Revision: d.Revision}, testSource: ai.Own}
		var diag ai.Diagnostic
		check := context.WithValue(ctx, guardKey{}, auth)
		if d.Selected {
			m := d.Credentials.Model
			if o.Source == "none" || m.Endpoint != o.Destination || string(m.Provider) != o.Provider || m.Name != o.Model {
				return "", ErrChanged
			}
			auth.testSource = ai.Source(o.Source)
			diag, err = s.client.CheckCapabilityForSupplier(check, id.String(), user.String(), feature, 1024)
		} else {
			if err := validate(d); err != nil {
				return "", err
			}
			diag, err = s.client.CheckOwnCapabilityForSupplier(check, id.String(), user.String(), d.Credentials, feature, 1024)
		}
		if auth.denied != nil {
			if Limited(auth.denied) {
				return "", limited
			}
			return "", auth.denied
		}
		if diag.Status == ai.Unsupported {
			if feature == ai.CapabilityTools {
				return "tools", nil
			}
			return "schema", nil
		}
		if diag.Reason != "" {
			return map[ai.DiagnosticReason]string{ai.ReasonKeyRefused: "refused", ai.ReasonModelUnknown: "unknown", ai.ReasonUnreachable: "unreachable", ai.ReasonProviderLimit: "limited", ai.ReasonUnclear: "inconclusive"}[diag.Reason], nil
		}
		if err != nil {
			return "", safe(err)
		}
	}
	return "success", nil
}
