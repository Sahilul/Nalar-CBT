-- name: ListEventLedger :many
SELECT st.id AS student_id, st.exam_no, st.name AS student_name,
       m.name AS major_name,
       sc.id AS schedule_id, sc.name AS schedule_name,
       sub.name AS subject_name, ea.status, ea.score
FROM students st
LEFT JOIN majors m ON m.id = st.major_id
JOIN exam_attempts ea ON ea.student_id = st.id
JOIN exam_schedules sc ON sc.id = ea.schedule_id
JOIN events e ON e.id = sc.event_id
LEFT JOIN exam_schedule_parts esp ON esp.schedule_id = sc.id AND esp.position = 1
LEFT JOIN question_banks qb ON qb.id = esp.bank_id
LEFT JOIN subjects sub ON sub.id = qb.subject_id
WHERE e.id = $1
ORDER BY st.exam_no, sc.name;
