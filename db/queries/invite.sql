-- name: GetInviterByCode :one
SELECT id, nickname, user_type
FROM users
WHERE invite_code = $1;

-- name: LockUserForInvite :one
SELECT invited_by
FROM users
WHERE id = $1
FOR NO KEY UPDATE;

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
