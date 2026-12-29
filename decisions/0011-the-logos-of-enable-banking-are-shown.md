---
status: accepted
date: 2026-12-28
---

# The logos of Enable Banking are shown

## Context

The list of banks of Enable Banking has a field for the address of a logo. The logo is the mark of a bank.

The terms, read on 2026-12-28:

- The [Terms of Service](https://enablebanking.com/terms/) do not mention logos, trademarks, brands or caching. The API, its documentation "and associated materials" belong to Enable Banking. They grant a limited, revocable right of access for personal use or evaluation, and "No other rights are granted."
- The [API reference](https://enablebanking.com/docs/api/reference/) gives a `logo` per bank, says that a suffix of the address resizes it, and names no condition for its use.
- So there is neither a permission nor a ban. The trademark rights of the banks are not addressed.

## Options

- No logos: an icon for each kind of account.
- Logos that the browser loads from Enable Banking.
- Logos that the server fetches and serves.

## Decision

Cashflut shows the logos of Enable Banking. The owner decided this on 2026-12-28. The server fetches a logo when somebody first looks at it, keeps it in PostgreSQL and serves it. It fetches it again after 30 days.

## Consequences

- The browser sends no request to Enable Banking for a logo.
- No logo of a real bank is in the repository, the tests, a screenshot or the landing page. The stub bank draws an invented one.
- Every place that shows a logo also works without one.
