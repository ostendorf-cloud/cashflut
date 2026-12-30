---
status: superseded
superseded_by: 0017-scheduled-income-in-the-forecast
date: 2026-12-28
---

# The forecast projects interest and returning deposits

## Context

[Decision 0009](0009-the-forecast-adds-up-every-booking.md) computed the forecast from every booking of the counted liquid accounts, without contract payments, and left fixed-term deposits out. With entered interest rates on savings accounts and fixed-term deposits, booked past interest would be counted twice if it stayed in the usual change, and fixed-term deposits with an entered end date become liquid again when they end.

## Options

- Keep all past interest in the usual change and leave fixed-term deposits out: past interest is counted twice once rates are entered, and a maturing deposit is invisible in the forecast.
- Exclude booked interest for accounts with an entered rate and project interest and maturing deposits on their due dates.

## Decision

The usual change and the range still come from every booking of the counted liquid accounts, without the payments of contracts, which are projected on their due dates, and without the interest bookings of savings accounts with a rate in force. When a fixed-term deposit in the same currency still pays interest, interest bookings on current accounts of that currency are also excluded from the usual change. The view `counted_transactions` still gives the split into income, spending and saved, and the rest is shown as moved.

Expected interest from entered terms is added in the months in which it is due. A fixed-term deposit stays out of today's liquid balance, and its principal returns in the month its term ends unless a later term is entered.

## Consequences

- A transfer between two counted accounts still cancels out, and money moved to a depot, loan or fixed-term deposit still lowers the usual change.
- A contract paid by a transfer or contribution still counts twice.
- An interest booking that lacks the category `income.interest`, the bank classification `interest` and the ISO code `INTR` can count twice in the usual change.
- **Left per month** leaves estimated interest out so savings goals, which subtract expected interest on their side, do not count it twice.
