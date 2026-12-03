-- name: InsertScheduleMessage :exec
INSERT INTO schedule_messages (schedule_id, message, sent_by)
VALUES ($1, $2, $3);

-- name: ListScheduleMessages :many
SELECT m.id, m.message, m.sent_at, COALESCE(u.name, '')::text AS sent_by_name
FROM schedule_messages m
LEFT JOIN users u ON u.id = m.sent_by
WHERE m.schedule_id = $1
ORDER BY m.sent_at DESC
LIMIT 50;

-- name: ListScheduleMessagesMany :many
SELECT m.id, m.schedule_id, m.message, m.sent_at, COALESCE(u.name, '')::text AS sent_by_name
FROM schedule_messages m
LEFT JOIN users u ON u.id = m.sent_by
WHERE m.schedule_id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY m.sent_at DESC
LIMIT 50;
