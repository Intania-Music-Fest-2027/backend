-- +goose Up
TRUNCATE users, codes, activities, rewards, signup_events RESTART IDENTITY CASCADE;
DELETE FROM site_settings;
INSERT INTO site_settings DEFAULT VALUES;
