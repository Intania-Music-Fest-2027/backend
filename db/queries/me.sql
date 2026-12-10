-- name: GetUser :one
SELECT * FROM users WHERE id = $1;

-- name: UpdateProfile :one
UPDATE users
SET first_name = coalesce(sqlc.narg(first_name), first_name),
    last_name = coalesce(sqlc.narg(last_name), last_name),
    nickname = CASE WHEN sqlc.narg(nickname)::varchar IS NULL THEN nickname ELSE nullif(sqlc.narg(nickname), '') END,
    phone = coalesce(sqlc.narg(phone), phone),
    gender = coalesce(sqlc.narg(gender), gender)
WHERE id = sqlc.arg(id)
RETURNING *;
