-- name: CountUsersByEngGroup :many
SELECT eng_group, count(*) AS members
FROM users
WHERE eng_group IS NOT NULL
GROUP BY eng_group;
