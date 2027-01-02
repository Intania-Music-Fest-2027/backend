-- +goose Up
ALTER TABLE site_settings
    DROP COLUMN reward_eng_visible,
    DROP COLUMN reward_general_visible,
    DROP COLUMN redemption_eng_open,
    DROP COLUMN redemption_general_open;

-- +goose Down
ALTER TABLE site_settings
    ADD COLUMN reward_eng_visible boolean NOT NULL DEFAULT false,
    ADD COLUMN reward_general_visible boolean NOT NULL DEFAULT false,
    ADD COLUMN redemption_eng_open boolean NOT NULL DEFAULT false,
    ADD COLUMN redemption_general_open boolean NOT NULL DEFAULT false;
