-- name: CountParticipants :one
SELECT count(*)
FROM users u
WHERE (sqlc.narg(role)::role IS NULL OR u.role = sqlc.narg(role)::role)
  AND (sqlc.narg(user_type)::user_type IS NULL OR u.user_type = sqlc.narg(user_type)::user_type)
  AND (sqlc.narg(round)::registration_round IS NULL OR u.round = sqlc.narg(round)::registration_round)
  AND (sqlc.narg(faculty)::text IS NULL OR u.faculty = sqlc.narg(faculty)::text)
  AND (sqlc.narg(year)::int IS NULL OR u.year = sqlc.narg(year)::int)
  AND (sqlc.narg(search)::text IS NULL
       OR strpos(lower(regexp_replace(u.first_name || ' ' || u.last_name, '[\s\u00a0]+', ' ', 'g')), lower(sqlc.narg(search)::text)) > 0
       OR strpos(lower(regexp_replace(u.nickname, '[\s\u00a0]+', ' ', 'g')), lower(sqlc.narg(search)::text)) > 0
       OR strpos(u.email, lower(sqlc.narg(search)::text)) > 0
       OR starts_with(u.student_id::text, sqlc.narg(search)::text));

-- name: ListParticipants :many
SELECT u.id, u.first_name, u.last_name, u.nickname, u.year, u.faculty, u.student_id, u.user_type, u.role, u.created_at
FROM users u
WHERE (sqlc.narg(role)::role IS NULL OR u.role = sqlc.narg(role)::role)
  AND (sqlc.narg(user_type)::user_type IS NULL OR u.user_type = sqlc.narg(user_type)::user_type)
  AND (sqlc.narg(round)::registration_round IS NULL OR u.round = sqlc.narg(round)::registration_round)
  AND (sqlc.narg(faculty)::text IS NULL OR u.faculty = sqlc.narg(faculty)::text)
  AND (sqlc.narg(year)::int IS NULL OR u.year = sqlc.narg(year)::int)
  AND (sqlc.narg(search)::text IS NULL
       OR strpos(lower(regexp_replace(u.first_name || ' ' || u.last_name, '[\s\u00a0]+', ' ', 'g')), lower(sqlc.narg(search)::text)) > 0
       OR strpos(lower(regexp_replace(u.nickname, '[\s\u00a0]+', ' ', 'g')), lower(sqlc.narg(search)::text)) > 0
       OR strpos(u.email, lower(sqlc.narg(search)::text)) > 0
       OR starts_with(u.student_id::text, sqlc.narg(search)::text))
ORDER BY u.created_at DESC, u.id DESC
LIMIT sqlc.arg(row_limit) OFFSET sqlc.arg(row_offset);

-- name: LockParticipants :many
SELECT id, first_name, last_name, nickname, year, faculty, student_id, user_type, role, created_at
FROM users
WHERE id IN (sqlc.arg(admin_id), sqlc.arg(user_id))
ORDER BY id
FOR NO KEY UPDATE;

-- name: SetUserRole :exec
UPDATE users
SET role = sqlc.arg(role)
WHERE id = sqlc.arg(id);
