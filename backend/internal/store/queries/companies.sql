-- name: CreateCompany :one
INSERT INTO companies (name, ats_kind, slug, enabled, poll_interval_seconds, maturity, created_at)
VALUES (sqlc.arg(name), sqlc.arg(ats_kind), sqlc.arg(slug), sqlc.arg(enabled),
        sqlc.narg(poll_interval_seconds), sqlc.arg(maturity), sqlc.arg(created_at))
RETURNING *;

-- name: ListCompanies :many
SELECT * FROM companies ORDER BY name, id;

-- name: GetCompany :one
SELECT * FROM companies WHERE id = sqlc.arg(id);

-- name: SetCompanyEnabled :execrows
UPDATE companies SET enabled = sqlc.arg(enabled) WHERE id = sqlc.arg(id);

-- name: SetCompanyMaturity :execrows
UPDATE companies SET maturity = sqlc.arg(maturity) WHERE id = sqlc.arg(id);

-- name: ListCompaniesDue :many
SELECT c.* FROM companies AS c
LEFT JOIN company_poll_status AS p ON p.company_id = c.id
WHERE c.enabled = 1
  AND (p.company_id IS NULL
       OR p.last_poll_at IS NULL
       OR p.last_poll_at <= strftime('%Y-%m-%dT%H:%M:%SZ', sqlc.arg(now),
            '-' || COALESCE(c.poll_interval_seconds, CAST(sqlc.arg(default_interval_seconds) AS INTEGER)) || ' seconds'))
ORDER BY c.id;
