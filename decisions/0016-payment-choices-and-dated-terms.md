---
status: accepted
date: 2026-12-30
---

# Keep payment choices and date changes to recurring terms

## Context

A different account or payee can mean a single exception or a permanent change. Following transactions again on each read handles imports and corrections, but cannot distinguish those intentions. Replacing the terms would change earlier results. This decision supersedes [0006](0006-contracts-are-followed-on-each-read.md).

## Options

- Infer all matches again on each read. A person cannot correct a wrong match.
- Store every match. Each writer would need to reconsider later matches after a change.
- Store only deliberate choices and earlier terms. Resolve automatic matches on each read.

## Decision

Use the third option for contracts and recurring income. Serialize changes in the booking's space. Reserve explicit assignments, including the selected occurrence, before automatic matching. Reserve removed payments too. A currency mismatch suspends a choice until it fits again. A one-off payment leaves the amount and calendar unchanged.

A switch starts on the booking date. Keep the previous terms with an exclusive end date. A backdated switch stops at the next recorded switch. The parent holds the current terms and the optional category. The report uses the newest matched booking's category when the parent has none.

Group recipients separately for each viewer. A personal grouping may cross visible spaces. It never changes recognition or another person's figures.

## Consequences

- Detail, history, reports and projections use the same claims. An undo removes choices with the deleted booking. A booking kept after a bank match keeps its identifier and choice.
- A move between spaces drops incompatible choices, prior terms and category references. Links moving together on the same account survive.
- Only the current account manager may transfer a contract with documents to a different manager. The server verifies the destination under lock. Account and profile deletion bind confirmation to the affected document set.
- Reads include older explicit choices. A downgrade that would discard personal groups or recurring choices is refused.
