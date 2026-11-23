// Uji beban Nalar CBT (F6.12).
//
// Skenario: login peserta, ambil paket soal, autosave tiap 10 detik, lalu
// submit. Target PLAN §3.5: p95 autosave < 100 ms pada profil single,
// galat < 0,1 persen, dan tidak ada jawaban hilang.
//
// Jalankan:
//   k6 run -e BASE_URL=http://localhost:9989 \
//          -e EXAM_NO=9001 -e PASSWORD=rahasia \
//          -e SCHEDULE_ID=<uuid> -e TOKEN=<token> \
//          -e VUS=100 -e DURATION=2m scripts/k6/exam.js
//
// Untuk uji terdistribusi 10k-100k VU, jalankan beberapa instance k6 dengan
// pembagian VUS dan pakai `--out` ke backend metrik bersama.

import http from 'k6/http';
import { check, sleep } from 'k6';
import { Trend, Rate, Counter } from 'k6/metrics';

const BASE = __ENV.BASE_URL || 'http://localhost:9989';
const EXAM_NO = __ENV.EXAM_NO || '9001';
const PASSWORD = __ENV.PASSWORD || 'rahasia';
const SCHEDULE_ID = __ENV.SCHEDULE_ID || '';
const TOKEN = __ENV.TOKEN || '';
const AUTOSAVE_SEC = Number(__ENV.AUTOSAVE_SEC || 10);
// PREFIX + nomor urut VU dipakai agar tiap VU memakai peserta berbeda.
// Kosongkan PREFIX untuk memakai EXAM_NO yang sama di semua VU.
const PREFIX = __ENV.PREFIX || '';
const PAD = Number(__ENV.PAD || 4);
// Waktu tunggu sebelum submit agar min_submit_min jadwal terpenuhi.
// Isi 0 bila jadwal tidak memakai batas waktu minimum.
const MIN_SUBMIT_SEC = Number(__ENV.MIN_SUBMIT_SEC || 0);

const autosaveLatency = new Trend('autosave_latency', true);
const autosaveErrors = new Rate('autosave_errors');
const answersLost = new Counter('answers_lost');

export const options = {
  scenarios: {
    exam: {
      executor: 'ramping-vus',
      startVUs: 0,
      stages: [
        { duration: __ENV.RAMP || '30s', target: Number(__ENV.VUS || 100) },
        { duration: __ENV.DURATION || '2m', target: Number(__ENV.VUS || 100) },
        { duration: '15s', target: 0 },
      ],
    },
  },
  thresholds: {
    http_req_failed: ['rate<0.001'],
    autosave_latency: ['p(95)<100'],
    autosave_errors: ['rate<0.001'],
  },
};

function jsonHeaders() {
  return { 'Content-Type': 'application/json' };
}

export default function () {
  const jar = http.cookieJar();

  let examNo = EXAM_NO;
  if (PREFIX) {
    const n = String(__VU).padStart(PAD, '0');
    examNo = `${PREFIX}${n}`;
  }

  const login = http.post(
    `${BASE}/api/peserta/login`,
    JSON.stringify({ exam_no: examNo, password: PASSWORD }),
    { headers: jsonHeaders() },
  );
  if (!check(login, { 'login 200': (r) => r.status === 200 })) {
    sleep(1);
    return;
  }

  if (SCHEDULE_ID && TOKEN) {
    const tok = http.post(
      `${BASE}/api/peserta/token`,
      JSON.stringify({ schedule_id: SCHEDULE_ID, token: TOKEN }),
      { headers: jsonHeaders() },
    );
    check(tok, { 'token 200': (r) => r.status === 200 });
  }

  const start = http.post(
    `${BASE}/api/peserta/mulai`,
    JSON.stringify({ schedule_id: SCHEDULE_ID, token: TOKEN }),
    { headers: jsonHeaders() },
  );
  check(start, { 'mulai 200': (r) => r.status === 200 });

  const paket = http.get(`${BASE}/api/peserta/soal`);
  if (!check(paket, { 'soal 200': (r) => r.status === 200 })) {
    sleep(1);
    return;
  }

  let questions = [];
  try {
    const body = paket.json();
    const parts = body.parts || [];
    for (const p of parts) {
      for (const q of p.questions || []) {
        questions.push(q);
      }
    }
  } catch (e) {
    questions = [];
  }
  if (questions.length === 0) {
    sleep(1);
    return;
  }

  const q = questions[0];
  const questionId = q.id || q.question_id;

  for (let i = 0; i < 3; i++) {
    const payload = JSON.stringify({
      question_id: questionId,
      answer: { value: 'A' },
    });
    const res = http.post(`${BASE}/api/peserta/jawab`, payload, {
      headers: jsonHeaders(),
      tags: { name: 'autosave' },
    });
    autosaveLatency.add(res.timings.duration);
    const ok = res.status === 200;
    autosaveErrors.add(!ok);
    if (!ok) {
      answersLost.add(1);
    }
    check(res, { 'jawab 200': (r) => r.status === 200 });
    sleep(AUTOSAVE_SEC);
  }

  if (MIN_SUBMIT_SEC > 0) {
    sleep(MIN_SUBMIT_SEC);
  }

  const finish = http.post(
    `${BASE}/api/peserta/selesai`,
    JSON.stringify({}),
    { headers: jsonHeaders() },
  );
  check(finish, { 'selesai 200': (r) => r.status === 200 });
  jar.clear(BASE);
  sleep(1);
}
