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
