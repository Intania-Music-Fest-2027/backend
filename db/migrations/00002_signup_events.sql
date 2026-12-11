-- +goose Up
CREATE TYPE account_kind AS ENUM ('student', 'staff', 'external');
CREATE TYPE signup_outcome AS ENUM ('closed', 'to_form', 'signed_up');

CREATE TABLE signup_events (
    id uuid NOT NULL DEFAULT uuidv7(),
    account_kind account_kind NOT NULL,
    outcome signup_outcome NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT signup_events_pkey PRIMARY KEY (id)
);

-- +goose Down
DROP TABLE signup_events;
DROP TYPE signup_outcome;
DROP TYPE account_kind;
