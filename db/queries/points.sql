-- name: InsertPointTransaction :one
INSERT INTO point_transactions (user_id, amount, source, ref_id, reason, created_by)
VALUES (@user_id, @amount, @source, @ref_id, @reason, @created_by)
RETURNING id;

-- name: GetPointsSummary :one
SELECT COALESCE(sum(pt.amount), 0)::bigint AS total,
       COALESCE(sum(pt.amount) FILTER (WHERE pt.source = 'inviter'), 0)::bigint AS invite,
       COALESCE(sum(pt.amount) FILTER (WHERE pt.source = 'invitee'), 0)::bigint AS invitee,
       COALESCE(sum(pt.amount) FILTER (WHERE pt.source = 'redeem'), 0)::bigint AS redeem,
       COALESCE(sum(pt.amount) FILTER (WHERE pt.source = 'scan'), 0)::bigint AS activity,
       (SELECT count(*) FROM users c WHERE c.invited_by = u.id) AS invited_count
FROM users u
LEFT JOIN point_transactions pt ON pt.user_id = u.id
WHERE u.id = @user_id
GROUP BY u.id;

-- name: ListPointTransactions :many
SELECT id, amount, source, reason, created_at
FROM point_transactions
WHERE user_id = @user_id
ORDER BY created_at DESC, id DESC;

-- name: PointsUserExists :one
SELECT EXISTS (SELECT 1 FROM users WHERE id = @user_id);
