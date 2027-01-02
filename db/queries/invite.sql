-- name: GetInviterByCode :one
SELECT id, nickname, user_type
FROM users
WHERE invite_code = $1;

-- name: LockInviteCode :exec
SELECT pg_advisory_xact_lock(hashtextextended(@code::text, 0));

-- name: CountInvitees :one
SELECT count(*) FROM users WHERE invited_by = $1;

-- name: LockUserForInvite :one
SELECT invited_by
FROM users
WHERE id = $1
FOR NO KEY UPDATE;

-- name: HasInviteePoints :one
SELECT EXISTS (
    SELECT 1 FROM point_transactions
    WHERE user_id = $1 AND source = 'invitee'
);

-- name: SetInvitedBy :execrows
UPDATE users
SET invited_by = @inviter_id
WHERE id = @invitee_id AND invited_by IS NULL;

-- name: InviteCodeExists :one
SELECT EXISTS (SELECT 1 FROM users WHERE invite_code = $1);

-- name: GetInviteSummary :one
SELECT u.invite_code,
       inv.id AS inviter_id,
       inv.nickname AS inviter_nickname,
       (SELECT count(*) FROM users c WHERE c.invited_by = u.id) AS invited_count,
       (SELECT COALESCE(sum(pt.amount), 0)::bigint FROM point_transactions pt WHERE pt.user_id = u.id AND pt.source = 'inviter') AS invite_points
FROM users u
LEFT JOIN users inv ON inv.id = u.invited_by
WHERE u.id = $1;

-- name: CountInvitedUsers :one
SELECT count(*) FROM users WHERE invited_by IS NOT NULL;

-- name: CountInviterRank :one
SELECT count(*) FROM users;

-- name: ListInviterRank :many
WITH invited AS (
    SELECT invited_by AS user_id, count(*) AS invited_count
    FROM users
    WHERE invited_by IS NOT NULL
    GROUP BY invited_by
), earned AS (
    SELECT user_id, sum(amount) AS invite_points
    FROM point_transactions
    WHERE source = 'inviter'
    GROUP BY user_id
)
SELECT u.id, u.first_name, u.last_name, u.nickname, u.student_id, u.year, u.faculty, u.eng_group, u.user_type,
       COALESCE(i.invited_count, 0)::bigint AS invited_count,
       COALESCE(e.invite_points, 0)::bigint AS invite_points,
       rank() OVER (ORDER BY COALESCE(i.invited_count, 0) DESC) AS position
FROM users u
LEFT JOIN invited i ON i.user_id = u.id
LEFT JOIN earned e ON e.user_id = u.id
ORDER BY invited_count DESC, invite_points DESC, u.id
LIMIT sqlc.arg(row_limit) OFFSET sqlc.arg(row_offset);
