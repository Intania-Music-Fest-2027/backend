-- name: CreateUser :one
INSERT INTO users (
    email, student_id, year, faculty, user_type, user_type_other,
    first_name, last_name, nickname, phone, gender, eng_group, invite_code, round
) VALUES (
    sqlc.arg(email), sqlc.narg(student_id), sqlc.narg(year), sqlc.narg(faculty), sqlc.arg(user_type), sqlc.narg(user_type_other),
    sqlc.arg(first_name), sqlc.arg(last_name), sqlc.narg(nickname), sqlc.arg(phone), sqlc.arg(gender), sqlc.narg(eng_group), sqlc.arg(invite_code), sqlc.arg(round)
)
RETURNING *;
