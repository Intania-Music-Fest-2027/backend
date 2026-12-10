-- name: GetActivity :one
SELECT id, name, description, points, allow_repeat, is_active
FROM activities
WHERE id = $1;

-- name: ListActiveActivities :many
SELECT id, name, description, points, allow_repeat
FROM activities
WHERE is_active
ORDER BY sort_order, created_at;

-- name: GetUserRole :one
SELECT role
FROM users
WHERE id = $1;

-- name: GetScanUserByID :one
SELECT id, nickname, first_name, last_name, student_id
FROM users
WHERE id = $1;

-- name: GetScanUserByStudentID :one
SELECT id, nickname, first_name, last_name, student_id
FROM users
WHERE student_id = $1;

-- name: LockUserForScan :exec
SELECT id
FROM users
WHERE id = $1
FOR NO KEY UPDATE;

-- name: HasScan :one
SELECT EXISTS (SELECT 1 FROM scans WHERE activity_id = $1 AND user_id = $2);

-- name: InsertScan :one
INSERT INTO scans (activity_id, user_id, created_by, idempotency_key)
VALUES (@activity_id, @user_id, @created_by, @idempotency_key)
RETURNING id, created_at;

-- name: GetScanByIdempotencyKey :one
SELECT
    s.id,
    s.created_at,
    a.id AS activity_id,
    a.name AS activity_name,
    u.id AS user_id,
    u.nickname,
    u.first_name,
    u.last_name,
    u.student_id,
    COALESCE(pt.amount, 0)::integer AS amount
FROM scans s
JOIN activities a ON a.id = s.activity_id
JOIN users u ON u.id = s.user_id
LEFT JOIN point_transactions pt ON pt.ref_id = s.id AND pt.source = 'scan'
WHERE s.idempotency_key = $1;

-- name: ListMyScans :many
SELECT s.id, s.activity_id, a.name AS activity_name, pt.amount, s.created_at
FROM point_transactions pt
JOIN scans s ON s.id = pt.ref_id
JOIN activities a ON a.id = s.activity_id
WHERE pt.user_id = $1 AND pt.source = 'scan'
ORDER BY s.created_at DESC, s.id DESC;
