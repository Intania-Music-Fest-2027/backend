-- name: GetRegistrationTarget :one
SELECT registration_target FROM site_settings WHERE id = 1;

-- name: CountDashboardTotals :one
SELECT count(*) AS total, count(invited_by) AS invited
FROM users
WHERE role = 'user';

-- name: CountDashboardByGender :many
SELECT gender, count(*) AS members
FROM users
WHERE role = 'user'
GROUP BY gender;

-- name: CountDashboardByYear :many
SELECT year, count(*) AS members
FROM users
WHERE role = 'user'
GROUP BY year;

-- name: CountDashboardByFaculty :many
SELECT faculty, count(*) AS members
FROM users
WHERE role = 'user'
GROUP BY faculty;

-- name: CountDashboardByDay :many
SELECT (created_at AT TIME ZONE 'Asia/Bangkok')::date AS day, count(*) AS members
FROM users
WHERE role = 'user'
GROUP BY 1
ORDER BY 1;
