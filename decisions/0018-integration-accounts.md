---
status: accepted
date: 2026-12-30
---

# Each integration creates its own accounts

## Context

Two bank accesses can report the same account. Parqet can report the same cash as a bank. Equal balances alone cannot tell us whether two accounts hold the same money.

## Options

- Let the person attach a source to an existing account. A second source then needs rules for which balance and bookings to keep.
- Keep accounts separate and let the person choose which ones count.

## Decision

Each connection creates its own accounts in the personal space. This applies to Enable Banking, Parqet and future providers such as FinTS. Existing manual links stay in place.

On renewal, match only within that connection. A bank uses the identification hash or the IBAN and currency. Parqet uses the portfolio and part. Keep the account ID and the person's settings.

This replaces the assumption in [0002](0002-imported-rows-and-bank-rows.md) that a new bank connection can attach to a manual account. Its rules for matching imported and bank rows within one account still apply.

## Consequences

Both balances count until the manager switches an account off. Cashflut warns the owner about possible duplicates. Switching an account off stops updates and excludes its balance and bookings from totals, including past totals. Switching it back on restores the same history.
