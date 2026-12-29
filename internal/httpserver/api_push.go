// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/push"
)

func (a *api) GetPushConfig(context.Context, gen.GetPushConfigRequestObject) (gen.GetPushConfigResponseObject, error) {
	return gen.GetPushConfig200JSONResponse{PublicKey: optional(a.Push.PublicKey())}, nil
}

func (a *api) CreatePushSubscription(ctx context.Context, r gen.CreatePushSubscriptionRequestObject) (gen.CreatePushSubscriptionResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	id, err := a.Push.Subscribe(ctx, userFrom(ctx).ID, push.Subscription{
		Endpoint: r.Body.Endpoint, P256dh: r.Body.Keys.P256dh, Auth: r.Body.Keys.Auth, Locale: string(r.Body.Locale),
	})
	if err != nil {
		return nil, err
	}
	return gen.CreatePushSubscription201JSONResponse{Id: id}, nil
}

func (a *api) DeletePushSubscription(ctx context.Context, r gen.DeletePushSubscriptionRequestObject) (gen.DeletePushSubscriptionResponseObject, error) {
	if err := a.Push.Unsubscribe(ctx, userFrom(ctx).ID, r.Id); err != nil {
		return nil, err
	}
	return gen.DeletePushSubscription204Response{}, nil
}

func toPushSettings(s push.Settings) gen.PushSettings {
	return gen.PushSettings{
		ConsentEnding: s.ConsentEnding, SyncFailing: s.SyncFailing, UnusualCharge: s.UnusualCharge,
		DoubleCharge: s.DoubleCharge, LowLeftover: s.LowLeftover, NoticeDate: s.NoticeDate,
		DepositEnding: s.DepositEnding, OfferEnding: s.OfferEnding, LowLeftoverBelow: s.LowLeftoverBelow,
	}
}

func (a *api) GetPushSettings(ctx context.Context, _ gen.GetPushSettingsRequestObject) (gen.GetPushSettingsResponseObject, error) {
	settings, err := a.Push.Settings(ctx, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	return gen.GetPushSettings200JSONResponse(toPushSettings(settings)), nil
}

func (a *api) UpdatePushSettings(ctx context.Context, r gen.UpdatePushSettingsRequestObject) (gen.UpdatePushSettingsResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	settings, err := a.Push.SaveSettings(ctx, userFrom(ctx).ID, push.Change{
		ConsentEnding: r.Body.ConsentEnding, SyncFailing: r.Body.SyncFailing, UnusualCharge: r.Body.UnusualCharge,
		DoubleCharge: r.Body.DoubleCharge, LowLeftover: r.Body.LowLeftover, NoticeDate: r.Body.NoticeDate,
		DepositEnding: r.Body.DepositEnding, OfferEnding: r.Body.OfferEnding, LowLeftoverBelow: r.Body.LowLeftoverBelow,
	})
	if err != nil {
		return nil, err
	}
	return gen.UpdatePushSettings200JSONResponse(toPushSettings(settings)), nil
}
