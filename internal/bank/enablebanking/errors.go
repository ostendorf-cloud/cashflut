// SPDX-License-Identifier: Elastic-2.0

package enablebanking

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	eb "github.com/ostendorf-cloud/enablebanking-go"

	"github.com/ostendorf-cloud/cashflut/internal/bank"
)

// mapError turns an error of the library into one of this module. The library error is never
// wrapped, since its fields can echo identifiers. Its text holds the operation, status and code.
func mapError(err error) error {
	var api *eb.APIError
	isAPI := errors.As(err, &api)

	switch {
	case errors.Is(err, eb.ErrConsentExpired):
		return fmt.Errorf("enablebanking: %w", bank.ErrConsentExpired)
	case errors.Is(err, eb.ErrConsentRevoked):
		return fmt.Errorf("enablebanking: %w", bank.ErrConsentRevoked)
	case errors.Is(err, eb.ErrPSUHeaderNotProvided):
		return bank.ErrRequestData
	case errors.Is(err, eb.ErrRateLimited):
		if isAPI {
			return &bank.RateLimit{RetryAfter: api.RetryAfter}
		}
		return fmt.Errorf("enablebanking: %w", bank.ErrRateLimited)
	case errors.Is(err, eb.ErrUnauthorized), isAPI && api.Status == http.StatusForbidden && api.Code == "":
		return fmt.Errorf("enablebanking: %w", bank.ErrRejected)
	case errors.Is(err, context.Canceled):
		return fmt.Errorf("enablebanking: request: %w", context.Canceled)
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("enablebanking: request: %w", context.DeadlineExceeded)
	case errors.Is(err, eb.ErrInvalidResponse):
		return bank.ErrUnreadable
	default:
		return errors.New("enablebanking: request failed")
	}
}
