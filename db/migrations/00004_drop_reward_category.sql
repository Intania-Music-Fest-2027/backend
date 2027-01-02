-- +goose Up
ALTER TABLE rewards DROP COLUMN category;
DROP TYPE reward_category;

-- +goose Down
CREATE TYPE reward_category AS ENUM ('eng_exclusive', 'general');
ALTER TABLE rewards ADD COLUMN category reward_category NOT NULL DEFAULT 'general';
ALTER TABLE rewards ALTER COLUMN category DROP DEFAULT;
