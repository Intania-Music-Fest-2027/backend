-- name: GetSiteSettings :one
SELECT round_eng_open, round_chula_open, round_external_open, group_rank_page_open, reward_page_open, eng_inviter_points, eng_invitee_points, other_inviter_points, other_invitee_points, scan_open FROM site_settings WHERE id = 1;

-- name: LockSiteSettings :one
SELECT round_eng_open, round_chula_open, round_external_open, group_rank_page_open, reward_page_open, eng_inviter_points, eng_invitee_points, other_inviter_points, other_invitee_points, scan_open FROM site_settings WHERE id = 1 FOR UPDATE;

-- name: UpdateSiteSettings :one
UPDATE site_settings SET
    round_eng_open = COALESCE(sqlc.narg('round_eng_open'), round_eng_open),
    round_chula_open = COALESCE(sqlc.narg('round_chula_open'), round_chula_open),
    round_external_open = COALESCE(sqlc.narg('round_external_open'), round_external_open),
    group_rank_page_open = COALESCE(sqlc.narg('group_rank_page_open'), group_rank_page_open),
    reward_page_open = COALESCE(sqlc.narg('reward_page_open'), reward_page_open),
    eng_inviter_points = COALESCE(sqlc.narg('eng_inviter_points'), eng_inviter_points),
    eng_invitee_points = COALESCE(sqlc.narg('eng_invitee_points'), eng_invitee_points),
    other_inviter_points = COALESCE(sqlc.narg('other_inviter_points'), other_inviter_points),
    other_invitee_points = COALESCE(sqlc.narg('other_invitee_points'), other_invitee_points)
WHERE id = 1
RETURNING round_eng_open, round_chula_open, round_external_open, group_rank_page_open, reward_page_open, eng_inviter_points, eng_invitee_points, other_inviter_points, other_invitee_points, scan_open;
