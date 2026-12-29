---
status: accepted
date: 2026-12-29
---

# The sign-in has its own schema and role

## Context

Sign-in, sessions, passwords, passkeys and second factors come from the library accounts-go, which brings its own tables. One of them is called `accounts`, like the table of the bank accounts. The library works without a person in the transaction, so the policies per space cannot bind its queries.

## Options

- The tables of accounts-go in `public`: the name `accounts` is taken.
- A schema of its own, used by `cashflut_app`: every financial query could also read password hashes and sessions.
- A schema of its own with a role of its own: one more connection, one more Secret and one more step for the operator.
- The API on a host of its own, as before: the cookies with `__Host-`, the check against forged requests and the passkeys belong to one host.

## Decision

The tables are in the schema `accounts_go`. Only the role `cashflut_accounts` reaches them, and it reaches no financial table. Row-level security is on and forced there. The server checks both roles at start and refuses a wrong one. A person has the same ID in `users` and in `accounts_go.accounts`. The web app and the API have one origin, with the API below `/v1`.

## Consequences

- An operator creates three roles. The migration stops before its first change while `cashflut_accounts` is missing.
- A change that touches both schemas, such as the first sign-in or a deletion, is two transactions. Each such step can run again.
- A backup holds both schemas from the same moment.
- The key `CASHFLUT_SECRETS_ENCRYPTION_KEY` also protects the secrets of the authenticator apps, through a key derived from it.
