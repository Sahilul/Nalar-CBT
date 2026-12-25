// Uji E2E Nalar CBT.
//
// Alur: admin login, buka dashboard dan jadwal, peserta login lewat API,
// mengerjakan satu soal, menyelesaikan ujian, lalu admin melihat hasil.
//
// Halaman UI peserta dibangun terpisah, jadi langkah peserta memakai API
// /api/peserta yang sudah stabil.
//
// Pakai:
//   npm i -D @playwright/test
//   npx playwright install chromium
//   BASE_URL=http://localhost:9989 npx playwright test scripts/e2e
//
// Variabel lingkungan:
//   BASE_URL        alamat aplikasi (default http://localhost:9989)
//   ADMIN_USER      username admin (default admin)
//   ADMIN_PASS      password admin (wajib diisi)
//   EXAM_NO         nomor ujian peserta uji
//   EXAM_PASS       password peserta uji
//   SCHEDULE_ID     UUID jadwal yang sudah disiapkan
//   SCHEDULE_TOKEN  token jadwal bila dipakai

const { test, expect, request } = require('@playwright/test');

const BASE = process.env.BASE_URL || 'http://localhost:9989';
const ADMIN_USER = process.env.ADMIN_USER || 'admin';
const ADMIN_PASS = process.env.ADMIN_PASS || '';
const EXAM_NO = process.env.EXAM_NO || '';
const EXAM_PASS = process.env.EXAM_PASS || '';
const SCHEDULE_ID = process.env.SCHEDULE_ID || '';
const SCHEDULE_TOKEN = process.env.SCHEDULE_TOKEN || '';

async function adminLogin(page) {
  await page.goto(`${BASE}/dapur`);
  await page.fill('input[name="username"]', ADMIN_USER);
  await page.fill('input[name="password"]', ADMIN_PASS);
  await page.click('button[type="submit"]');
  await page.waitForURL(/\/dapur/);
}

test.describe('alur admin', () => {
  test('dashboard menampilkan panduan mulai dari nol', async ({ page }) => {
    test.skip(!ADMIN_PASS, 'ADMIN_PASS belum diisi');
    await adminLogin(page);
    await expect(page.locator('text=Mulai dari nol')).toBeVisible();
  });

  test('halaman jadwal dapat dibuka', async ({ page }) => {
    test.skip(!ADMIN_PASS, 'ADMIN_PASS belum diisi');
    await adminLogin(page);
    await page.goto(`${BASE}/dapur/jadwal`);
    await expect(page.locator('body')).toContainText('Jadwal');
  });

  test('halaman hasil ujian dapat dibuka', async ({ page }) => {
    test.skip(!ADMIN_PASS, 'ADMIN_PASS belum diisi');
    await adminLogin(page);
    await page.goto(`${BASE}/dapur/hasil`);
    await expect(page.locator('body')).toContainText('Hasil');
  });

  test('alamat ujian bisa disalin di halaman tanpa https', async ({ page }) => {
    test.skip(!ADMIN_PASS, 'ADMIN_PASS belum diisi');
    // Seperti di http://IP: browser tidak menyediakan navigator.clipboard.
    await page.addInitScript(() => {
      Object.defineProperty(Navigator.prototype, 'clipboard', { value: undefined });
    });
    await adminLogin(page);
    await expect(page.locator('text=Mulai dari nol')).toBeVisible();
    await page.goto(`${BASE}/dapur/setting/perangkat`);
    const alamat = await page.locator('[data-role=exam-url]').innerText();
    await page.click('[data-act=copy-url]');
    await expect(page.getByText('Alamat disalin.')).toBeVisible();
    await page.locator('[data-role=dev-q]').focus();
    await page.keyboard.press('Control+V');
    await expect(page.locator('[data-role=dev-q]')).toHaveValue(alamat);
  });

  test('pencarian perangkat dikirim ke server dari halaman pertama', async ({ page }) => {
    test.skip(!ADMIN_PASS, 'ADMIN_PASS belum diisi');
    // 60 perangkat tiruan: server hanya mengirim satu halaman per permintaan.
    const semua = Array.from({ length: 60 }, (_, i) => ({
      id: `d${i + 1}`, student_name: `Peserta ${i + 1}`, exam_no: `P${i + 1}`, os: 'Android', name: 'HP', ip: '10.0.0.1',
      verified: false, last_seen_at: '2026-12-10T01:00:00Z',
    }));
    await page.route(/\/devices\?/, (route) => {
      const u = new URL(route.request().url());
      const hit = semua.filter((d) => d.student_name.includes(u.searchParams.get('q')));
      const per = Number(u.searchParams.get('per')), awal = (Number(u.searchParams.get('page')) - 1) * per;
      return route.fulfill({ json: { ok: true, devices: hit.slice(awal, awal + per), total: hit.length } });
    });
    await adminLogin(page);
    await expect(page.locator('text=Mulai dari nol')).toBeVisible();
    await page.goto(`${BASE}/dapur/setting/perangkat`);
    const info = page.locator('[data-pager-bar] [data-role=info]');
    await expect(info).toHaveText('Menampilkan 1 sampai 25 dari 60');
    await page.getByRole('button', { name: '3', exact: true }).click();
    await expect(info).toHaveText('Menampilkan 51 sampai 60 dari 60');
    await page.locator('[data-role=dev-q]').fill('Peserta 57');
    await expect(info).toHaveText('Menampilkan 1 sampai 1 dari 1');
    await expect(page.locator('[data-role=devices]')).toContainText('Peserta 57');
  });

  test('daftar yang dimuat utuh dipotong per halaman', async ({ page }) => {
    test.skip(!ADMIN_PASS, 'ADMIN_PASS belum diisi');
    await adminLogin(page);
    await expect(page.locator('text=Mulai dari nol')).toBeVisible();
    await page.goto(`${BASE}/dapur/acuan-ui`);
    const daftar = page.locator('[data-client-rows]').first();
    await expect(daftar.locator('[data-row]:visible')).toHaveCount(25);
    await daftar.getByRole('button', { name: '3', exact: true }).click();
    await expect(daftar.locator('[data-row]:visible')).toHaveCount(10);
    await expect(daftar.locator('[data-role=info]')).toHaveText('Menampilkan 51 sampai 60 dari 60');
  });
});

test.describe('alur peserta lewat API', () => {
  test('login, kerjakan satu soal, lalu selesai', async () => {
    test.skip(!EXAM_NO || !EXAM_PASS || !SCHEDULE_ID, 'variabel peserta belum lengkap');
    const ctx = await request.newContext({ baseURL: BASE });

    const login = await ctx.post('/api/peserta/login', {
      data: { exam_no: EXAM_NO, password: EXAM_PASS },
    });
    expect(login.status()).toBe(200);

    if (SCHEDULE_TOKEN) {
      const tok = await ctx.post('/api/peserta/token', {
        data: { schedule_id: SCHEDULE_ID, token: SCHEDULE_TOKEN },
      });
      expect(tok.status()).toBe(200);
    }

    const mulai = await ctx.post('/api/peserta/mulai', {
      data: { schedule_id: SCHEDULE_ID, token: SCHEDULE_TOKEN },
    });
    expect(mulai.status()).toBe(200);

    const paket = await ctx.get('/api/peserta/soal');
    expect(paket.status()).toBe(200);
    const body = await paket.json();
    const parts = body.parts || [];
    expect(parts.length).toBeGreaterThan(0);

    const first = parts[0].questions[0];
    const jawab = await ctx.post('/api/peserta/jawab', {
      data: { question_id: first.id, part_index: 0, answer: { value: 'A' } },
    });
    expect(jawab.status()).toBe(200);

    const selesai = await ctx.post('/api/peserta/selesai', { data: {} });
    expect(selesai.status()).toBe(200);

    await ctx.dispose();
  });
});
