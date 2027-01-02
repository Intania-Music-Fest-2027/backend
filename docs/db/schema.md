# Intania Music Fest — Schema reference

What every table and field means. Schema source: [schema.dbml](schema.dbml)

PostgreSQL 18.

## ER diagram

```mermaid
erDiagram
    users ||--o{ users : "invited_by"
    users ||--o{ point_transactions : "user_id"
    users |o--o{ point_transactions : "created_by"

    codes ||--o{ redeems : "code_id"
    users ||--o{ redeems : "user_id"

    activities ||--o{ scans : "activity_id"
    users ||--o{ scans : "user_id"
    users |o--o{ scans : "created_by"

    rewards ||--o{ redemptions : "reward_id"
    users |o--o{ redemptions : "user_id"
    users |o--o{ redemptions : "created_by"

    users ||--o{ attendance : "user_id"
    users |o--o{ attendance : "created_by"

    users {
        uuid id PK
        varchar email UK
        char student_id UK
        smallint year
        char faculty
        user_type user_type
        varchar user_type_other
        varchar first_name
        varchar last_name
        varchar nickname
        varchar phone
        text gender
        text eng_group
        char invite_code UK
        uuid invited_by FK
        boolean eng_granted
        registration_round round
        role role
        timestamptz created_at
        timestamptz updated_at
    }

    point_transactions {
        uuid id PK
        uuid user_id FK
        int amount
        point_source source
        uuid ref_id
        text reason
        uuid created_by FK
        timestamptz created_at
    }

    codes {
        uuid id PK
        varchar code UK
        varchar name
        int points
        int max_users
        boolean allow_repeat
        boolean is_active
        timestamptz created_at
    }

    redeems {
        uuid id PK
        uuid code_id FK
        uuid user_id FK
        timestamptz created_at
    }

    activities {
        uuid id PK
        varchar name
        text description
        int points
        boolean allow_repeat
        int sort_order
        boolean is_active
        timestamptz created_at
    }

    scans {
        uuid id PK
        uuid activity_id FK
        uuid user_id FK
        uuid created_by FK
        uuid idempotency_key UK
        timestamptz created_at
    }

    rewards {
        uuid id PK
        varchar name
        text description
        text image_url
        reward_category category
        int points
        int stock
        int sort_order
        boolean allow_repeat
        boolean is_visible
        timestamptz created_at
    }

    redemptions {
        uuid id PK
        uuid user_id FK
        uuid reward_id FK
        int points
        uuid created_by FK
        uuid idempotency_key UK
        timestamptz created_at
    }

    attendance {
        uuid user_id PK, FK
        attendance_kind kind PK
        uuid created_by FK
        timestamptz created_at
    }

    site_settings {
        smallint id PK
        boolean round_eng_open
        boolean round_chula_open
        boolean round_external_open
        boolean group_rank_page_open
        boolean reward_page_open
        boolean map_page_open
        int eng_inviter_points
        int eng_invitee_points
        int other_inviter_points
        int other_invitee_points
        boolean redeem_open
        boolean reward_eng_visible
        boolean reward_general_visible
        boolean redemption_eng_open
        boolean redemption_general_open
        boolean food_ticket_open
        boolean event_entry_open
        boolean scan_open
        int registration_target
        timestamptz updated_at
    }

    signup_events {
        uuid id PK
        account_kind account_kind
        signup_outcome outcome
        timestamptz created_at
    }
```

## Conventions

- **`id`:** UUIDv7, default `uuidv7()`. Exceptions: `site_settings` (always `1`) and `attendance` (no id; PK is `(user_id, kind)`).
- **`created_at`:** when the row was created. On event tables (`scans`, `redeems`, `redemptions`, `attendance`, `signup_events`) that is the moment the event happened.
- **`created_by`:** the user who caused the row. For example: the staff member who scanned or confirmed a claim, or the admin who adjusted points. NULL if done by the system or by the user themselves, or if that account was deleted.
- **`updated_at`:** only on tables that get edited (`users`, `site_settings`). The database sets it with a `BEFORE UPDATE` trigger, so the app never writes it.
- **`points`:** always a points amount. What it means depends on the table (earned per use, cost, or amount charged).
- **`allow_repeat`:** the same user can do it again, with no limit.
- **`is_active` / `is_visible`:** soft on/off for admin-managed items. Items that have been used can't be deleted (`restrict`), so switch them off instead.
- **Deleting a user is a hard delete.** The `on delete` column in each table below says what happens to that row.

## Enums

| Enum | Values |
|---|---|
| `user_type` | `eng_student` Engineering student · `chula_student` other Chula student · `chula_staff` Chula staff · `chula_alumni` Chula alumni · `other` general public |
| `registration_round` | `eng` Engineering early-bird round · `chula` Chula round · `external` Gmail / outside round |
| `role` | `user` attendee · `staff` uses every scan page (food ticket, entry, activities, reward claims) · `admin` all back office, including changing other users' roles (never their own) |
| `point_source` | `inviter` · `invitee` · `redeem` · `scan` · `redemption` · `admin` (see [point_transactions](#point_transactions)) |
| `reward_category` | `eng_exclusive` Engineering-only · `general` everyone |
| `attendance_kind` | `food_ticket` food ticket pickup · `event_entry` event entry |
| `account_kind` | the Google account, from its email: `student` `@student.chula.ac.th` · `staff` `@chula.ac.th` · `external` anything else |
| `signup_outcome` | `closed` turned away at login, round not open · `to_form` sent to the sign-up form · `signed_up` submitted the form (see [signup_events](#signup_events)) |

## Tables

### users

Everyone who has signed up, including staff and admins. A row is created only when the sign-up form is submitted, so a row means the user signed up and gave PDPA consent at `created_at`.

| Field | Type | Meaning |
|---|---|---|
| `id` | uuid PK | |
| `email` | varchar UK | Login identity, lower-case. `@student.chula.ac.th` / `@chula.ac.th` = Chula login, anything else = Gmail |
| `student_id` | char(10) UK | Chula student ID from the email. NULL for non-students |
| `year` | smallint | Class year (ชั้นปี) 1, 2, 3 … from the first 2 digits of `student_id`. NULL for non-students |
| `faculty` | char(2) | Faculty code, the last 2 digits of `student_id` (`21` = Engineering). Names are mapped in code. NULL for non-students |
| `user_type` | user_type | Who this person is |
| `user_type_other` | varchar | Free text, only when `user_type = other` |
| `first_name`, `last_name`, `nickname` | varchar | `nickname` is optional |
| `phone` | varchar(10) | Digits only |
| `gender` | text | `male` / `female` / `lgbtq` / `unspecified`, validated by the backend |
| `eng_group` | text | Engineering group: `A`–`T` without `D`, `I`, `O`, plus `Dog` (18 groups), validated by the backend. Only for `eng_student` |
| `invite_code` | char(6) UK | This user's own invite code: 6 chars `0-9A-Z`, upper-case, validated by the backend. Generated without look-alike characters (`0 O 1 I L`) |
| `invited_by` | uuid FK → users | Whose invite code this user entered, on the sign-up form or later with `POST /v1/me/invite`. Only set by these two (or by an admin). **on delete: set null** |
| `eng_granted` | boolean | Admin manually granted ENG reward access |
| `round` | registration_round | Which registration round they came in through |
| `role` | role | Back-office permission level, default `user` |
| `created_at` | timestamptz | Signed up at |
| `updated_at` | timestamptz | Last change to the row, for example a profile edit or a role change |

**Invite codes** are always on (no switch). A user enters at most one invite code: on the sign-up form, or later with `POST /v1/me/invite`. One person's code can be used by at most 100 people (see the invite flow), and both sides get points (`eng_*_points` if the inviter is an `eng_student`, otherwise `other_*_points`). Admin codes (`codes`) are separate and can be limited with `max_users`.

**Invite flow** (`internal/feature/invite`). Codes are generated from `23456789ABCDEFGHJKMNPQRSTUVWXYZ` (no look-alikes). Input is trimmed and upper-cased, then must be 6 chars `0-9A-Z`. Applying a code runs in one transaction: lock the invitee row (`FOR NO KEY UPDATE`, which does not block the foreign-key checks of other invites), reject `ALREADY_INVITED` (409) when `invited_by` is set or the invitee already has an `invitee` row in `point_transactions`, take a transaction-level advisory lock on the code (`pg_advisory_xact_lock`), so requests with the same code run one after another, reject `INVITE_NOT_FOUND` (404) / `SELF_INVITE` (400), count the inviter's users (`users.invited_by` = the inviter, of any role) and reject `INVITE_LIMIT_REACHED` (409) when the count is already 100 (`invite.MaxInvitees`, a constant, not a setting), read the rates from `site_settings` at that moment, set `invited_by` only while it is NULL, then write one `inviter` row and one `invitee` row in `point_transactions` (`created_by` NULL). A rate of 0 writes no row, because `amount <> 0`. `eng_granted` is never touched. The cap is checked only when a code is applied: an inviter who already has more than 100 invitees keeps them, and an invitee deleted later frees a slot, because the count comes from `users`. The inviter keeps the `inviter` points of a deleted invitee, so a freed slot can earn points again. The lock is on the code, not on the inviter's row, because a row lock would block the invitee-row lock of two users who invite each other. `GET /v1/invite/{code}` (public) returns 200 `{ valid, inviterNickname }` for known and unknown codes alike, so it can't be used to find which codes exist. `GET /v1/me/invite` (signed in) returns the user's `inviteCode`, `inviteLink`, `invitedCount`, `invitePoints`, `invited` and `inviterNickname`, or 401 `UNAUTHORIZED` if the user row is gone (like `GET /v1/me`). Its `invitePoints` is the sum of the user's `inviter` rows only (points for friends they invited, not their own invitee bonus).

**Late code entry** (`POST /v1/me/invite`, signed in). A user who has not used an invite code sends `{ "code": "38KHWR" }` and the invite flow above runs in its own transaction. It is always open: no registration phase or setting turns it off. It returns 200 `{ points, inviterNickname }`. `points` is what this user earned, and can be 0. `inviterNickname` is missing when the inviter has no nickname. Errors: `VALIDATION_FAILED` (422) for a missing, blank, or malformed code, `INVITE_NOT_FOUND` (404), `SELF_INVITE` (400), `ALREADY_INVITED` (409), `INVITE_LIMIT_REACHED` (409), and 401 `UNAUTHORIZED` if the user row is gone. Sign-up and late entry share the limit of 100.

**Deleted inviter.** When the inviter's account is deleted, the invitee keeps the points and the `invitee` row (its `ref_id` still holds the deleted id), and `invited_by` becomes NULL. That user cannot enter another code, because the `invitee` row exists. `GET /v1/me/invite` then returns `invited` false. Known gap: when the invitee rate was 0, no `invitee` row exists, so after the inviter is deleted that user can enter a code again.

**Inviter rank** (`GET /v1/admin/invite/rank`, admin only, same 401 and 403 as the dashboard). Ranks users by `invitedCount`: how many users have `invited_by` = them.
- Lists every user, of any role, like the dashboard. Users who invited nobody have `invitedCount` 0 and share the last rank.
- `invitedCount` is counted from `users`, so it drops when an invitee is deleted. `invitePoints` (the sum of the user's `inviter` rows, like `GET /v1/me/invite`) does not.
- Users with the same count share a rank (SQL `rank()`: 1, 2, 2, 4). Within a rank, more `invitePoints` come first, then the older account.
- Each row has `rank`, `userId`, `firstName`, `lastName`, `nickname`, `studentId`, `year`, `faculty`, `engGroup`, `userType`, `invitedCount` and `invitePoints`.
- Pages: `limit` (1–1000, default 50) and `offset` (default 0). `total` is the number of users. The count and the page are read in one read-only `REPEATABLE READ` transaction.

**User list** (`GET /v1/admin/users`, `internal/feature/participants`, admin only, same 401 and 403 as the dashboard). Lists every user, of any role, newest `created_at` first.
- Filters, combined with AND: `role`, `userType`, `round`, `faculty` (2 digits) and `year`.
- `q` (up to 100 chars, any case) matches part of the first and last name, nickname or email, or the start of `student_id`. Extra spaces are ignored, in `q` and in saved names and nicknames. A blank `q` is no filter. `%` and `_` are plain characters.
- Each row has `id`, `firstName`, `lastName`, `nickname`, `year`, `faculty`, `studentId`, `userType`, `role` and `createdAt`. No email or phone.
- Pages: `limit` (1–1000, default 50) and `offset` (default 0). `total` is the number of users that match. The count and the page are read in one read-only `REPEATABLE READ` transaction.
- `q` is in the URL and can hold a name or email. The app logs only the route pattern, never the query string, but Cloud Run request logs may hold the full URL.

**Role change** (`PATCH /v1/admin/users/{id}/role`, admin only) takes `{ "role": "user" | "staff" | "admin" }` and returns the same row as the list. It applies from the user's next request, because the role is read from the database every time.
- Admins can't change their own role: `400 SELF_ROLE_CHANGE`. An unknown user is `404 USER_NOT_FOUND`.
- It locks the admin's and the user's rows in `id` order, then checks again that the caller is an admin. So if two admins demote each other at the same time, only one succeeds, and these changes can never remove the last admin.
- It logs `role_changed` with `admin_id`, `user_id`, and the old and new role. Sending the role the user already has returns 200, writes nothing (`updated_at` stays) and logs nothing.

**Sign-up** (`POST /v1/signup`, `internal/feature/signup`) creates the row. It needs the sign-up cookie from Google sign-in and `pdpaConsent: true`.
- `email`, `student_id`, `year` and `faculty` come from the verified Google account, not the form.
- `user_type`: `eng_student` or `chula_student` for `@student.chula.ac.th` (by faculty). Any other account picks `chula_staff`, `chula_alumni` or `other` on the form; `GET /v1/signup/prefill` tells the form to pre-select `chula_staff` for `@chula.ac.th`.
- The open round comes from `site_settings`: `external` when `round_chula_open` and `round_external_open` are on, else `chula` when `round_chula_open` is on, else `eng` when `round_eng_open` is on, else closed.
- Who may sign up: `eng_student` from the eng round on, `chula_student` from the chula round on, `chula_staff`, `chula_alumni` and `other` only in the external round. Anyone else gets `403 REGISTRATION_CLOSED`.
- `round` is the open round at sign-up. Students can't be `external`, so a student who signs up in the external round gets `chula`.
- A second sign-up for the same email or student id gets `409 ALREADY_SIGNED_UP`.
- `invite_code` (the user's own) comes from the invite module's generator. If two sign-ups race to the same free code, the insert is retried with a new code (up to 3 tries, each in a savepoint).
- The optional `inviterCode` field applies someone else's code in the same transaction (see the invite flow above). Blank (or only spaces) means no inviter. A malformed code gets `422 VALIDATION_FAILED` before the round or account is checked; an unknown code gets `404 INVITE_NOT_FOUND`; a code already used by 100 users gets `409 INVITE_LIMIT_REACHED`. In every case no user is created.

**ENG reward access** isn't a column. A user has it if any of these is true:
- `user_type = eng_student`
- their `invited_by` user is an `eng_student`
- `eng_granted = true`

**Constraints**
- `email = lower(email)` · `invite_code = upper(invite_code)` · `char_length(invite_code) = 6` · `invited_by <> id` · `year > 0`
- `eng_group` is set ⇔ `user_type = eng_student`
- `user_type_other` is set ⇔ `user_type = other`
- `user_type = eng_student` ⇔ `faculty = '21'`. Written null-safe: `(user_type = 'eng_student') = (faculty IS NOT DISTINCT FROM '21')`
- `student_id` is set ⇔ `user_type IN (eng_student, chula_student)`
- `round = external` → `user_type IN (chula_staff, chula_alumni, other)`
- `user_type IN (chula_alumni, other)` → `round = external`
- `round = eng` → `user_type = eng_student`

**Indexes:** `invited_by` (partial: `invited_by IS NOT NULL`)

**Dashboard** (`GET /v1/admin/dashboard`) is admin only: 401 `UNAUTHORIZED` when signed out (or the session user no longer exists), 403 `FORBIDDEN` when `users.role` is not `admin` (`user` and `staff` are denied). The role is read from the database before any dashboard query. It counts every user, of any role (`user`, `staff` and `admin`), so its numbers match the inviter rank. A user with `invited_by` set counts as invited, whatever the role of the user or the inviter. All numbers are raw counts. The user counts come from one query, so they share one snapshot. `target` is `site_settings.registration_target`, read separately.
- `by_gender`: always `male`, `female`, `lgbtq`, `unspecified`, in this order, 0 when empty. Another `gender` value is ignored.
- `by_year`: the `year` as a string, ascending by number, only years that exist. Then `none` (year IS NULL), always present.
- `by_faculty`: the 2-char `faculty` code, ascending. Then `none` (faculty IS NULL), always present. Names are mapped by the frontend.
- `daily`: sign-ups per `Asia/Bangkok` day, ascending. Only days with at least one counted sign-up are listed, so days with no sign-ups are left out. Empty when there are no counted users.

### point_transactions

The points ledger. One row per point change; a user's balance is `SUM(amount)`. Rows are never updated or deleted.

| Field | Type | Meaning |
|---|---|---|
| `id` | uuid PK | |
| `user_id` | uuid FK → users | Whose balance changes. **on delete: cascade** |
| `amount` | integer | Signed; never 0. The amount at the time, not recalculated later |
| `source` | point_source | Where the points came from (below) |
| `ref_id` | uuid | The row that caused it; which table depends on `source`. No FK, so it may point to a deleted user |
| `reason` | text | A note on the change: the admin's note for `admin` (required), the activity name at scan time for `scan`, NULL for `inviter` and `invitee`. Users see it in their point history |
| `created_by` | uuid FK → users | Who did it (staff / admin). **on delete: set null** |
| `created_at` | timestamptz | |

| `source` | `amount` | `ref_id` points to |
|---|---|---|
| `inviter` | + | the invitee (users.id) |
| `invitee` | + | the inviter (users.id) |
| `redeem` | + | `redeems.id` |
| `scan` | + | `scans.id` |
| `redemption` | − | `redemptions.id` |
| `admin` | ± | NULL |

`GET /v1/me/points` (signed in, `internal/feature/points`) returns the user's `total` (the balance, every source) and the sums for `invite` (`inviter`), `invitee`, `redeem` and `activity` (`scan`), plus `invitedCount` (users with `invited_by` = this user). `total` also counts `redemption` and `admin` rows, so it is not always the sum of the other fields. 401 `UNAUTHORIZED` if the user row is gone, like `GET /v1/me`. `GET /v1/me/points/history` returns every row of the user (`id`, `amount`, `source`, `reason`, `createdAt`), newest first, with the same 401. `reason` is returned as stored, so admin notes are shown to the user word for word.

**Constraints:** `amount <> 0` · `source <> 'admin' OR reason IS NOT NULL`
**Indexes:** `(user_id, created_at)` · `ref_id` (partial: `source IN ('scan', 'redemption')`)

### codes

Codes an admin creates for users to type in for points after sign-up ("Redeem Code"). Separate from invite codes, which are entered on the sign-up form or with `POST /v1/me/invite`.

| Field | Type | Meaning |
|---|---|---|
| `id` | uuid PK | |
| `code` | varchar(32) UK | The code users type: 4–32 chars `0-9A-Z`, upper-case, validated by the backend (e.g. `IMF888`) |
| `name` | varchar | Admin label, optional |
| `points` | integer | Points given per use |
| `max_users` | integer | How many different users can use it. NULL = unlimited |
| `allow_repeat` | boolean | The same user can use it again |
| `is_active` | boolean | Switch off instead of deleting |
| `created_at` | timestamptz | |

**Constraints:** `code = upper(code)` · `points > 0` · `max_users > 0`

**Validation:** check a new admin code with `invite.ValidateAdminCode`. It trims and upper-cases the code, allows `^[A-Z0-9-]{4,32}$`, and rejects codes that the invite generator could make (6 chars from `23456789ABCDEFGHJKMNPQRSTUVWXYZ`), so admin codes and invite codes never look alike.

### redeems

One row each time a user uses a code.

| Field | Type | Meaning |
|---|---|---|
| `id` | uuid PK | |
| `code_id` | uuid FK → codes | **on delete: restrict** |
| `user_id` | uuid FK → users | **on delete: cascade** |
| `created_at` | timestamptz | Used at |

No unique key on `(code_id, user_id)`, because `allow_repeat` codes can be used many times.
**Indexes:** `(code_id, user_id)`

### activities

In-event activities where staff scan attendees for points.

| Field | Type | Meaning |
|---|---|---|
| `id` | uuid PK | |
| `name` | varchar | Activity / booth name |
| `description` | text | Optional |
| `points` | integer | Points per scan |
| `allow_repeat` | boolean | The same attendee can be scanned again |
| `sort_order` | integer | Display order, lower first |
| `is_active` | boolean | Switch off instead of deleting |
| `created_at` | timestamptz | |

**Constraints:** `points > 0`

### scans

One row each time staff scan an attendee at an activity.

| Field | Type | Meaning |
|---|---|---|
| `id` | uuid PK | |
| `activity_id` | uuid FK → activities | **on delete: restrict** |
| `user_id` | uuid FK → users | The attendee. **on delete: cascade** |
| `created_by` | uuid FK → users | The staff member who scanned. **on delete: set null** |
| `idempotency_key` | uuid UK | Generated by the staff app per confirm press, so a retried request can't award points twice |
| `created_at` | timestamptz | Scanned at |

**Indexes:** `(activity_id, user_id)`

### rewards

Rewards users can spend points on.

| Field | Type | Meaning |
|---|---|---|
| `id` | uuid PK | |
| `name` | varchar | |
| `description` | text | Optional |
| `image_url` | text | |
| `category` | reward_category | `eng_exclusive` or `general` |
| `points` | integer | Points it costs |
| `stock` | integer | Total available. NULL = unlimited. Remaining = `stock − COUNT(redemptions)` |
| `sort_order` | integer | Display order, lower first |
| `allow_repeat` | boolean | The same user can claim it again |
| `is_visible` | boolean | Per-item show/hide; category-wide switches are in `site_settings` |
| `created_at` | timestamptz | |

**Constraints:** `points >= 0` · `stock >= 0`

### redemptions

One row each time a user claims a reward, written when a staff member confirms it. The table, enum, and setting names still say "redemption" (see [GLOSSARY.md](../../GLOSSARY.md)).

| Field | Type | Meaning |
|---|---|---|
| `id` | uuid PK | |
| `user_id` | uuid FK → users | Who claimed. **on delete: set null** (row kept so stock stays correct) |
| `reward_id` | uuid FK → rewards | **on delete: restrict** |
| `points` | integer | Points charged, at the price of that moment |
| `created_by` | uuid FK → users | The staff member who confirmed. **on delete: set null** |
| `idempotency_key` | uuid UK | Carried in the claim QR, so the same QR can't be used twice |
| `created_at` | timestamptz | Claimed at |

**Indexes:** `(user_id, created_at)` · `reward_id`

### attendance

Food-ticket pickup and event entry. One of each per user, with no points.

| Field | Type | Meaning |
|---|---|---|
| `user_id` | uuid FK → users | PK part. **on delete: cascade** |
| `kind` | attendance_kind | PK part. `food_ticket` or `event_entry` |
| `created_by` | uuid FK → users | The staff member who scanned. **on delete: set null** |
| `created_at` | timestamptz | Scanned at |

**PK** `(user_id, kind)` blocks a second scan of the same kind.

### signup_events

One row per step of a new user's sign-up, for stats only (for example: how many tried before their round opened, how many reached the form but never signed up). It counts attempts, not people: a person who logs in twice before signing up leaves two `to_form` rows. No link to `users` and no personal data. Rows are written after the step succeeds, and a failed write is logged and does not stop the login or sign-up. Known users logging in leave no row, and users added by hand have no `signed_up` row.

| Field | Type | Meaning |
|---|---|---|
| `id` | uuid PK | |
| `account_kind` | account_kind | Kind of Google account |
| `outcome` | signup_outcome | What happened |
| `created_at` | timestamptz | When it happened |

### site_settings

A single row (`CHECK (id = 1)`) holding every admin switch and number. The migration seeds this row with the defaults below.

| Field | Default | Meaning |
|---|---|---|
| `id` | 1 | Always 1 |
| `round_eng_open` | false | Engineering early-bird registration (`round = eng`) |
| `round_chula_open` | false | Chula registration (`round = chula`) |
| `round_external_open` | false | Gmail / outside registration (`round = external`). Only works while `round_chula_open` is on |
| `group_rank_page_open` | false | Group Rank page visible |
| `reward_page_open` | false | Reward page visible |
| `map_page_open` | false | Map page visible |
| `eng_inviter_points` | 2 | Points to the inviter when the inviter is an `eng_student` |
| `eng_invitee_points` | 2 | Points to the invitee when the inviter is an `eng_student` |
| `other_inviter_points` | 1 | Points to the inviter otherwise |
| `other_invitee_points` | 1 | Points to the invitee otherwise. |
| `redeem_open` | false | Users can type admin codes (after sign-up) |
| `reward_eng_visible` | false | `eng_exclusive` rewards visible |
| `reward_general_visible` | false | `general` rewards visible |
| `redemption_eng_open` | false | `eng_exclusive` rewards can be claimed |
| `redemption_general_open` | false | `general` rewards can be claimed |
| `food_ticket_open` | false | Staff can scan food-ticket pickup |
| `event_entry_open` | false | Staff can scan event entry |
| `scan_open` | false | Staff can scan at activities |
| `registration_target` | 12000 | Sign-up target. Returned as `target` by `GET /v1/admin/dashboard` |
| `updated_at` | now() | Last change |

Admins set the 4 `*_points` columns through `PATCH /v1/admin/settings` (`invitePoints`, see below).

**Feature toggles** (`internal/feature/settings`). Google login (for new users), sign-up, Group Rank and `GET /v1/settings` read the row through `settings.Service.Get` on every request, with no server-side cache, so a change applies to the next request on every server. A missing row is a 500 and logs `site_settings_row_missing` at Error; it is never created by the app. `Require(ctx, flag)` returns `403 FEATURE_CLOSED` when the flag is off (for modules that have no closed code of their own yet, for example rewards). Invite and activities read the row inside their own transaction instead, so they see the value at that moment.
- **Registration phase.** The API never shows the 3 round columns. It shows one `registrationPhase`, made from them by `settings.PhaseOf` (`settings/rules.go`). The admin picks a phase and the PATCH writes all 3 columns (`settings.Rounds`). Each phase includes the ones before it:

  | `registrationPhase` | Who can sign up | `round_eng_open` | `round_chula_open` | `round_external_open` |
  |---|---|---|---|---|
  | `closed` | nobody | false | false | false |
  | `eng` | Engineering students | true | false | false |
  | `chula` | all Chula students | true | true | false |
  | `all` | Chula students, Chula staff, alumni and others | true | true | true |

  Reading uses the same order as sign-up (`auth.currentRound`): `round_chula_open` and `round_external_open` → `all`, else `round_chula_open` → `chula`, else `round_eng_open` → `eng`, else `closed`. So a row changed by SQL into another mix (for example only `round_external_open`) shows the round sign-up actually enforces. `chula` and `all` keep `round_eng_open` on, so Group Rank (which needs `round_eng_open` and `group_rank_page_open`) can open in every phase except `closed`.
- `GET /v1/settings` (public) and `GET /v1/admin/settings` (admin) return the same body: `registrationPhase`, `groupRankPageOpen`, `rewardPageOpen` and `invitePoints` (`engInviter`, `engInvitee`, `otherInviter`, `otherInvitee`, from the 4 `*_points` columns). The public one adds `Cache-Control: public, max-age=5`. The admin ones have the same 401 and 403 as the dashboard.
- `PATCH /v1/admin/settings` (admin) takes `registrationPhase`, `groupRankPageOpen`, `rewardPageOpen` and `invitePoints`, and changes only the ones sent. Inside `invitePoints`, each of the 4 keys is optional too. A field left out or sent as `null` keeps its value, so `{}` changes nothing and returns 200. An unknown field (the old `roundEngOpen` and `registrationState` included), a phase outside the 4, an invite point below 0 or above 2,147,483,647, or a wrong type is `422 VALIDATION_FAILED` and changes nothing. The point limit is checked in the API only; the columns have no CHECK. 0 is allowed and means that side gets no points (no ledger row). A new value applies only to invites made after the change; points already given are never changed. It locks the row, updates it, and logs `settings_updated` with `admin_id`, `changed` (how many fields changed) and the old and new value of each field that changed (`registration_phase`, `group_rank_page_open`, `reward_page_open`, and the 4 `*_points` column names). Sending a value the field already has is allowed: `changed` is 0, but the trigger still moves `updated_at`. It returns the same body as the GETs, after the change. Clients may cache `GET /v1/settings` for 5 seconds, so the public view can lag by that much; the API checks never lag.
- Sign-up keeps its own round rule and code (`403 REGISTRATION_CLOSED`, see sign-up above), and Group Rank keeps `403 RANK_CLOSED`. Both read the columns through `Get`.
