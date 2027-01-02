---
status: accepted
date: 2027-01-02
---

# Compute salary periods on read and name them by month

## Context

A person can count the overview, the statistics and the budgets from one salary to the next. The first day moves with each booking of the salary. Budget limits, sent alerts, addresses and existing clients identify a period by `YYYY-MM`.

## Options

- Store each period. A corrected, late or deleted booking then needs a repair of stored rows and of everything that refers to them.
- Give `month` of the API a new meaning. Existing clients would get other days for the same request.
- Compute the periods on each read and keep a month as the name.

## Decision

Use the third option. `internal/contract/period.go` builds the periods from the due day of the chosen income and its matched bookings. Only the choice is stored.

Each period has the month of its due date as its name, or the month after when the due day is after the 15th. Names are unique and consecutive, because a monthly income has one due date per month.

Clients opt in with `period=own`. Then `month`, `from` and `to` name periods of the person. Without it, every answer stays on calendar months.

The period of the person who looks applies, also in the view of the household and to its budgets.

The card on the overview and the low money alert call `overview.Load`. No second calculation of what is left may exist.

## Consequences

- Changing the salary or a booking also changes past periods and carried amounts. Changing back restores them.
- The name of the running period can be one month ahead of the calendar. Clients read it from the answer.
- Two members can see different sums for the same household.
- Only monthly income can start a period.
