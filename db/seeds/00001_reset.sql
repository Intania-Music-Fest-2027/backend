-- +goose Up
TRUNCATE users, codes, activities, rewards RESTART IDENTITY CASCADE;
DELETE FROM site_settings;
INSERT INTO site_settings DEFAULT VALUES;
