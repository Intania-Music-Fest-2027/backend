-- +goose Up
DROP INDEX users_created_at_idx;
DROP INDEX users_eng_group_idx;
DROP INDEX scans_activity_id_created_at_idx;
DROP INDEX attendance_kind_created_at_idx;
DROP INDEX point_transactions_source_ref_id_idx;
DROP INDEX users_invited_by_idx;

CREATE INDEX point_transactions_ref_id_idx ON point_transactions (ref_id) WHERE source IN ('scan', 'redemption');
CREATE INDEX users_invited_by_idx ON users (invited_by) WHERE invited_by IS NOT NULL;

-- +goose Down
DROP INDEX users_invited_by_idx;
DROP INDEX point_transactions_ref_id_idx;

CREATE INDEX users_invited_by_idx ON users (invited_by);
CREATE INDEX point_transactions_source_ref_id_idx ON point_transactions (source, ref_id);
CREATE INDEX attendance_kind_created_at_idx ON attendance (kind, created_at);
CREATE INDEX scans_activity_id_created_at_idx ON scans (activity_id, created_at);
CREATE INDEX users_eng_group_idx ON users (eng_group);
CREATE INDEX users_created_at_idx ON users (created_at);
