---
status: accepted
date: 2026-12-31
---

# Report in euros using dated ECB reference rates

## Context

A person with income in euros and spending in dollars needs one remainder. Existing clients read currency groups and files in the booked currencies.

## Options

- Convert totals at today's rate. The same past month changes with every new rate.
- Value each contribution on its own date and sum the rounded cents.

## Decision

Use the second option. Keep native matching, inputs and settlement amounts. Clients opt in with `reporting=EUR`. Omission preserves native reports and files.

Import public ECB quotes independently of reads. Divide the signed amount after attribution and repayment adjustments by the last quote on or before its date. Round halves away from zero. A delayed quote corrects covered dates. Keep existing quotes for identical dates. Use today for future estimates and cap period ends at today.

Prefer the budget in the booked currency for each space, category and period. Otherwise use the EUR budget. For the common EUR forecast apply [0017](0017-scheduled-income-in-the-forecast.md) across all active liquid accounts before removing settled payments. Native forecasts keep separate histories.

## Consequences

Count each excluded booking once before paging. Missing balances and scheduled payments are separate. Withhold the low-money alert for incomplete projections. A change to a quote's coverage can change a closed month and its carryover.
