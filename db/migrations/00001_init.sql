-- +goose Up
CREATE TYPE user_type AS ENUM ('eng_student', 'chula_student', 'chula_staff', 'chula_alumni', 'other');
CREATE TYPE registration_round AS ENUM ('eng', 'chula', 'external');
CREATE TYPE role AS ENUM ('user', 'staff', 'admin');
CREATE TYPE point_source AS ENUM ('inviter', 'invitee', 'redeem', 'scan', 'redemption', 'admin');
CREATE TYPE reward_category AS ENUM ('eng_exclusive', 'general');
CREATE TYPE attendance_kind AS ENUM ('food_ticket', 'event_entry');

CREATE TABLE users (
    id uuid NOT NULL DEFAULT uuidv7(),
    email varchar(255) NOT NULL,
    student_id char(10),
    year smallint,
    faculty char(2),
    user_type user_type NOT NULL,
    user_type_other varchar(100),
    first_name varchar(100) NOT NULL,
    last_name varchar(100) NOT NULL,
    nickname varchar(50),
    phone varchar(10) NOT NULL,
    gender text NOT NULL,
    eng_group text,
    invite_code char(6) NOT NULL,
    invited_by uuid,
    eng_granted boolean NOT NULL DEFAULT false,
    round registration_round NOT NULL,
    role role NOT NULL DEFAULT 'user',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT users_pkey PRIMARY KEY (id),
    CONSTRAINT users_email_key UNIQUE (email),
    CONSTRAINT users_student_id_key UNIQUE (student_id),
    CONSTRAINT users_invite_code_key UNIQUE (invite_code),
    CONSTRAINT users_invited_by_fkey FOREIGN KEY (invited_by) REFERENCES users (id) ON DELETE SET NULL,
    CONSTRAINT users_email_lower_check CHECK (email = lower(email)),
    CONSTRAINT users_invite_code_upper_check CHECK (invite_code = upper(invite_code)),
    CONSTRAINT users_invite_code_length_check CHECK (char_length(invite_code) = 6),
    CONSTRAINT users_invited_by_self_check CHECK (invited_by <> id),
    CONSTRAINT users_year_check CHECK (year > 0),
    CONSTRAINT users_eng_group_check CHECK ((eng_group IS NOT NULL) = (user_type = 'eng_student')),
    CONSTRAINT users_user_type_other_check CHECK ((user_type_other IS NOT NULL) = (user_type = 'other')),
    CONSTRAINT users_eng_student_faculty_check CHECK ((user_type = 'eng_student') = (faculty IS NOT DISTINCT FROM '21')),
    CONSTRAINT users_student_id_check CHECK ((student_id IS NOT NULL) = (user_type IN ('eng_student', 'chula_student'))),
    CONSTRAINT users_round_external_check CHECK (NOT (round = 'external') OR user_type IN ('chula_staff', 'chula_alumni', 'other')),
    CONSTRAINT users_external_user_type_check CHECK (NOT (user_type IN ('chula_alumni', 'other')) OR round = 'external'),
    CONSTRAINT users_round_eng_check CHECK (NOT (round = 'eng') OR user_type = 'eng_student')
);
CREATE INDEX users_invited_by_idx ON users (invited_by);
CREATE INDEX users_created_at_idx ON users (created_at);
CREATE INDEX users_eng_group_idx ON users (eng_group);

CREATE TABLE point_transactions (
    id uuid NOT NULL DEFAULT uuidv7(),
    user_id uuid NOT NULL,
    amount integer NOT NULL,
    source point_source NOT NULL,
    ref_id uuid,
    reason text,
    created_by uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT point_transactions_pkey PRIMARY KEY (id),
    CONSTRAINT point_transactions_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE,
    CONSTRAINT point_transactions_created_by_fkey FOREIGN KEY (created_by) REFERENCES users (id) ON DELETE SET NULL,
    CONSTRAINT point_transactions_amount_check CHECK (amount <> 0),
    CONSTRAINT point_transactions_admin_reason_check CHECK (source <> 'admin' OR reason IS NOT NULL)
);
CREATE INDEX point_transactions_user_id_created_at_idx ON point_transactions (user_id, created_at);
CREATE INDEX point_transactions_source_ref_id_idx ON point_transactions (source, ref_id);

CREATE TABLE codes (
    id uuid NOT NULL DEFAULT uuidv7(),
    code varchar(32) NOT NULL,
    name varchar(100),
    points integer NOT NULL,
    max_users integer,
    allow_repeat boolean NOT NULL DEFAULT false,
    is_active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT codes_pkey PRIMARY KEY (id),
    CONSTRAINT codes_code_key UNIQUE (code),
    CONSTRAINT codes_code_upper_check CHECK (code = upper(code)),
    CONSTRAINT codes_points_check CHECK (points > 0),
    CONSTRAINT codes_max_users_check CHECK (max_users > 0)
);

CREATE TABLE redeems (
    id uuid NOT NULL DEFAULT uuidv7(),
    code_id uuid NOT NULL,
    user_id uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT redeems_pkey PRIMARY KEY (id),
    CONSTRAINT redeems_code_id_fkey FOREIGN KEY (code_id) REFERENCES codes (id) ON DELETE RESTRICT,
    CONSTRAINT redeems_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);
CREATE INDEX redeems_code_id_user_id_idx ON redeems (code_id, user_id);

CREATE TABLE activities (
    id uuid NOT NULL DEFAULT uuidv7(),
    name varchar(150) NOT NULL,
    description text,
    points integer NOT NULL,
    allow_repeat boolean NOT NULL DEFAULT false,
    sort_order integer NOT NULL DEFAULT 0,
    is_active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT activities_pkey PRIMARY KEY (id),
    CONSTRAINT activities_points_check CHECK (points > 0)
);

CREATE TABLE scans (
    id uuid NOT NULL DEFAULT uuidv7(),
    activity_id uuid NOT NULL,
    user_id uuid NOT NULL,
    created_by uuid,
    idempotency_key uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT scans_pkey PRIMARY KEY (id),
    CONSTRAINT scans_idempotency_key_key UNIQUE (idempotency_key),
    CONSTRAINT scans_activity_id_fkey FOREIGN KEY (activity_id) REFERENCES activities (id) ON DELETE RESTRICT,
    CONSTRAINT scans_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE,
    CONSTRAINT scans_created_by_fkey FOREIGN KEY (created_by) REFERENCES users (id) ON DELETE SET NULL
);
CREATE INDEX scans_activity_id_user_id_idx ON scans (activity_id, user_id);
CREATE INDEX scans_activity_id_created_at_idx ON scans (activity_id, created_at);

CREATE TABLE rewards (
    id uuid NOT NULL DEFAULT uuidv7(),
    name varchar(150) NOT NULL,
    description text,
    image_url text,
    category reward_category NOT NULL,
    points integer NOT NULL,
    stock integer,
    sort_order integer NOT NULL DEFAULT 0,
    allow_repeat boolean NOT NULL DEFAULT false,
    is_visible boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT rewards_pkey PRIMARY KEY (id),
    CONSTRAINT rewards_points_check CHECK (points >= 0),
    CONSTRAINT rewards_stock_check CHECK (stock >= 0)
);

CREATE TABLE redemptions (
    id uuid NOT NULL DEFAULT uuidv7(),
    user_id uuid,
    reward_id uuid NOT NULL,
    points integer NOT NULL,
    created_by uuid,
    idempotency_key uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT redemptions_pkey PRIMARY KEY (id),
    CONSTRAINT redemptions_idempotency_key_key UNIQUE (idempotency_key),
    CONSTRAINT redemptions_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE SET NULL,
    CONSTRAINT redemptions_reward_id_fkey FOREIGN KEY (reward_id) REFERENCES rewards (id) ON DELETE RESTRICT,
    CONSTRAINT redemptions_created_by_fkey FOREIGN KEY (created_by) REFERENCES users (id) ON DELETE SET NULL
);
CREATE INDEX redemptions_user_id_created_at_idx ON redemptions (user_id, created_at);
CREATE INDEX redemptions_reward_id_idx ON redemptions (reward_id);

CREATE TABLE attendance (
    user_id uuid NOT NULL,
    kind attendance_kind NOT NULL,
    created_by uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT attendance_pkey PRIMARY KEY (user_id, kind),
    CONSTRAINT attendance_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE,
    CONSTRAINT attendance_created_by_fkey FOREIGN KEY (created_by) REFERENCES users (id) ON DELETE SET NULL
);
CREATE INDEX attendance_kind_created_at_idx ON attendance (kind, created_at);

CREATE TABLE site_settings (
    id smallint NOT NULL DEFAULT 1,
    round_eng_open boolean NOT NULL DEFAULT false,
    round_chula_open boolean NOT NULL DEFAULT false,
    round_external_open boolean NOT NULL DEFAULT false,
    group_rank_page_open boolean NOT NULL DEFAULT false,
    reward_page_open boolean NOT NULL DEFAULT false,
    map_page_open boolean NOT NULL DEFAULT false,
    eng_inviter_points integer NOT NULL DEFAULT 2,
    eng_invitee_points integer NOT NULL DEFAULT 2,
    other_inviter_points integer NOT NULL DEFAULT 1,
    other_invitee_points integer NOT NULL DEFAULT 1,
    redeem_open boolean NOT NULL DEFAULT false,
    reward_eng_visible boolean NOT NULL DEFAULT false,
    reward_general_visible boolean NOT NULL DEFAULT false,
    redemption_eng_open boolean NOT NULL DEFAULT false,
    redemption_general_open boolean NOT NULL DEFAULT false,
    food_ticket_open boolean NOT NULL DEFAULT false,
    event_entry_open boolean NOT NULL DEFAULT false,
    scan_open boolean NOT NULL DEFAULT false,
    registration_target integer NOT NULL DEFAULT 12000,
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT site_settings_pkey PRIMARY KEY (id),
    CONSTRAINT site_settings_id_check CHECK (id = 1)
);

-- +goose StatementBegin
CREATE FUNCTION set_updated_at() RETURNS trigger AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER users_set_updated_at BEFORE UPDATE ON users FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER site_settings_set_updated_at BEFORE UPDATE ON site_settings FOR EACH ROW EXECUTE FUNCTION set_updated_at();

INSERT INTO site_settings DEFAULT VALUES;

-- +goose Down
DROP TABLE attendance;
DROP TABLE redemptions;
DROP TABLE rewards;
DROP TABLE scans;
DROP TABLE activities;
DROP TABLE redeems;
DROP TABLE codes;
DROP TABLE point_transactions;
DROP TABLE site_settings;
DROP TABLE users;
DROP FUNCTION set_updated_at();
DROP TYPE attendance_kind;
DROP TYPE reward_category;
DROP TYPE point_source;
DROP TYPE role;
DROP TYPE registration_round;
DROP TYPE user_type;
