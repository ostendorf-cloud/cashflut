---
status: accepted
date: 2026-12-29
---

# Let the server apply an existing category

## Context

Reviewing each payment repeats work for regular recipients. A model can sound sure and still choose the wrong category. A stranger controls the text of a payment.

## Options

- Wait for a person on every payment.
- Apply the model’s choice on its score alone.
- Reduce the score using local decisions and let members undo assignments.

## Decision

After every current member confirms the recipient of the data, send one representative payment per recipient under the same name and number filter and daily budget. Treat labels and payment text as data. Keep history local.

Multiply confidence by the fraction of manual choices for that recipient that agree and by the fraction of earlier automatic assignments in the space that remain uncorrected. Use one for a missing fraction and round down once.

For a consistent group that rules and transfer detection leave unsorted, the server may set an existing category at or above the space threshold. Automatic use starts on at 95 and members can turn it off. Record both scores, source, run and time. Only people create categories and rules. The model cannot write financial figures or make other changes.

Compare proposed names with existing and pending names, including close spellings. After rejection keep only the fingerprint of the normalized name. A different spelling can come back. Discard the draft.

## Consequences

- Hostile text can affect other payments in the group. Mixed groups need review. The score cannot guarantee correctness.
- Applied categories count immediately. Suggestions stay separate and count only after manual acceptance. Manual choices, rules and transfers take precedence.
- Members can undo active assignments individually or by run. Later choices survive. Undo and dismissal prevent another request for the same payment.
