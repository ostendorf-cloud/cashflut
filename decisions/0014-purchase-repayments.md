---
status: accepted
date: 2026-12-29
---

# Purchase repayments

## Context

A ticket bought in January can be paid back in March as part of a salary. The person wants the cost of travel in January and the income earned in March. The bank still booked both amounts in full.

## Options

- Count the repayment in March. January still shows the entire cost.
- Reduce both bookings by the linked amount. This changes past statistics and keeps the dates and amounts of cash movements intact.

## Decision

Use the second option. Sum active links at each end before filtering by month or category. In the invoker view `counted_transactions`, classify by the original sign and current category. Apply shared links before multiplying by the share. Keep full precision at 100 percent. Otherwise round each share to cents, halves away from zero. Subtract a private link across spaces from the person's remaining share once. A later shared link has priority and can invalidate a private link.

## Consequences

- Statistics, budgets and projects use `adjusted`. A purchase with a nonzero original share stays in the list even when the remaining cost is zero. Each total equals the sum of its rows. Rounded shares can differ from the household total by cents.
- Household figures and answers limited to one space exclude private links across spaces. Scoped answers use `scoped`.
- Forecasts use the booked share in `amount`. Undo restores the cost and income without moving money.

## Amendment of 2026-12-31

Changing a percentage or counting mode keeps a confirmed private link. While the person has access, apply only the amount covered by the dated share after shared repayments. Apply that amount at both ends, in order of confirmation. Restoring coverage restores the offset. A later shared repayment still takes priority. Leaving the household releases the private link.
