-- name: GetRegistrationTarget :one
SELECT registration_target FROM site_settings WHERE id = 1;

-- name: CountDashboard :many
SELECT CASE
           WHEN grouping(gender) = 0 THEN 'gender'
           WHEN grouping(year) = 0 THEN 'year'
           WHEN grouping(faculty) = 0 THEN 'faculty'
           WHEN grouping(day) = 0 THEN 'day'
           ELSE 'total'
       END::text AS kind,
       coalesce(gender, '')::text AS gender,
       year,
       faculty,
       day::date AS day,
       count(*) AS members,
       count(invited_by) AS invited
FROM (
    SELECT gender, year, faculty, invited_by,
           (created_at AT TIME ZONE 'Asia/Bangkok')::date AS day
    FROM users
) u
GROUP BY GROUPING SETS ((), (gender), (year), (faculty), (day))
ORDER BY day;
