-- Form jadwal dirapikan: jadwal punya jam mulai, target peserta boleh lebih
-- dari satu group, dan isian Peserta khusus dihapus. Peserta khusus yang
-- sudah ada dipindah ke group baru per jadwal ("<jadwal> (peserta khusus)")
-- supaya tetap bisa ikut ujian.

-- +goose Up
-- +goose StatementBegin
ALTER TABLE exam_schedules ADD COLUMN start_time time NOT NULL DEFAULT '07:30';

CREATE TABLE exam_schedule_groups (
    schedule_id uuid NOT NULL REFERENCES exam_schedules (id) ON DELETE CASCADE,
    group_id    uuid NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
    PRIMARY KEY (schedule_id, group_id)
);
CREATE INDEX exam_schedule_groups_group_idx ON exam_schedule_groups (group_id);

INSERT INTO exam_schedule_groups (schedule_id, group_id)
SELECT id, target_group_id FROM exam_schedules WHERE target_group_id IS NOT NULL;

CREATE TEMP TABLE khusus ON COMMIT DROP AS
SELECT sc.id AS schedule_id, gen_random_uuid() AS group_id,
       left(sc.name, 180) || ' (peserta khusus)' AS name
FROM exam_schedules sc
WHERE EXISTS (SELECT 1 FROM exam_schedule_students ss WHERE ss.schedule_id = sc.id);

INSERT INTO groups (id, name) SELECT group_id, name FROM khusus;
INSERT INTO group_members (group_id, student_id)
SELECT k.group_id, ss.student_id
FROM khusus k JOIN exam_schedule_students ss ON ss.schedule_id = k.schedule_id
ON CONFLICT DO NOTHING;
INSERT INTO exam_schedule_groups (schedule_id, group_id)
SELECT schedule_id, group_id FROM khusus;

DROP TABLE exam_schedule_students;
ALTER TABLE exam_schedules DROP COLUMN target_group_id;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE exam_schedules ADD COLUMN target_group_id uuid REFERENCES groups (id) ON DELETE SET NULL;
UPDATE exam_schedules sc SET target_group_id = (
    SELECT g.group_id FROM exam_schedule_groups g WHERE g.schedule_id = sc.id
    ORDER BY g.group_id LIMIT 1);
CREATE TABLE exam_schedule_students (
    schedule_id uuid NOT NULL REFERENCES exam_schedules (id) ON DELETE CASCADE,
    student_id  uuid NOT NULL REFERENCES students (id) ON DELETE CASCADE,
    PRIMARY KEY (schedule_id, student_id)
);
INSERT INTO exam_schedule_students (schedule_id, student_id)
SELECT DISTINCT g.schedule_id, gm.student_id
FROM exam_schedule_groups g
JOIN group_members gm ON gm.group_id = g.group_id
JOIN exam_schedules sc ON sc.id = g.schedule_id
WHERE g.group_id IS DISTINCT FROM sc.target_group_id;
DROP TABLE exam_schedule_groups;
ALTER TABLE exam_schedules DROP COLUMN start_time;
-- +goose StatementEnd
