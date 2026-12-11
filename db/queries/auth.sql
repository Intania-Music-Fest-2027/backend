-- name: GetUserIDByEmail :one
SELECT id FROM users WHERE email = $1;

-- name: GetUserRole :one
SELECT role FROM users WHERE id = $1;
