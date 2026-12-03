-- Token ujian global (docs/spec/token-global.md).

-- name: LockExamTokens :exec
-- Kunci transaksi supaya pergantian token tidak dibuat ganda oleh beberapa node.
SELECT pg_advisory_xact_lock(7311001);

-- name: GetActiveExamToken :one
SELECT * FROM exam_tokens
WHERE revoked_at IS NULL AND replaced_at IS NULL
ORDER BY starts_at DESC
LIMIT 1;

-- name: GetPreviousExamToken :one
SELECT * FROM exam_tokens
WHERE revoked_at IS NULL AND replaced_at IS NOT NULL
ORDER BY starts_at DESC
LIMIT 1;

-- name: FindExamToken :one
SELECT * FROM exam_tokens
WHERE upper(token) = upper(sqlc.arg(token)::text)
ORDER BY starts_at DESC
LIMIT 1;

-- name: InsertExamToken :one
INSERT INTO exam_tokens (token, kind, created_by, starts_at, ends_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: MarkExamTokenReplaced :exec
UPDATE exam_tokens SET replaced_at = $2 WHERE id = $1;

-- name: RevokeExamTokens :execrows
UPDATE exam_tokens SET revoked_at = now() WHERE revoked_at IS NULL;

-- name: IncrementExamTokenUse :exec
UPDATE exam_tokens SET used_count = used_count + 1 WHERE id = $1;

-- name: ListExamTokens :many
SELECT t.*, COALESCE(u.name, '') AS created_by_name
FROM exam_tokens t
LEFT JOIN users u ON u.id = t.created_by
ORDER BY t.starts_at DESC
LIMIT $1 OFFSET $2;

-- name: CountExamTokens :one
SELECT count(*) FROM exam_tokens;
