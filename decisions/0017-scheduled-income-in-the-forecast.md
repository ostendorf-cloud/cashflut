---
status: accepted
date: 2026-12-30
---

# Schedule confirmed income in the forecast

## Context

A salary averaged across months before the receiving account was active understates income. A rent transfer can also remain in the average after its contract has been projected.

## Options

- Average all receipts. An early salary can appear again before month end and a raise takes months to show.
- Use the payment choices and terms of [0016](0016-payment-choices-and-dated-terms.md) for both directions.

## Decision

Use the second option. Remove settled bookings from every historical calculation. Schedule open receipts and costs once, using the share and terms for each due date. A transfer or contribution needs an unambiguous match to a confirmed payment. Suggestions stay in the average.

For each currency, use at most twelve consecutive months through last month with bookings on every active liquid account. Ignore each first month. Require three months before showing estimates. Check coverage before removing claims.

Keep the interest exclusions, tax estimates and returning principal of [0013](0013-forecast-projects-interest-and-returning-deposits.md), which this decision supersedes. Keep savings and estimated interest out of the comparison with goals.

## Consequences

An account with only a balance changes the starting point. A quiet month can shorten the history. Bookings in every month cannot prove that imports are complete. A raise affects the forecast on the first eligible due date and the comparison with goals through the twelve full months ahead.
