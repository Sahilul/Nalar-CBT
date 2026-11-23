-- +goose Up
-- Seed role sistem (idempoten).
INSERT INTO roles (code, name, description, is_system) VALUES
    ('admin',    'Head Master', 'Superadmin: semua menu', true),
    ('operator', 'Operator',    'Proktor pelaksanaan ujian', true),
    ('guru',     'Pengampu',    'Guru pengampu: konten & evaluasi', true)
ON CONFLICT (code) DO UPDATE
SET name = EXCLUDED.name,
    description = EXCLUDED.description,
    is_system = EXCLUDED.is_system,
    updated_at = now();

-- Seed izin (idempoten).
INSERT INTO permissions (code, module, action, description) VALUES
    ('peserta.view',            'peserta',    'view',      'Lihat daftar peserta'),
    ('peserta.create',          'peserta',    'create',    'Tambah peserta'),
    ('peserta.update',          'peserta',    'update',    'Ubah peserta'),
    ('peserta.delete',          'peserta',    'delete',    'Hapus peserta'),
    ('peserta.upload',          'peserta',    'upload',    'Upload peserta via Excel'),
    ('peserta.photo',           'peserta',    'photo',     'Upload foto peserta'),
    ('peserta.regenerate',      'peserta',    'regenerate','Regenerate password peserta'),
    ('peserta.toggle',          'peserta',    'toggle',    'Aktif/nonaktif peserta'),
    ('peserta.export',          'peserta',    'export',    'Export peserta ke Excel'),

    ('group.view',              'group',      'view',      'Lihat group'),
    ('group.create',            'group',      'create',    'Tambah group'),
    ('group.update',            'group',      'update',    'Ubah group'),
    ('group.delete',            'group',      'delete',    'Hapus group'),
    ('group.member',            'group',      'member',    'Kelola anggota group'),

    ('matpel.view',             'matpel',     'view',      'Lihat mata pelajaran'),
    ('matpel.create',           'matpel',     'create',    'Tambah mata pelajaran'),
    ('matpel.update',           'matpel',     'update',    'Ubah mata pelajaran'),
    ('matpel.delete',           'matpel',     'delete',    'Hapus mata pelajaran'),

    ('jurusan.view',            'jurusan',    'view',      'Lihat jurusan'),
    ('jurusan.create',          'jurusan',    'create',    'Tambah jurusan'),
    ('jurusan.update',          'jurusan',    'update',    'Ubah jurusan'),
    ('jurusan.delete',          'jurusan',    'delete',    'Hapus jurusan'),

    ('agama.view',              'agama',      'view',      'Lihat agama'),

    ('user.view',               'user',       'view',      'Lihat pengguna'),
    ('user.create',             'user',       'create',    'Tambah pengguna'),
    ('user.update',             'user',       'update',    'Ubah pengguna'),
    ('user.delete',             'user',       'delete',    'Hapus pengguna'),
    ('user.upload',             'user',       'upload',    'Upload pengguna via Excel'),

    ('kompetensi.view',         'kompetensi', 'view',      'Lihat kompetensi'),
    ('kompetensi.create',       'kompetensi', 'create',    'Tambah kompetensi'),
    ('kompetensi.update',       'kompetensi', 'update',    'Ubah kompetensi'),
    ('kompetensi.delete',       'kompetensi', 'delete',    'Hapus kompetensi'),
    ('kompetensi.header',       'kompetensi', 'header',    'Ubah header kompetensi'),

    ('bank.view',               'bank',       'view',      'Lihat bank soal'),
    ('bank.create',             'bank',       'create',    'Tambah bank soal'),
    ('bank.update',             'bank',       'update',    'Ubah bank soal'),
    ('bank.delete',             'bank',       'delete',    'Hapus bank soal'),
    ('bank.import',             'bank',       'import',    'Import bank soal'),
    ('bank.duplicate',          'bank',       'duplicate', 'Duplikat bank soal'),
    ('bank.key',                'bank',       'key',       'Kelola kunci jawaban'),
    ('bank.support',            'bank',       'support',   'Kelola support soal'),
    ('bank.backup',             'bank',       'backup',    'Backup/restore bank soal'),

    ('soal.view',               'soal',       'view',      'Lihat soal'),
    ('soal.create',             'soal',       'create',    'Tambah soal'),
    ('soal.update',             'soal',       'update',    'Ubah soal'),
    ('soal.delete',             'soal',       'delete',    'Hapus soal'),

    ('jadwal.view',             'jadwal',     'view',      'Lihat jadwal ujian'),
    ('jadwal.create',           'jadwal',     'create',    'Tambah jadwal ujian'),
    ('jadwal.update',           'jadwal',     'update',    'Ubah jadwal ujian'),
    ('jadwal.delete',           'jadwal',     'delete',    'Hapus jadwal ujian'),
    ('jadwal.pause',            'jadwal',     'pause',     'Pause/resume jadwal'),

    ('event.view',              'event',      'view',      'Lihat event'),
    ('event.create',            'event',      'create',    'Tambah event'),
    ('event.update',            'event',      'update',    'Ubah event'),
    ('event.delete',            'event',      'delete',    'Hapus event'),

    ('ruang.view',              'ruang',      'view',      'Lihat ruang'),
    ('ruang.create',            'ruang',      'create',    'Tambah ruang'),
    ('ruang.update',            'ruang',      'update',    'Ubah ruang'),
    ('ruang.delete',            'ruang',      'delete',    'Hapus ruang'),

    ('sesi.view',               'sesi',       'view',      'Lihat sesi'),
    ('sesi.create',             'sesi',       'create',    'Tambah sesi'),
    ('sesi.update',             'sesi',       'update',    'Ubah sesi'),
    ('sesi.delete',             'sesi',       'delete',    'Hapus sesi'),

    ('kartu.view',              'kartu',      'view',      'Lihat kartu peserta'),
    ('kartu.print',             'kartu',      'print',     'Cetak kartu peserta'),

    ('token.view',              'token',      'view',      'Lihat token ujian'),
    ('token.create',            'token',      'create',    'Buat token ujian'),
    ('token.delete',            'token',      'delete',    'Hapus token ujian'),

    ('monitor.view',            'monitor',    'view',      'Lihat monitor ujian'),
    ('monitor.reset',           'monitor',    'reset',     'Reset login peserta'),
    ('monitor.finish',          'monitor',    'finish',    'Force finish ujian peserta'),

    ('koreksi.view',            'koreksi',    'view',      'Lihat daftar jawaban yang bisa dikoreksi'),
    ('koreksi.save',            'koreksi',    'save',      'Simpan hasil koreksi'),

    ('hasil.view',              'hasil',      'view',      'Lihat hasil ujian'),
    ('hasil.detail',            'hasil',      'detail',    'Lihat detail hasil ujian'),

    ('summary.view',            'summary',    'view',      'Lihat summary bank soal'),
    ('summary.detail',          'summary',    'detail',    'Lihat detail summary'),
    ('summary.generate',        'summary',    'generate',  'Generate summary'),

    ('ledger.view',             'ledger',     'view',      'Lihat ledger'),

    ('setting.view',            'setting',    'view',      'Lihat setting'),
    ('setting.update',          'setting',    'update',    'Ubah setting'),
    ('setting.menu',            'setting',    'menu',      'Kelola menu & hak akses'),
    ('setting.backup',          'setting',    'backup',    'Backup/restore sistem'),
    ('setting.device',          'setting',    'device',    'Verifikasi device'),
    ('setting.shortcut',        'setting',    'shortcut',  'Kelola shortcut'),

    ('fokus.view',              'fokus',      'view',      'Akses Mode Fokus'),

    ('audit.view',              'audit',      'view',      'Lihat audit log')
ON CONFLICT (code) DO UPDATE
SET module = EXCLUDED.module,
    action = EXCLUDED.action,
    description = EXCLUDED.description;

-- Admin mendapat semua izin.
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p WHERE r.code = 'admin'
ON CONFLICT DO NOTHING;

-- Operator: pelaksanaan + baca master.
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r JOIN permissions p ON p.code IN (
    'peserta.view', 'peserta.toggle', 'peserta.export',
    'group.view', 'group.member',
    'matpel.view', 'jurusan.view', 'agama.view', 'user.view',
    'jadwal.view', 'jadwal.create', 'jadwal.update', 'jadwal.delete',
    'event.view', 'event.create', 'event.update', 'event.delete',
    'ruang.view', 'ruang.create', 'ruang.update', 'ruang.delete',
    'sesi.view', 'sesi.create', 'sesi.update', 'sesi.delete',
    'kartu.view', 'kartu.print',
    'token.view', 'token.create', 'token.delete',
    'monitor.view', 'monitor.reset', 'monitor.finish',
    'hasil.view', 'hasil.detail',
    'summary.view', 'summary.detail'
) WHERE r.code = 'operator'
ON CONFLICT DO NOTHING;

-- Guru (pengampu): konten + evaluasi.
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r JOIN permissions p ON p.code IN (
    'peserta.view', 'matpel.view', 'jurusan.view', 'agama.view',
    'kompetensi.view', 'kompetensi.create', 'kompetensi.update', 'kompetensi.delete',
    'bank.view', 'bank.create', 'bank.update', 'bank.delete',
    'bank.import', 'bank.duplicate', 'bank.key', 'bank.support',
    'soal.view', 'soal.create', 'soal.update', 'soal.delete',
    'jadwal.view', 'jadwal.create', 'jadwal.update', 'jadwal.delete',
    'koreksi.view', 'koreksi.save',
    'hasil.view', 'hasil.detail',
    'summary.view',
    'ledger.view',
    'fokus.view'
) WHERE r.code = 'guru'
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM role_permissions;
DELETE FROM permissions;
DELETE FROM roles WHERE is_system;
