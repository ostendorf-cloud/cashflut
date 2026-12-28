# Changelog

## [v0.5.0](https://github.com/ostendorf-cloud/cashflut/compare/v0.4.0...v0.5.0) (2026-12-28)

### Features

- **web:** show the Cashflut version beside the legal links ([#45](https://github.com/ostendorf-cloud/cashflut/pull/45))

### Bug Fixes

- **accounts:** resolve bank balances by currency ([#44](https://github.com/ostendorf-cloud/cashflut/pull/44))
- **bank:** separate manual reads from unattended limits ([#42](https://github.com/ostendorf-cloud/cashflut/pull/42))

## [v0.4.0](https://github.com/ostendorf-cloud/cashflut/compare/v0.3.0...v0.4.0) (2026-12-28)

### Features

- **theme:** give Cashflut its own green primary ([#41](https://github.com/ostendorf-cloud/cashflut/pull/41))
- **ai:** require result references and support reasoning effort ([#39](https://github.com/ostendorf-cloud/cashflut/pull/39))
- **app:** explain missing accounts and offer manual entry ([#35](https://github.com/ostendorf-cloud/cashflut/pull/35))

### Bug Fixes

- **bank:** sync readable entries and retry unreadable entries ([#38](https://github.com/ostendorf-cloud/cashflut/pull/38))
- **bankstub:** complete the consent of every listed bank ([#37](https://github.com/ostendorf-cloud/cashflut/pull/37))

## [v0.3.0](https://github.com/ostendorf-cloud/cashflut/compare/v0.2.0...v0.3.0) (2026-12-27)

### Features

- **web:** sort and search banks by name or BIC ([#32](https://github.com/ostendorf-cloud/cashflut/pull/32))
- **accounts:** edit names and kinds and recognize savings accounts ([#33](https://github.com/ostendorf-cloud/cashflut/pull/33))

## [v0.2.0](https://github.com/ostendorf-cloud/cashflut/compare/v0.1.0...v0.2.0) (2026-12-27)

### Features

- describe the web app and documentation on the privacy page ([#31](https://github.com/ostendorf-cloud/cashflut/pull/31))
- name the copies at Hetzner on the privacy page ([#29](https://github.com/ostendorf-cloud/cashflut/pull/29))
- **web:** share the ui basics and one color scheme across the sites ([#25](https://github.com/ostendorf-cloud/cashflut/pull/25))

### Bug Fixes

- **web:** keep the settings error page after a language switch ([#28](https://github.com/ostendorf-cloud/cashflut/pull/28))
- **web:** set language and title on the error page ([#27](https://github.com/ostendorf-cloud/cashflut/pull/27))

## v0.1.0 (2026-12-27)

### Breaking Changes

- **chart:** add the documentation site ([#21](https://github.com/ostendorf-cloud/fintrack/pull/21))

### Features

- keep documents at contracts ([#24](https://github.com/ostendorf-cloud/fintrack/pull/24))
- add tax marks with receipts and an export per year ([#22](https://github.com/ostendorf-cloud/fintrack/pull/22))
- announce unusual and double charges, leftover and notice dates ([#20](https://github.com/ostendorf-cloud/fintrack/pull/20))
- add the landing page of Cashflut ([#19](https://github.com/ostendorf-cloud/fintrack/pull/19))
- add projects that group spending, with a budget ([#18](https://github.com/ostendorf-cloud/fintrack/pull/18))
- add savings goals and a 12-month forecast ([#16](https://github.com/ostendorf-cloud/fintrack/pull/16))
- show the net worth per currency, with depots kept by hand ([#15](https://github.com/ostendorf-cloud/fintrack/pull/15))
- answer questions about your own data with a model ([#14](https://github.com/ostendorf-cloud/fintrack/pull/14))
- suggest categories with a model the operator runs ([#13](https://github.com/ostendorf-cloud/fintrack/pull/13))
- add budgets per category for a person and a household ([#12](https://github.com/ostendorf-cloud/fintrack/pull/12))
- find recurring payments and contracts and show fixed costs ([#9](https://github.com/ostendorf-cloud/fintrack/pull/9))
- show statistics per person and per household ([#8](https://github.com/ostendorf-cloud/fintrack/pull/8))
- sort transactions into categories by rules and by hand ([#7](https://github.com/ostendorf-cloud/fintrack/pull/7))
- install the web app and send push notifications ([#6](https://github.com/ostendorf-cloud/fintrack/pull/6))
- import bank files, add manual accounts and export data ([#5](https://github.com/ostendorf-cloud/fintrack/pull/5))
- publish images, the Helm chart and the documentation site ([#4](https://github.com/ostendorf-cloud/fintrack/pull/4))
- sync on a schedule, show pending entries and warn of consent end ([#3](https://github.com/ostendorf-cloud/fintrack/pull/3))
- add the base and first slice of the finance overview ([#1](https://github.com/ostendorf-cloud/fintrack/pull/1))

### Bug Fixes

- **docs:** give each preview image more time in the build ([#23](https://github.com/ostendorf-cloud/fintrack/pull/23))

### Performance

- make statistics faster and limit them per person ([#11](https://github.com/ostendorf-cloud/fintrack/pull/11))
