-- name: InsertPointTransaction :one
INSERT INTO point_transactions (user_id, amount, source, ref_id, reason, created_by)
VALUES (@user_id, @amount, @source, @ref_id, @reason, @created_by)
RETURNING id;
