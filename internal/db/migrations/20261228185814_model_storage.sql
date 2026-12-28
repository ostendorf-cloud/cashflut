-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
REVOKE ALL ON ai_go_version, ai_models, ai_operator_totals, ai_subject_totals, ai_reservations FROM cashflut_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON ai_models TO cashflut_app;
GRANT SELECT, INSERT, UPDATE ON ai_operator_totals, ai_subject_totals, ai_reservations TO cashflut_app;

-- The old workers have stopped. Keep the old counters for an offline
-- rollback. The library ledger survives a Down and must never be added twice.
INSERT INTO ai_subject_totals (subject_id, source, day, tokens)
SELECT space_id::text, 'operator', used_on, used_tokens FROM ai_spaces
WHERE used_on = (now() AT TIME ZONE 'UTC')::date
ON CONFLICT (subject_id, source, day) DO NOTHING;

INSERT INTO ai_operator_totals (day, tokens)
SELECT used_on, sum(used_tokens) FROM ai_spaces
WHERE used_on = (now() AT TIME ZONE 'UTC')::date GROUP BY used_on
ON CONFLICT (day) DO NOTHING;

-- +goose Down
REVOKE SELECT, INSERT, UPDATE, DELETE ON ai_models FROM cashflut_app;
REVOKE SELECT, INSERT, UPDATE ON ai_operator_totals, ai_subject_totals, ai_reservations FROM cashflut_app;
