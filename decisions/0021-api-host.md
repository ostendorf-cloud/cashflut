---
status: accepted
date: 2027-01-01
---

# The API can have its own host

## Context

Decision 0012 gave the web app and the API one origin. The owner decided on 2027-01-01 that the API of a product gets a host of its own, such as `api.example.com` beside `app.example.com`. The browser then calls the API directly, and other clients use the same address. Installations with one host must keep working.

## Options

- One origin only, as in 0012: a program that is not the web app would call the API through the host of the web app.
- Cookies with `Domain` for both hosts: every other host of the domain would receive the session.
- The account operations behind a proxy on the host of the web app: the API would have two public addresses.
- Cookies of the API host alone, and the CSRF value in a response header for the web app.

## Decision

This record replaces only the part "The web app and the API have one origin" of 0012. Its schema, its role and the shared ID of a person stay in force.

`CASHFLUT_PUBLIC_URL` is the address of the API and `CASHFLUT_APP_URL` the one of the web app. Without `CASHFLUT_PUBLIC_URL`, or with two equal values, both keep one origin and the server sends no CORS header. The paths start with `/v1` in both cases.

With two origins, both have the same scheme and belong to the same site, because a browser sends `SameSite=Lax` cookies of the API only then. The cookies keep the prefix `__Host-`, and none has `Domain`. The API allows the exact origin of the web app and shows the CSRF value to it in `X-CSRF-Token`. The web app keeps this value in a session cookie of its own host, so that every tab can read it. A write still needs the origin, both cookies of the API and the header.

The provider of the sign-in, the bank and the depot provider lead back to the API, which leads on to the web app. Passkeys, links in mails and notifications stay with the web app. The service worker still only shows notifications, as 0003 says.

## Consequences

- An operator registers new redirect addresses before the switch. Nothing answers for the API on the host of the web app afterwards.
- Everybody signs in again after the switch. Accounts, passkeys, bank consents and depot tokens stay.
- The CSRF value is readable on the host of the web app. It is worth nothing without the session cookie, which scripts cannot read.
- Two hosts of different sites are refused at start.
