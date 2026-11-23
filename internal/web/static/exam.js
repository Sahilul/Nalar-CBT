// exam.js: aplikasi ujian peserta (login, jadwal, token, soal, selesai).
// Berbicara dengan /api/peserta. Select dipercantik otomatis oleh ui.js.
(function () {
  "use strict";

  var API = "/api/peserta";
  var root = document.getElementById("exam-app");
  if (!root) return;

  var MATH_DELIMS = [
    { left: "$$", right: "$$", display: true },
    { left: "\\[", right: "\\]", display: true },
    { left: "$", right: "$", display: false },
    { left: "\\(", right: "\\)", display: false },
  ];

  var ACTIVE = { in_progress: 1, paused: 1, transition: 1, blocked: 1 };

  var S = {
    config: {},
    user: null,
    schedule: null,
    parts: [],
    part: 0,
    status: "",
    idx: 0,
    answers: {},
    timers: {},
    deadline: 0,
    tick: null,
    poll: null,
    broadcastAt: "",
    blurCount: 0,
    finishing: false,
    attemptId: "",
    offline: false,
  };

  // ---------- util ----------
  function esc(s) {
    return String(s == null ? "" : s)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");
  }

  function icon(name, cls) {
    var p = {
      clock: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
      logout: '<path d="M15 4h4v16h-4"/><path d="M10 8l-4 4 4 4"/><path d="M6 12h10"/>',
      left: '<path d="M15 6l-6 6 6 6"/>',
      right: '<path d="M9 6l6 6-6 6"/>',
      flag: '<path d="M5 21V4"/><path d="M5 4h11l-2 4 2 4H5"/>',
      check: '<path d="M5 12l5 5 9-10"/>',
      up: '<path d="M6 15l6-6 6 6"/>',
      down: '<path d="M6 9l6 6 6-6"/>',
      play: '<path d="M8 5l11 7-11 7z"/>',
      bell: '<path d="M6 16V11a6 6 0 0 1 12 0v5l2 2H4z"/><path d="M10 20h4"/>',
      lock: '<rect x="5" y="11" width="14" height="9" rx="2"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/>',
      x: '<path d="M6 6l12 12M18 6L6 18"/>',
      image: '<rect x="3" y="4" width="18" height="16" rx="2"/><circle cx="9" cy="10" r="2"/><path d="M21 16l-5-5-9 9"/>',
      book: '<path d="M4 5a2 2 0 0 1 2-2h13v16H6a2 2 0 0 0-2 2z"/><path d="M4 19V5"/>',
      grid: '<rect x="4" y="4" width="6" height="6" rx="1"/><rect x="14" y="4" width="6" height="6" rx="1"/><rect x="4" y="14" width="6" height="6" rx="1"/><rect x="14" y="14" width="6" height="6" rx="1"/>',
    }[name] || "";
    return '<svg class="' + (cls || "size-5") + '" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' + p + "</svg>";
  }

  function api(method, path, body) {
    var opt = { method: method, credentials: "same-origin", headers: {} };
    if (body !== undefined) {
      opt.headers["Content-Type"] = "application/json";
      opt.body = JSON.stringify(body);
    }
    return fetch(API + path, opt).then(function (r) {
      return r.json().catch(function () { return { ok: false, code: "SERVER", error: "Respons tidak valid" }; })
        .then(function (j) { j._status = r.status; return j; });
    }, function () {
      return { ok: false, code: "NETWORK", error: "Koneksi ke server terputus", _status: 0 };
    });
  }

  function media(id) { return API + "/media/" + encodeURIComponent(id); }

  // rich menampilkan HTML jawaban dari editor soal; URL media admin diganti
  // URL peserta hanya untuk tampilan, nilai jawaban tetap string aslinya.
  function rich(s) {
    return String(s == null ? "" : s).replace(/\/adm\/media\/([0-9a-fA-F-]{36})\/file/g, API + "/media/$1");
  }
  function richView(s, cls) { return '<span class="rte-view ' + (cls || "") + '">' + rich(s) + "</span>"; }
  function plain(s) {
    var d = document.createElement("div");
    d.innerHTML = String(s == null ? "" : s);
    var t = (d.textContent || "").replace(/\s+/g, " ").trim();
    return t || (d.querySelector("img,audio,video") ? "[media]" : "");
  }

  function math(el) {
    if (typeof window.renderMathInElement !== "function") return;
    try {
      window.renderMathInElement(el, { delimiters: MATH_DELIMS, throwOnError: false, ignoredTags: ["script", "noscript", "style", "textarea", "pre", "code", "option"] });
    } catch (e) { /* abaikan */ }
  }

  function fmtTime(sec) {
    sec = Math.max(0, Math.floor(sec));
    var h = Math.floor(sec / 3600), m = Math.floor((sec % 3600) / 60), s = sec % 60;
    function p(n) { return (n < 10 ? "0" : "") + n; }
    return (h > 0 ? p(h) + ":" : "") + p(m) + ":" + p(s);
  }

  function seeded(seed) {
    var h = 2166136261;
    for (var i = 0; i < seed.length; i++) { h ^= seed.charCodeAt(i); h = Math.imul(h, 16777619); }
    return function () {
      h ^= h << 13; h ^= h >>> 17; h ^= h << 5;
      return ((h >>> 0) % 100000) / 100000;
    };
  }

  function stopLoops() {
    clearInterval(S.tick); S.tick = null;
    clearInterval(S.poll); S.poll = null;
  }

  // ---------- kerangka layar ----------
  function brandBlock() {
    var c = S.config;
    var logo = c.school_logo
      ? '<img src="' + esc(c.school_logo) + '" alt="" class="size-14 rounded-2xl border border-slate-200 bg-white object-contain p-1">'
      : '<span class="flex size-14 items-center justify-center rounded-2xl border border-slate-200 bg-white text-2xl font-extrabold text-brand-600">N</span>';
    return '<div class="flex items-center gap-4">' + logo +
      '<div class="leading-tight"><p class="text-lg font-extrabold uppercase">' + esc(c.school_name || "Nalar CBT") + '</p>' +
      '<p class="text-sm text-slate-600 uppercase">' + esc(c.school_city || "Computer Based Test") + "</p></div></div>";
  }

  function shell(inner) {
    root.innerHTML = '<div class="flex min-h-screen items-center justify-center p-4">' + inner + "</div>";
  }

  function topbar(extra) {
    var u = S.user || {};
    return '<header class="sticky top-0 z-30 border-b border-slate-200 bg-white/95 backdrop-blur">' +
      '<div class="mx-auto flex h-16 max-w-6xl items-center justify-between gap-4 px-4">' +
      '<div class="flex min-w-0 items-center gap-3">' + (S.config.school_logo
        ? '<img src="' + esc(S.config.school_logo) + '" alt="" class="size-10 shrink-0 rounded-xl border border-slate-200 bg-white object-contain p-0.5">'
        : '<span class="flex size-10 shrink-0 items-center justify-center rounded-xl bg-brand-600 text-lg font-extrabold text-white">N</span>') +
      '<div class="min-w-0 leading-tight"><p class="truncate text-sm font-extrabold uppercase">' + esc(S.config.school_name || "Nalar CBT") + '</p>' +
      '<p class="truncate text-xs text-slate-500">' + esc(u.name || "") + (u.exam_no ? " &middot; " + esc(u.exam_no) : "") + "</p></div></div>" +
      '<div class="flex items-center gap-2">' + (extra || "") +
      '<button type="button" data-act="logout" class="btn btn-secondary btn-sm">' + icon("logout", "size-4") + '<span class="hidden sm:inline">Keluar</span></button></div>' +
      "</div></header>";
  }

  function alertBox(msg, kind) {
    return '<div class="alert ' + (kind === "ok" ? "alert-ok" : kind === "warn" ? "alert-warn" : "alert-err") + '" role="alert">' + esc(msg) + "</div>";
  }

  // ---------- modal konfirmasi ----------
  function confirmBox(title, body, okLabel, okClass) {
    return new Promise(function (resolve) {
      var m = document.createElement("div");
      m.className = "modal";
      m.innerHTML = '<div class="modal-card card max-w-md p-6" role="dialog" aria-modal="true">' +
        '<h2 class="text-lg font-extrabold">' + esc(title) + "</h2>" +
        '<div class="mt-2 text-sm text-slate-600">' + body + "</div>" +
        '<div class="mt-6 flex justify-end gap-2"><button type="button" data-v="0" class="btn btn-secondary">Batal</button>' +
        '<button type="button" data-v="1" class="btn ' + (okClass || "btn-primary") + '">' + esc(okLabel || "Ya") + "</button></div></div>";
      document.body.appendChild(m);
      function done(v) { m.remove(); resolve(v); }
      m.addEventListener("click", function (e) {
        var b = e.target.closest("[data-v]");
        if (b) done(b.getAttribute("data-v") === "1");
        else if (e.target === m) done(false);
      });
      m.querySelector('[data-v="1"]').focus();
    });
  }

  // ---------- login ----------
  function showLogin(err) {
    stopLoops();
    S.user = null;
    var welcome = S.config.welcome_text ? '<p class="mt-2 text-[15px] leading-relaxed text-slate-600">' + esc(S.config.welcome_text) + "</p>" : '<p class="mt-2 text-[15px] leading-relaxed text-slate-600">Masuk dengan nomor peserta dan password yang dibagikan panitia.</p>';
    shell('<div class="grid w-full max-w-4xl overflow-hidden rounded-3xl border border-slate-200 bg-white shadow-[0_20px_50px_rgba(15,23,42,0.08)] md:grid-cols-[1fr_1.15fr]">' +
      '<div class="flex flex-col justify-between gap-8 border-b border-slate-200 bg-gradient-to-b from-blue-50 to-white p-8 md:border-r md:border-b-0"><div>' + brandBlock() +
      '<div class="mt-8 border-l-4 border-blue-200 pl-5"><p class="text-2xl font-extrabold">Ujian berbasis komputer</p>' + welcome + "</div></div>" +
      '<div class="rounded-xl border border-slate-200 bg-white px-4 py-3 text-sm text-slate-600">Versi <strong class="ml-2 font-mono text-slate-900">' + esc(root.dataset.version || "") + "</strong></div></div>" +
      '<div class="p-8 md:px-14 md:py-12"><p class="text-sm font-bold tracking-wider text-brand-600 uppercase">Login peserta</p>' +
      '<h1 class="mt-1 text-3xl font-extrabold">Masuk ujian</h1>' +
      '<div class="mt-5 border-t border-dashed border-slate-300"></div>' +
      (err ? '<div class="mt-5 rounded-xl border border-red-200 bg-red-50 px-4 py-3 text-sm font-semibold text-red-700" role="alert">' + esc(err) + "</div>" : "") +
      '<form data-form="login" class="mt-5 space-y-5" autocomplete="off">' +
      '<div><label for="exam_no" class="block text-sm font-semibold text-slate-700">Nomor peserta</label>' +
      '<input id="exam_no" name="exam_no" required autofocus class="mt-2 h-12 w-full rounded-xl border border-slate-300 bg-slate-50 px-4 text-[15px] focus:border-brand-600 focus:bg-white focus:ring-4 focus:ring-blue-100 focus:outline-none"></div>' +
      '<div><label for="password" class="block text-sm font-semibold text-slate-700">Password</label>' +
      '<input id="password" name="password" type="password" required class="mt-2 h-12 w-full rounded-xl border border-slate-300 bg-slate-50 px-4 text-[15px] focus:border-brand-600 focus:bg-white focus:ring-4 focus:ring-blue-100 focus:outline-none"></div>' +
      '<button type="submit" class="h-12 w-full rounded-xl bg-brand-600 text-base font-bold text-white hover:bg-brand-700 focus:ring-4 focus:ring-blue-200 focus:outline-none disabled:opacity-60">Masuk</button>' +
      "</form></div></div>");
    var f = root.querySelector("[data-form=login]");
    f.addEventListener("submit", function (e) {
      e.preventDefault();
      var btn = f.querySelector("button[type=submit]");
      btn.disabled = true; btn.textContent = "Memproses...";
      var dev = deviceInfo();
      api("POST", "/login", { exam_no: f.exam_no.value.trim(), password: f.password.value, device_id: dev.id, device_os: dev.os, device_name: dev.name }).then(function (r) {
        if (!r.ok) { showLogin(r.error || "Login gagal"); return; }
        S.user = { exam_no: r.exam_no, name: r.name };
        sessionStorage.setItem("nalar_user", JSON.stringify(S.user));
        showSchedules();
      });
    });
  }

  // deviceInfo memberi id perangkat tetap (localStorage) untuk verifikasi device.
  function deviceInfo() {
    var id = "";
    try {
      id = localStorage.getItem("nalar_device_id") || "";
      if (!id) {
        id = (window.crypto && crypto.randomUUID) ? crypto.randomUUID() : String(Date.now()) + "-" + Math.random().toString(16).slice(2);
        localStorage.setItem("nalar_device_id", id);
      }
    } catch (e) { /* localStorage tidak tersedia */ }
    var ua = navigator.userAgent || "";
    var os = /Windows/i.test(ua) ? "Windows" : /Android/i.test(ua) ? "Android" : /iPhone|iPad/i.test(ua) ? "iOS" : /Mac OS/i.test(ua) ? "macOS" : /Linux/i.test(ua) ? "Linux" : "Lainnya";
    var br = /Edg\//.test(ua) ? "Edge" : /Chrome\//.test(ua) ? "Chrome" : /Firefox\//.test(ua) ? "Firefox" : /Safari\//.test(ua) ? "Safari" : "Browser";
    return { id: id, os: os, name: br + " di " + os };
  }

  // askLogoutCode meminta kode logout dari pengawas lewat dialog.
  function askLogoutCode(err) {
    return new Promise(function (resolve) {
      var m = document.createElement("div");
      m.className = "modal";
      m.innerHTML = '<form class="modal-card card max-w-md p-6" role="dialog" aria-modal="true" autocomplete="off">' +
        '<h2 class="text-lg font-extrabold">Kode logout</h2>' +
        '<p class="mt-2 text-sm text-slate-600">Minta kode logout kepada pengawas ruang.</p>' +
        (err ? '<div class="mt-3">' + alertBox(err) + "</div>" : "") +
        '<input name="code" required class="input mt-4" placeholder="Masukkan kode" aria-label="Kode logout">' +
        '<div class="mt-6 flex justify-end gap-2"><button type="button" data-v="0" class="btn btn-secondary">Batal</button>' +
        '<button type="submit" class="btn btn-danger">Keluar</button></div></form>';
      document.body.appendChild(m);
      var f = m.querySelector("form");
      function done(v) { m.remove(); resolve(v); }
      f.addEventListener("submit", function (e) { e.preventDefault(); done(f.code.value.trim()); });
      m.addEventListener("click", function (e) {
        if (e.target.closest("[data-v=\"0\"]") || e.target === m) done(null);
      });
      f.code.focus();
    });
  }

  function logout(err) {
    var step = S.config.logout_code ? askLogoutCode(err) : Promise.resolve("");
    step.then(function (code) {
      if (code === null) return;
      api("POST", "/logout", { code: code }).then(function (r) {
        if (r && !r.ok && r.code === "LOGOUT_CODE") { logout(r.error); return; }
        stopLoops();
        flushAll();
        sessionStorage.removeItem("nalar_user");
        showLogin();
      });
    });
  }

  // ---------- jadwal ----------
  var STATUS_LABEL = {
    not_started: ["Belum mulai", "badge-off"],
    in_progress: ["Sedang dikerjakan", "badge-info"],
    paused: ["Dijeda", "badge-warn"],
    transition: ["Jeda antar part", "badge-info"],
    blocked: ["Diblokir", "badge-err"],
    submitted: ["Selesai", "badge-ok"],
    graded: ["Selesai", "badge-ok"],
  };

  function showSchedules(msg) {
    stopLoops();
    root.innerHTML = topbar() + '<main class="mx-auto max-w-4xl px-4 py-8"><p class="text-sm text-slate-500">Memuat jadwal...</p></main>';
    root.onchange = null;
    root.onclick = function (e) {
      if (e.target.closest("[data-act=logout]")) logout();
    };
    api("GET", "/jadwal").then(function (r) {
      if (r._status === 401) { showLogin(); return; }
      var main = root.querySelector("main");
      if (!r.ok) { main.innerHTML = alertBox(r.error || "Gagal memuat jadwal"); return; }
      var list = r.schedules || [];
      var skew = r.server_time ? Date.parse(r.server_time) - Date.now() : 0;
      var nowSrv = Date.now() + skew;
      var html = '<h1 class="page-title">Jadwal ujian hari ini</h1><p class="mt-1 text-sm text-slate-500">Pilih jadwal lalu masukkan token dari pengawas.</p>';
      if (msg) html += '<div class="mt-4">' + alertBox(msg.text, msg.kind) + "</div>";
      if (!list.length) {
        html += '<div class="card mt-6 p-8 text-center text-sm text-slate-500">Tidak ada jadwal ujian untuk Anda hari ini.</div>';
      }
      html += '<div class="mt-6 grid gap-4">';
      list.forEach(function (s) {
        var st = STATUS_LABEL[s.status] || [s.status, "badge-off"];
        var done = s.status === "submitted" || s.status === "graded";
        var notYet = !done && s.status === "not_started" && s.opens_at && Date.parse(s.opens_at) > nowSrv;
        var closed = !done && s.status === "not_started" && s.closes_at && Date.parse(s.closes_at) <= nowSrv;
        var canStart = s.is_active && !done && !notYet && !closed;
        html += '<div class="card p-5" data-sch="' + esc(s.id) + '">' +
          '<div class="flex flex-wrap items-start justify-between gap-3"><div class="min-w-0">' +
          '<p class="text-xs font-bold tracking-wider text-brand-600 uppercase">' + esc(s.event_name) + "</p>" +
          '<h2 class="mt-1 text-lg font-extrabold">' + esc(s.name) + "</h2>" +
          '<p class="mt-1 text-sm text-slate-500">' + esc([s.session_name, s.room_name].filter(Boolean).join(" \u00b7 ")) + "</p></div>" +
          '<span class="badge ' + st[1] + '">' + esc(st[0]) + "</span></div>" +
          '<dl class="mt-4 grid grid-cols-3 gap-3 text-sm"><div><dt class="text-slate-500">Durasi</dt><dd class="font-bold">' + s.duration_min + ' menit</dd></div>' +
          '<div><dt class="text-slate-500">Part</dt><dd class="font-bold">' + s.part_count + "</dd></div>" +
          '<div><dt class="text-slate-500">Min. selesai</dt><dd class="font-bold">' + s.min_submit_min + " menit</dd></div></dl>";
        if (canStart) {
          html += '<form data-form="start" data-id="' + esc(s.id) + '" class="mt-4 flex flex-wrap items-end gap-3 border-t border-slate-200 pt-4">';
          if (s.use_token) {
            html += '<div class="min-w-48 flex-1"><label class="label">Token ujian</label><input name="token" required autocomplete="off" class="field w-full font-mono tracking-widest uppercase" placeholder="Masukkan token"></div>';
          }
          html += '<button type="submit" class="btn btn-primary">' + (s.status === "not_started" ? "Mulai ujian" : "Lanjutkan ujian") + "</button>" +
            '<p data-role="err" class="w-full text-sm font-semibold text-red-700"></p></form>';
        } else if (notYet) {
          html += '<p class="mt-4 border-t border-slate-200 pt-4 text-sm text-slate-500">Belum waktunya. Ujian dibuka pukul <strong>' + esc(hhmm(s.opens_at)) + "</strong>.</p>";
        } else if (closed) {
          html += '<p class="mt-4 border-t border-slate-200 pt-4 text-sm text-slate-500">Waktu sesi sudah berakhir pukul ' + esc(hhmm(s.closes_at)) + ".</p>";
        } else if (!s.is_active && !done) {
          html += '<p class="mt-4 border-t border-slate-200 pt-4 text-sm text-slate-500">Jadwal belum dibuka oleh panitia.</p>';
        }
        html += "</div>";
      });
      html += "</div>";
      main.innerHTML = html;
      main.querySelectorAll("[data-form=start]").forEach(function (f) {
        f.addEventListener("submit", function (e) {
          e.preventDefault();
          var id = f.getAttribute("data-id");
          var sch = list.filter(function (x) { return x.id === id; })[0];
          var tok = f.token ? f.token.value.trim().toUpperCase() : "";
          var btn = f.querySelector("button");
          var err = f.querySelector("[data-role=err]");
          btn.disabled = true; err.textContent = "";
          if (S.config.fullscreen) enterFullscreen();
          api("POST", "/mulai", { schedule_id: id, token: tok }).then(function (r) {
            btn.disabled = false;
            if (!r.ok) { err.textContent = r.error || "Gagal memulai ujian"; return; }
            S.schedule = sch;
            sessionStorage.setItem("nalar_sch", JSON.stringify(sch));
            startExam();
          });
        });
      });
    });
  }

  function hhmm(iso) {
    var d = new Date(iso);
    if (isNaN(d)) return "";
    return String(d.getHours()).padStart(2, "0") + ":" + String(d.getMinutes()).padStart(2, "0");
  }

  // ---------- ujian ----------
  function startExam() {
    root.innerHTML = topbar() + '<main class="mx-auto max-w-6xl px-4 py-8 text-sm text-slate-500">Memuat soal...</main>';
    Promise.all([api("GET", "/status"), api("GET", "/soal"), api("GET", "/jawaban")]).then(function (rs) {
      var st = rs[0], pk = rs[1], ans = rs[2];
      if (st._status === 401) { showLogin(); return; }
      if (!st.ok) { showSchedules({ text: st.error || "Gagal memuat status", kind: "err" }); return; }
      if (st.status === "submitted" || st.status === "graded") { showFinished(st); return; }
      if (!pk.ok) { showSchedules({ text: pk.error || "Gagal memuat soal", kind: "err" }); return; }
      S.parts = pk.parts || [];
      S.answers = {};
      (ans.answers || []).forEach(function (a) {
        S.answers[a.question_id] = { answer: a.answer || null, doubtful: !!a.doubtful, version: a.version };
      });
      S.blurCount = st.blur_count || 0;
      S.attemptId = st.attempt_id || "";
      S.idx = 0;
      mergeQueue();
      applyStatus(st, true);
      S.tick = setInterval(tick, 1000);
      S.poll = setInterval(pollStatus, 15000);
      flushQueue();
      checkFullscreen();
    });
  }

  // ---------- antrean offline ----------
  // Jawaban yang belum terkonfirmasi server disimpan di localStorage per attempt,
  // lalu dikirim ulang saat koneksi kembali.
  function qKey() { return "nalar_q_" + S.attemptId; }

  function readQueue() {
    if (!S.attemptId) return {};
    try { return JSON.parse(localStorage.getItem(qKey()) || "{}") || {}; } catch (e) { return {}; }
  }

  function writeQueue(q) {
    if (!S.attemptId) return;
    try {
      if (Object.keys(q).length) localStorage.setItem(qKey(), JSON.stringify(q));
      else localStorage.removeItem(qKey());
    } catch (e) { /* penyimpanan penuh atau tidak tersedia */ }
  }

  function enqueue(item) {
    var q = readQueue();
    q[item.question_id] = item;
    writeQueue(q);
  }

  function dequeue(qid, version) {
    var q = readQueue();
    if (q[qid] && q[qid].version <= version) { delete q[qid]; writeQueue(q); }
  }

  // mergeQueue memakai jawaban lokal yang lebih baru dari versi server.
  function mergeQueue() {
    var q = readQueue();
    Object.keys(q).forEach(function (qid) {
      var it = q[qid], cur = S.answers[qid];
      if (cur && cur.version >= it.version) { delete q[qid]; return; }
      S.answers[qid] = { answer: it.answer, doubtful: !!it.doubtful, version: it.version };
    });
    writeQueue(q);
  }

  function flushQueue() {
    if (S.flushing) return Promise.resolve();
    var q = readQueue(), ids = Object.keys(q);
    if (!ids.length) return Promise.resolve();
    S.flushing = true;
    var chain = Promise.resolve(true);
    ids.forEach(function (qid) {
      chain = chain.then(function (cont) {
        if (!cont) return false;
        var it = q[qid];
        return api("POST", "/jawab", it).then(function (r) {
          if (r.ok) { dequeue(qid, it.version); return true; }
          if (r._status === 0) return false;
          // Ditolak server (bukan masalah jaringan): jangan diulang terus.
          dequeue(qid, it.version);
          return true;
        });
      });
    });
    return chain.then(function (ok) {
      S.flushing = false;
      setOffline(!ok);
      if (ok) saveStatus("Semua jawaban tersimpan di server");
    });
  }

  function setOffline(off) {
    S.offline = off;
    var el = document.getElementById("ex-net");
    if (!el) return;
    var n = Object.keys(readQueue()).length;
    el.className = off ? "flex items-center gap-1.5 rounded-xl border border-amber-200 bg-amber-50 px-3 py-2 text-xs font-semibold text-amber-800" : "hidden";
    el.textContent = off ? "Offline" + (n ? " - " + n + " jawaban menunggu" : "") : "";
  }

  window.addEventListener("online", function () { if (S.tick) flushQueue(); });
  window.addEventListener("offline", function () { if (S.tick) setOffline(true); });

  // ---------- layar penuh wajib ----------
  function fsSupported() {
    var d = document.documentElement;
    return !!(d.requestFullscreen || d.webkitRequestFullscreen);
  }

  function isFullscreen() { return !!(document.fullscreenElement || document.webkitFullscreenElement); }

  function enterFullscreen() {
    var d = document.documentElement;
    var fn = d.requestFullscreen || d.webkitRequestFullscreen;
    if (!fn) return Promise.resolve();
    try {
      var p = fn.call(d);
      return p && p.then ? p.catch(function () {}) : Promise.resolve();
    } catch (e) { return Promise.resolve(); }
  }

  function fsRequired() { return !!(S.config.fullscreen && fsSupported() && S.tick && S.status === "in_progress"); }

  function checkFullscreen() {
    var ov = document.getElementById("ex-fs");
    if (!fsRequired() || isFullscreen()) { if (ov) ov.remove(); return; }
    if (ov) return;
    ov = document.createElement("div");
    ov.id = "ex-fs";
    ov.className = "fixed inset-0 z-[60] flex items-center justify-center bg-slate-900/80 p-4";
    ov.innerHTML = '<div class="card w-full max-w-md p-8 text-center"><span class="mx-auto flex size-14 items-center justify-center rounded-2xl bg-amber-50 text-amber-600">' + icon("lock", "size-7") + "</span>" +
      '<h2 class="mt-4 text-xl font-extrabold">Mode layar penuh wajib</h2><p class="mt-2 text-sm text-slate-600">Ujian ini harus dikerjakan dalam mode layar penuh. Keluar dari layar penuh dicatat sebagai keluar halaman.</p>' +
      '<button type="button" data-act="fs" class="btn btn-primary mt-6">Masuk layar penuh</button></div>';
    ov.addEventListener("click", function (e) {
      if (e.target.closest("[data-act=fs]")) enterFullscreen().then(checkFullscreen);
    });
    document.body.appendChild(ov);
  }

  function onFsChange() {
    if (!fsRequired()) return;
    if (!isFullscreen()) {
      flushAll();
      recordBlur();
    }
    checkFullscreen();
  }
  document.addEventListener("fullscreenchange", onFsChange);
  document.addEventListener("webkitfullscreenchange", onFsChange);

  function applyStatus(st, first) {
    if (typeof st.remaining_sec === "number" && st.deadline_at) {
      S.deadline = Date.now() + st.remaining_sec * 1000;
    } else if (!st.deadline_at) {
      S.deadline = 0;
    }
    if (st.broadcast && st.broadcast.at && st.broadcast.at !== S.broadcastAt) {
      var seen = sessionStorage.getItem("nalar_bc") || "";
      if (st.broadcast.at !== seen) showBroadcast(st.broadcast);
    }
    var prevStatus = S.status, prevPart = S.part;
    S.status = st.status;
    S.part = st.current_part || 0;
    S.finishText = st.finish_text;
    if (typeof st.allow_void === "boolean") S.allowVoid = st.allow_void;
    S.transitionEnd = st.status === "transition" && st.transition_left > 0 ? Date.now() + st.transition_left * 1000 : 0;
    if (st.status === "submitted" || st.status === "graded") { stopLoops(); showFinished(st); return; }
    if (first || prevStatus !== S.status || prevPart !== S.part) {
      if (prevPart !== S.part) S.idx = 0;
      renderExam();
    }
    checkFullscreen();
  }

  function pollStatus() {
    api("GET", "/status").then(function (st) {
      if (st._status === 401) { stopLoops(); showLogin("Sesi berakhir. Silakan login kembali."); return; }
      if (st.ok) applyStatus(st, false);
    });
  }

  function tickTransition() {
    var btn = document.querySelector("[data-act=continue]");
    if (!btn) return;
    var left = S.transitionEnd ? Math.ceil((S.transitionEnd - Date.now()) / 1000) : 0;
    var lbl = document.getElementById("ex-trans");
    if (left > 0) {
      btn.disabled = true;
      if (lbl) lbl.textContent = "Part berikutnya dapat dimulai dalam " + fmtTime(left) + ".";
    } else {
      btn.disabled = false;
      if (lbl) lbl.textContent = "";
    }
  }

  function tick() {
    tickTransition();
    S.tickN = (S.tickN || 0) + 1;
    if (S.tickN % 10 === 0 && (S.offline || Object.keys(readQueue()).length)) flushQueue();
    var el = document.getElementById("ex-timer");
    if (!S.deadline) { if (el) el.textContent = "--:--"; return; }
    if (S.status === "paused") {
      // Waktu berhenti selama jeda; geser deadline agar sisa waktu tetap.
      S.deadline += Date.now() - (S.pauseTick || Date.now());
      S.pauseTick = Date.now();
    } else S.pauseTick = 0;
    var left = (S.deadline - Date.now()) / 1000;
    if (el) {
      el.textContent = fmtTime(left);
      var box = el.parentNode;
      box.classList.toggle("bg-red-50", left <= 300);
      box.classList.toggle("text-red-700", left <= 300);
      box.classList.toggle("border-red-200", left <= 300);
    }
    if (left <= 0 && !S.finishing && S.status !== "submitted" && S.status !== "paused") {
      S.finishing = true;
      flushAll().then(function () { return api("POST", "/selesai"); }).then(function (r) {
        S.finishing = false;
        if (r.ok) { stopLoops(); showFinished(r); } else pollStatus();
      });
    }
  }

  function curPart() {
    return S.parts.filter(function (p) { return p.index === S.part; })[0] || S.parts[S.part] || null;
  }

  function isLastPart() { return S.part >= S.parts.length - 1; }

  function renderExam() {
    var part = curPart();
    var timer = '<div class="flex items-center gap-2 rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 font-mono text-base font-bold">' + icon("clock", "size-4") + '<span id="ex-timer">--:--</span></div>';
    var body;
    if (S.status === "transition") {
      body = transitionView();
    } else if (S.status === "paused") {
      body = lockView("Ujian dijeda", "Pengawas sedang menjeda ujian. Waktu tidak berjalan selama jeda. Tunggu hingga ujian dilanjutkan.");
    } else if (S.status === "blocked") {
      body = lockView("Ujian diblokir", "Anda terdeteksi meninggalkan halaman ujian terlalu sering. Hubungi pengawas untuk membuka blokir.");
    } else if (!part || !part.questions || !part.questions.length) {
      body = '<div class="card p-8 text-center text-sm text-slate-500">Tidak ada soal pada part ini.</div>' + finishBar();
    } else {
      body = examLayout(part);
    }
    root.innerHTML = topbar('<span id="ex-net" class="hidden"></span>' + timer) + '<div id="ex-banner"></div><main class="mx-auto max-w-6xl px-4 py-6">' + body + "</main>";
    bindExam();
    tick();
    renderBannerFromStore();
    setOffline(S.offline);
    if (S.status === "in_progress" && part && part.questions && part.questions.length) renderQuestion();
  }

  function finishBar() {
    return '<div class="mt-4 flex justify-end"><button type="button" data-act="finish" class="btn btn-primary">' + (isLastPart() ? "Selesai ujian" : "Selesai part") + "</button></div>";
  }

  function lockView(title, text) {
    return '<div class="card mx-auto max-w-lg p-8 text-center"><span class="mx-auto flex size-14 items-center justify-center rounded-2xl bg-amber-50 text-amber-600">' + icon("lock", "size-7") + "</span>" +
      '<h1 class="mt-4 text-xl font-extrabold">' + esc(title) + '</h1><p class="mt-2 text-sm text-slate-600">' + esc(text) + "</p>" +
      '<button type="button" data-act="refresh" class="btn btn-secondary mt-6">Periksa status</button></div>';
  }

  function transitionView() {
    var next = curPart();
    return '<div class="card mx-auto max-w-lg p-8 text-center"><span class="mx-auto flex size-14 items-center justify-center rounded-2xl bg-blue-50 text-brand-600">' + icon("book", "size-7") + "</span>" +
      '<h1 class="mt-4 text-xl font-extrabold">Part ' + S.part + " selesai</h1>" +
      '<p class="mt-2 text-sm text-slate-600">Berikutnya: <strong>Part ' + (S.part + 1) + (next ? " &middot; " + esc(next.bank_name) : "") + "</strong>. Jawaban part sebelumnya sudah dikunci.</p>" +
      '<p id="ex-trans" class="mt-3 text-sm font-semibold text-brand-600"></p>' +
      '<button type="button" data-act="continue" class="btn btn-primary mt-6">Lanjut ke part berikutnya</button></div>';
  }

  function examLayout(part) {
    var n = part.questions.length;
    return '<div class="grid gap-6 lg:grid-cols-[1fr_18rem]">' +
      '<section class="card min-w-0 p-0">' +
      '<div class="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 px-5 py-3">' +
      '<div class="flex items-center gap-2"><span id="ex-no" class="flex h-9 min-w-9 items-center justify-center rounded-lg bg-brand-600 px-2 font-bold text-white"></span>' +
      '<span class="text-sm text-slate-500">dari ' + n + "</span>" +
      '<span id="ex-type" class="badge badge-off ml-1"></span></div>' +
      '<span class="text-xs font-semibold text-slate-500 uppercase">Part ' + (S.part + 1) + " / " + S.parts.length + " &middot; " + esc(part.bank_name) + "</span></div>" +
      '<div id="ex-q" class="ex-q px-5 py-6"></div>' +
      '<div class="flex flex-wrap items-center justify-between gap-2 border-t border-slate-200 px-5 py-3">' +
      '<button type="button" data-act="prev" class="btn btn-secondary">' + icon("left", "size-4") + "Sebelumnya</button>" +
      '<label class="flex cursor-pointer items-center gap-2 rounded-xl border border-amber-200 bg-amber-50 px-3 py-2 text-sm font-semibold text-amber-800"><input type="checkbox" data-act="ragu" class="chk"> Ragu-ragu</label>' +
      '<button type="button" data-act="next" class="btn btn-primary">Berikutnya' + icon("right", "size-4") + "</button></div></section>" +
      '<aside class="card h-fit p-5 lg:sticky lg:top-20"><div class="flex items-center gap-2 text-sm font-bold">' + icon("grid", "size-4") + "Nomor soal</div>" +
      '<div id="ex-nav" class="mt-4 grid grid-cols-5 gap-2"></div>' +
      '<div class="mt-4 grid gap-1.5 text-xs text-slate-600">' +
      '<span class="flex items-center gap-2"><i class="size-3 rounded bg-emerald-500"></i>Sudah dijawab</span>' +
      '<span class="flex items-center gap-2"><i class="size-3 rounded bg-amber-400"></i>Ragu-ragu</span>' +
      '<span class="flex items-center gap-2"><i class="size-3 rounded border border-slate-300 bg-white"></i>Belum dijawab</span></div>' +
      '<p id="ex-save" class="mt-4 text-xs text-slate-500"></p>' +
      '<button type="button" data-act="finish" class="btn btn-success mt-4 w-full">' + icon("check", "size-4") + (isLastPart() ? "Selesai ujian" : "Selesai part") + "</button></aside></div>";
  }

  var TYPE_NAME = {
    1: "Pilihan ganda", 2: "Esai", 3: "Listening", 4: "Pilihan ganda kompleks", 5: "Menjodohkan",
    6: "Isian singkat", 7: "Mengurutkan", 8: "Benar / Salah", 9: "Setuju / Tidak", 10: "Menjodohkan",
    11: "Matriks isian", 12: "Matriks centang", 13: "Mengelompokkan", 14: "Rumpang", 15: "Pilihan gambar", 16: "Label gambar",
  };

  function answered(q) {
    var s = S.answers[q.id];
    if (!s || !s.answer) return false;
    var a = s.answer;
    if (a.choice) return true;
    if (a.text && String(a.text).trim()) return true;
    if (a.images && a.images.length) return true;
    var arrs = ["choices", "pairs", "order", "cells", "groups", "blanks", "labels"];
    for (var i = 0; i < arrs.length; i++) {
      var v = a[arrs[i]];
      if (v && v.some(function (x) { return x && (typeof x === "string" ? x.trim() : x.right || x); })) return true;
    }
    if (a.booleans && a.booleans.some(function (x) { return x === true || x === false; })) return true;
    if (a.checks && a.checks.some(Boolean)) return true;
    return false;
  }

  function renderNav() {
    var part = curPart();
    var nav = document.getElementById("ex-nav");
    if (!nav || !part) return;
    nav.innerHTML = part.questions.map(function (q, i) {
      var s = S.answers[q.id];
      var cls = "border border-slate-300 bg-white text-slate-700 hover:border-brand-600";
      if (s && s.doubtful) cls = "border border-amber-400 bg-amber-400 text-white";
      else if (answered(q)) cls = "border border-emerald-500 bg-emerald-500 text-white";
      if (i === S.idx) cls += " ring-2 ring-brand-600 ring-offset-2";
      return '<button type="button" data-go="' + i + '" class="flex h-10 items-center justify-center rounded-lg text-sm font-bold ' + cls + '">' + (i + 1) + "</button>";
    }).join("");
  }

  function getAns(q) { return (S.answers[q.id] && S.answers[q.id].answer) || {}; }

  function setAns(q, answer, immediate) {
    var s = S.answers[q.id] || (S.answers[q.id] = { answer: null, doubtful: false, version: 0 });
    s.answer = answer;
    s.dirty = true;
    renderNav();
    saveStatus("Menyimpan...");
    clearTimeout(S.timers[q.id]);
    if (immediate) save(q);
    else S.timers[q.id] = setTimeout(function () { save(q); }, 700);
  }

  function saveStatus(t, err) {
    var el = document.getElementById("ex-save");
    if (!el) return;
    el.textContent = t;
    el.className = "mt-4 text-xs " + (err ? "font-semibold text-red-700" : "text-slate-500");
  }

  function save(q, path) {
    var s = S.answers[q.id];
    if (!s) return Promise.resolve();
    clearTimeout(S.timers[q.id]);
    s.dirty = false;
    var v = Date.now();
    if (v <= (s.version || 0)) v = s.version + 1;
    s.version = v;
    var item = { question_id: q.id, part_index: S.part, answer: s.answer || {}, doubtful: !!s.doubtful, version: v };
    enqueue(item);
    return api("POST", path || "/jawab", item).then(function (r) {
      if (r.ok) {
        dequeue(q.id, v);
        if (S.offline) flushQueue();
        saveStatus("Jawaban tersimpan " + new Date().toLocaleTimeString("id-ID", { hour: "2-digit", minute: "2-digit", second: "2-digit" }));
      } else if (r._status === 0) {
        setOffline(true);
        saveStatus("Offline: jawaban disimpan di perangkat dan akan dikirim saat koneksi kembali.", true);
      } else { s.dirty = true; dequeue(q.id, v); saveStatus(r.error || "Gagal menyimpan. Akan dicoba lagi.", true); }
    });
  }

  function flushAll() {
    var part = curPart();
    if (!part || !part.questions) return Promise.resolve();
    return Promise.all(part.questions.filter(function (q) { return S.answers[q.id] && S.answers[q.id].dirty; }).map(function (q) { return save(q); }));
  }

  function go(i) {
    var part = curPart();
    if (!part) return;
    var q = part.questions[S.idx];
    if (q && S.answers[q.id] && S.answers[q.id].dirty) save(q);
    S.idx = Math.max(0, Math.min(part.questions.length - 1, i));
    renderQuestion();
    window.scrollTo({ top: 0, behavior: "smooth" });
  }

  function bindExam() {
    root.onclick = function (e) {
      var t = e.target.closest("[data-act],[data-go]");
      if (!t) return;
      if (t.hasAttribute("data-go")) { go(+t.getAttribute("data-go")); return; }
      var act = t.getAttribute("data-act");
      if (act === "logout") { confirmBox("Keluar dari aplikasi?", "Jawaban yang sudah tersimpan tidak hilang. Anda bisa login kembali untuk melanjutkan.", "Keluar", "btn-danger").then(function (ok) { if (ok) logout(); }); }
      else if (act === "prev") go(S.idx - 1);
      else if (act === "next") go(S.idx + 1);
      else if (act === "finish") finish();
      else if (act === "continue") cont(t);
      else if (act === "refresh") pollStatus();
      else if (act === "bc-close") closeBroadcast();
    };
    var ragu = root.querySelector("[data-act=ragu]");
    if (ragu) ragu.onclick = null;
    root.onchange = function (e) {
      if (e.target.matches("[data-act=ragu]")) {
        var q = curPart().questions[S.idx];
        var s = S.answers[q.id] || (S.answers[q.id] = { answer: null, doubtful: false, version: 0 });
        s.doubtful = e.target.checked;
        renderNav();
        save(q, "/ragu");
      }
    };
  }

  function cont(btn) {
    btn.disabled = true;
    api("POST", "/part?continue=1").then(function (r) {
      btn.disabled = false;
      if (!r.ok) {
        if (r.code === "TRANSITION_WAIT") { pollStatus(); }
        alertInto(r.error || "Gagal melanjutkan");
        return;
      }
      S.idx = 0;
      pollStatus();
    });
  }

  function alertInto(msg) {
    var b = document.getElementById("ex-banner");
    if (b) b.innerHTML = '<div class="mx-auto max-w-6xl px-4 pt-4">' + alertBox(msg) + "</div>";
  }

  function finish() {
    var part = curPart();
    var qs = (part && part.questions) || [];
    var empty = qs.filter(function (q) { return !answered(q); }).length;
    var doubt = qs.filter(function (q) { return S.answers[q.id] && S.answers[q.id].doubtful; }).length;
    var last = isLastPart();
    if (S.allowVoid === false && empty > 0) {
      alertInto("Masih ada " + empty + " soal yang belum dijawab. Semua soal wajib dijawab sebelum " + (last ? "menyelesaikan ujian." : "lanjut ke part berikutnya."));
      window.scrollTo({ top: 0, behavior: "smooth" });
      return;
    }
    var body = "<p>" + (last ? "Setelah ujian diselesaikan, jawaban tidak dapat diubah lagi." : "Setelah part ini diselesaikan, Anda tidak dapat kembali ke soal part ini.") + "</p>" +
      '<ul class="mt-3 grid gap-1"><li>Belum dijawab: <strong>' + empty + "</strong></li><li>Ragu-ragu: <strong>" + doubt + "</strong></li></ul>";
    confirmBox(last ? "Selesaikan ujian?" : "Selesaikan part ini?", body, last ? "Ya, selesai" : "Ya, lanjut", "btn-success").then(function (ok) {
      if (!ok) return;
      flushAll().then(flushQueue).then(function () {
        if (Object.keys(readQueue()).length) {
          alertInto("Masih ada jawaban yang belum terkirim karena koneksi terputus. Periksa koneksi lalu coba lagi.");
          return;
        }
        if (last) {
          api("POST", "/selesai").then(function (r) {
            if (!r.ok) { alertInto(r.code === "MIN_TIME" ? "Belum bisa diselesaikan: waktu minimum pengerjaan belum terpenuhi." : (r.error || "Gagal menyelesaikan ujian")); return; }
            stopLoops();
            showFinished(r);
          });
        } else {
          api("POST", "/part").then(function (r) {
            if (!r.ok) { alertInto(r.error || "Gagal menyelesaikan part"); return; }
            pollStatus();
          });
        }
      });
    });
  }

  function showFinished(r) {
    stopLoops();
    writeQueue({});
    var fs = document.getElementById("ex-fs");
    if (fs) fs.remove();
    if (isFullscreen() && document.exitFullscreen) document.exitFullscreen().catch(function () {});
    sessionStorage.removeItem("nalar_sch");
    var text = r.finish_text || S.finishText || S.config.finish_text || "Terima kasih, jawaban Anda sudah tersimpan.";
    var score = r.show_result && r.score != null
      ? '<div class="mt-6 rounded-2xl border border-slate-200 bg-slate-50 p-5"><p class="text-sm text-slate-500">Nilai Anda</p><p class="mt-1 text-4xl font-extrabold text-brand-600">' + (Math.round(r.score * 100) / 100) + "</p></div>"
      : "";
    root.innerHTML = topbar() + '<main class="mx-auto max-w-lg px-4 py-12"><div class="card p-8 text-center">' +
      '<span class="mx-auto flex size-14 items-center justify-center rounded-2xl bg-emerald-50 text-emerald-600">' + icon("check", "size-7") + "</span>" +
      '<h1 class="mt-4 text-2xl font-extrabold">Ujian selesai</h1><p class="mt-2 text-sm text-slate-600">' + esc(text) + "</p>" + score +
      '<button type="button" data-act="back" class="btn btn-secondary mt-6">Kembali ke jadwal</button></div></main>';
    root.onclick = function (e) {
      var t = e.target.closest("[data-act]");
      if (!t) return;
      if (t.getAttribute("data-act") === "back") showSchedules();
      if (t.getAttribute("data-act") === "logout") logout();
    };
    root.onchange = null;
  }

  // ---------- broadcast ----------
  function showBroadcast(bc) {
    S.broadcastAt = bc.at;
    S.bc = bc;
    renderBannerFromStore();
  }

  function renderBannerFromStore() {
    var el = document.getElementById("ex-banner");
    if (!el || !S.bc || sessionStorage.getItem("nalar_bc") === S.bc.at) return;
    el.innerHTML = '<div class="mx-auto max-w-6xl px-4 pt-4"><div class="flex items-start gap-3 rounded-xl border border-blue-200 bg-blue-50 px-4 py-3 text-sm text-blue-900" role="status">' +
      icon("bell", "size-5 shrink-0") + '<div class="min-w-0 flex-1"><p class="font-bold">Pengumuman pengawas</p><p class="mt-0.5 whitespace-pre-line">' + esc(S.bc.message) + "</p></div>" +
      '<button type="button" data-act="bc-close" class="text-blue-700 hover:text-blue-900" aria-label="Tutup">' + icon("x", "size-4") + "</button></div></div>";
  }

  function closeBroadcast() {
    if (S.bc) sessionStorage.setItem("nalar_bc", S.bc.at);
    var el = document.getElementById("ex-banner");
    if (el) el.innerHTML = "";
  }

  // ---------- render soal ----------
  function renderQuestion() {
    var part = curPart();
    var q = part.questions[S.idx];
    var p = q.payload || {};
    var s = S.answers[q.id];
    document.getElementById("ex-no").textContent = S.idx + 1;
    document.getElementById("ex-type").textContent = TYPE_NAME[q.type] || "Soal";
    root.querySelector("[data-act=ragu]").checked = !!(s && s.doubtful);
    root.querySelector("[data-act=prev]").disabled = S.idx === 0;
    var nextBtn = root.querySelector("[data-act=next]");
    nextBtn.disabled = S.idx >= part.questions.length - 1;

    var box = document.getElementById("ex-q");
    var html = '<div class="ex-text prose-sm max-w-none text-[15px] leading-relaxed">' + (p.text || "") + "</div>";
    if (p.media_id) html += '<img src="' + media(p.media_id) + '" alt="Gambar soal" class="mt-4 max-h-80 rounded-xl border border-slate-200">';
    if (p.image_id && q.type !== 16) html += '<img src="' + media(p.image_id) + '" alt="Gambar soal" class="mt-4 max-h-80 rounded-xl border border-slate-200">';
    if (p.audio_id) html += audioBlock(q);
    html += '<div class="mt-6" data-role="answer"></div>';
    box.innerHTML = html;
    var area = box.querySelector("[data-role=answer]");
    var r = RENDER[q.type] || RENDER[2];
    r(q, area);
    math(box);
    renderNav();
    if (window.NalarUI) window.NalarUI.enhance(box);
  }

  function playKey(q) { return "nalar_play_" + q.id; }

  function audioBlock(q) {
    var max = q.payload.max_play || 0;
    var used = +(localStorage.getItem(playKey(q)) || 0);
    var left = max ? Math.max(0, max - used) : -1;
    return '<div class="mt-4 flex flex-wrap items-center gap-3 rounded-xl border border-slate-200 bg-slate-50 p-3" data-role="audio">' +
      '<audio preload="none" src="' + media(q.payload.audio_id) + '"></audio>' +
      '<button type="button" data-role="play" class="btn btn-primary btn-sm"' + (left === 0 ? " disabled" : "") + ">" + icon("play", "size-4") + "Putar audio</button>" +
      '<span data-role="play-info" class="text-sm text-slate-600">' + (max ? "Sisa putar: " + left + " dari " + max : "Audio dapat diputar berulang") + "</span></div>";
  }

  document.addEventListener("click", function (e) {
    var b = e.target.closest("[data-role=play]");
    if (!b) return;
    var part = curPart();
    var q = part && part.questions[S.idx];
    if (!q) return;
    var wrap = b.closest("[data-role=audio]");
    var au = wrap.querySelector("audio");
    var max = q.payload.max_play || 0;
    var used = +(localStorage.getItem(playKey(q)) || 0);
    if (max && used >= max) return;
    if (!au.paused) return;
    au.currentTime = 0;
    au.play().then(function () {
      used++;
      localStorage.setItem(playKey(q), used);
      b.disabled = true;
      wrap.querySelector("[data-role=play-info]").textContent = max ? "Sisa putar: " + Math.max(0, max - used) + " dari " + max : "Sedang diputar";
      au.onended = function () { b.disabled = !!(max && used >= max); };
    }).catch(function () {
      wrap.querySelector("[data-role=play-info]").textContent = "Audio gagal diputar";
    });
  });

  function choiceCard(name, type, value, checked, label, img) {
    return '<label class="ex-opt flex cursor-pointer items-start gap-3 rounded-xl border p-3 transition ' + (checked ? "border-brand-600 bg-blue-50" : "border-slate-200 hover:border-slate-300 hover:bg-slate-50") + '">' +
      '<input type="' + type + '" name="' + name + '" value="' + esc(value) + '"' + (checked ? " checked" : "") + ' class="mt-1 ' + (type === "radio" ? "size-4 accent-brand-600" : "chk") + '">' +
      '<span class="min-w-0 flex-1">' + label + (img ? '<img src="' + media(img) + '" alt="" class="mt-2 max-h-48 rounded-lg border border-slate-200">' : "") + "</span></label>";
  }

  function optionLabel(o) {
    return '<span class="mr-2 inline-flex size-6 items-center justify-center rounded-md bg-slate-100 text-xs font-bold text-slate-700">' + esc(o.key) + "</span>" + (o.text || "");
  }

  function selectHTML(attrs, options, val, placeholder) {
    var h = "<select " + attrs + ' class="field w-full"><option value="">' + esc(placeholder || "Pilih...") + "</option>";
    options.forEach(function (o) {
      h += '<option value="' + esc(o) + '"' + (o === val ? " selected" : "") + ">" + esc(o) + "</option>";
    });
    return h + "</select>";
  }

  // richSelect: dropdown kustom yang opsinya bisa berisi HTML/gambar.
  // Nilai disimpan sebagai indeks ke daftar opsi (data-v).
  function richSelect(i, options, val, placeholder) {
    var idx = options.indexOf(val);
    var cur = idx >= 0 ? '<span class="rte-view rs-cur min-w-0 flex-1">' + rich(options[idx]) + "</span>" : '<span class="dd-ph min-w-0 flex-1">' + esc(placeholder || "Pilih...") + "</span>";
    return '<div class="dd rs w-full" data-i="' + i + '"><button type="button" class="dd-btn field w-full" aria-haspopup="listbox">' + cur +
      '<svg class="dd-chev" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M6 9l6 6 6-6"/></svg></button>' +
      '<div class="dd-pop" role="listbox"><div class="dd-list">' +
      '<div class="dd-opt rs-opt" role="option" data-v="-1"><span class="dd-ph">Kosongkan</span></div>' +
      options.map(function (o, k) {
        return '<div class="dd-opt rs-opt' + (k === idx ? " dd-active" : "") + '" role="option" data-v="' + k + '"><span class="rte-view min-w-0 flex-1">' + rich(o) + "</span></div>";
      }).join("") + "</div></div></div>";
  }

  // bindRichSelect memasang buka/tutup dan pemilihan; onPick(i, nilaiAsli).
  function bindRichSelect(area, options, onPick) {
    area.onclick = function (e) {
      var opt = e.target.closest(".rs-opt");
      var dd = e.target.closest(".rs");
      if (opt && dd) {
        var k = +opt.getAttribute("data-v");
        dd.classList.remove("dd-open");
        onPick(+dd.getAttribute("data-i"), k >= 0 ? options[k] : "");
        return;
      }
      var btn = e.target.closest(".rs .dd-btn");
      area.querySelectorAll(".rs.dd-open").forEach(function (o) { if (!btn || o !== btn.parentNode) o.classList.remove("dd-open"); });
      if (btn) btn.parentNode.classList.toggle("dd-open");
    };
    if (!document.__rsClose) {
      document.__rsClose = true;
      document.addEventListener("click", function (e) {
        document.querySelectorAll(".rs.dd-open").forEach(function (o) { if (!o.contains(e.target)) o.classList.remove("dd-open"); });
      });
      document.addEventListener("keydown", function (e) {
        if (e.key === "Escape") document.querySelectorAll(".rs.dd-open").forEach(function (o) { o.classList.remove("dd-open"); });
      });
    }
  }

  function radioPair(name, a, b, val) {
    function one(v, label) {
      var on = val === v;
      return '<label class="flex cursor-pointer items-center gap-2 rounded-lg border px-3 py-1.5 text-sm font-semibold ' + (on ? "border-brand-600 bg-blue-50 text-brand-700" : "border-slate-200 text-slate-600 hover:bg-slate-50") + '">' +
        '<input type="radio" name="' + name + '" value="' + v + '"' + (on ? " checked" : "") + ' class="size-4 accent-brand-600">' + label + "</label>";
    }
    return '<div class="flex shrink-0 gap-2">' + one("1", a) + one("0", b) + "</div>";
  }

  var RENDER = {};

  function renderChoice(q, area) {
    var a = getAns(q);
    var opts = q.payload.options || [];
    area.innerHTML = '<div class="grid gap-3' + (q.type === 15 ? " sm:grid-cols-2" : "") + '">' + opts.map(function (o) {
      return choiceCard("q", "radio", o.key, a.choice === o.key, optionLabel(o), o.media_id);
    }).join("") + "</div>";
    area.onchange = function (e) {
      setAns(q, { choice: e.target.value }, true);
      renderChoice(q, area);
      math(area);
    };
  }
  RENDER[1] = RENDER[3] = RENDER[15] = renderChoice;

  RENDER[4] = function (q, area) {
    var a = getAns(q);
    var sel = a.choices || [];
    area.innerHTML = '<p class="mb-3 text-xs font-semibold text-slate-500 uppercase">Pilih semua jawaban yang benar</p><div class="grid gap-3">' +
      (q.payload.options || []).map(function (o) {
        return choiceCard("q", "checkbox", o.key, sel.indexOf(o.key) >= 0, optionLabel(o), o.media_id);
      }).join("") + "</div>";
    area.onchange = function () {
      var picked = Array.prototype.map.call(area.querySelectorAll("input:checked"), function (i) { return i.value; });
      setAns(q, { choices: picked }, true);
      RENDER[4](q, area);
      math(area);
    };
  };

  RENDER[2] = function (q, area) {
    var a = getAns(q);
    var imgs = (a.images || []).slice();
    var up = S.config.answer_upload
      ? '<div class="mt-4"><p class="label">Lampiran gambar</p><div data-role="thumbs" class="flex flex-wrap gap-3"></div>' +
        '<label class="btn btn-secondary btn-sm mt-3 cursor-pointer">' + icon("image", "size-4") + '<span>Unggah gambar</span><input type="file" accept="image/png,image/jpeg,image/gif,image/webp" class="sr-only" data-role="file"></label>' +
        '<p data-role="uperr" class="mt-2 text-xs font-semibold text-red-700"></p><p class="mt-1 text-xs text-slate-500">Maksimal 5 MB per gambar, hingga 5 gambar.</p></div>'
      : "";
    area.innerHTML = '<label class="label">Jawaban Anda</label><textarea rows="8" class="field w-full" placeholder="Tulis jawaban di sini...">' + esc(a.text || "") + "</textarea>" + up;
    var ta = area.querySelector("textarea");
    function cur() { var o = { text: ta.value }; if (imgs.length) o.images = imgs.slice(); return o; }
    function thumbs() {
      var box = area.querySelector("[data-role=thumbs]");
      if (!box) return;
      box.innerHTML = imgs.map(function (id, i) {
        return '<div class="relative"><img src="' + media(id) + '" alt="Lampiran ' + (i + 1) + '" class="size-24 rounded-xl border border-slate-200 object-cover">' +
          '<button type="button" data-rm="' + i + '" aria-label="Hapus lampiran" class="absolute -right-2 -top-2 flex size-6 items-center justify-center rounded-full bg-red-600 text-white shadow">' + icon("x", "size-3.5") + "</button></div>";
      }).join("");
      var lbl = area.querySelector("[data-role=file]");
      if (lbl) lbl.parentNode.classList.toggle("hidden", imgs.length >= 5);
    }
    ta.oninput = function () { setAns(q, cur()); };
    thumbs();
    area.onclick = function (e) {
      var b = e.target.closest("[data-rm]");
      if (!b) return;
      imgs.splice(+b.getAttribute("data-rm"), 1);
      thumbs();
      setAns(q, cur(), true);
    };
    var fi = area.querySelector("[data-role=file]");
    if (fi) fi.onchange = function () {
      var f = fi.files && fi.files[0];
      var err = area.querySelector("[data-role=uperr]");
      err.textContent = "";
      if (!f) return;
      if (f.size > 5 * 1024 * 1024) { err.textContent = "Ukuran gambar maksimal 5 MB."; fi.value = ""; return; }
      var fd = new FormData();
      fd.append("file", f);
      err.textContent = "";
      fi.disabled = true;
      fetch(API + "/upload", { method: "POST", credentials: "same-origin", body: fd }).then(function (r) { return r.json(); }).then(function (r) {
        fi.disabled = false; fi.value = "";
        if (!r.ok) { err.textContent = r.error || "Gagal mengunggah gambar."; return; }
        imgs.push(r.id);
        thumbs();
        setAns(q, cur(), true);
      }, function () {
        fi.disabled = false; fi.value = "";
        err.textContent = "Gagal mengunggah: koneksi terputus.";
      });
    };
  };

  RENDER[6] = function (q, area) {
    var a = getAns(q);
    area.innerHTML = '<label class="label">Jawaban Anda</label><input type="text" class="field w-full max-w-md" placeholder="Tulis jawaban singkat" value="' + esc(a.text || "") + '">';
    area.querySelector("input").oninput = function (e) { setAns(q, { text: e.target.value }); };
  };

  function renderMatch(q, area) {
    var a = getAns(q);
    var map = {};
    (a.pairs || []).forEach(function (p) { map[p.left] = p.right; });
    var lefts = q.payload.lefts || [], rights = q.payload.rights || [];
    area.innerHTML = '<p class="mb-3 text-xs font-semibold text-slate-500 uppercase">Pasangkan setiap pernyataan dengan jawaban yang sesuai</p><div class="grid gap-3">' +
      lefts.map(function (l, i) {
        return '<div class="grid items-center gap-3 rounded-xl border border-slate-200 p-3 sm:grid-cols-2">' +
          richView(l, "text-[15px] font-semibold") + richSelect(i, rights, map[l] || "") + "</div>";
      }).join("") + "</div>";
    area.onchange = null;
    bindRichSelect(area, rights, function (i, v) {
      if (v) map[lefts[i]] = v; else delete map[lefts[i]];
      var pairs = [];
      lefts.forEach(function (l) { if (map[l]) pairs.push({ left: l, right: map[l] }); });
      setAns(q, { pairs: pairs }, true);
      renderMatch(q, area);
      math(area);
    });
  }
  RENDER[5] = RENDER[10] = renderMatch;

  RENDER[7] = function (q, area) {
    var a = getAns(q);
    var items = (a.order && a.order.length === (q.payload.items || []).length) ? a.order.slice() : (q.payload.items || []).slice();
    area.innerHTML = '<p class="mb-3 text-xs font-semibold text-slate-500 uppercase">Susun urutan dengan tombol naik / turun</p><ol class="grid gap-2">' +
      items.map(function (it, i) {
        return '<li class="flex items-center gap-3 rounded-xl border border-slate-200 bg-white p-3">' +
          '<span class="flex size-8 shrink-0 items-center justify-center rounded-lg bg-slate-100 text-sm font-bold">' + (i + 1) + "</span>" +
          richView(it, "min-w-0 flex-1 text-[15px]") +
          '<button type="button" data-mv="' + i + ':-1" class="btn btn-secondary btn-sm" aria-label="Naik"' + (i === 0 ? " disabled" : "") + ">" + icon("up", "size-4") + "</button>" +
          '<button type="button" data-mv="' + i + ':1" class="btn btn-secondary btn-sm" aria-label="Turun"' + (i === items.length - 1 ? " disabled" : "") + ">" + icon("down", "size-4") + "</button></li>";
      }).join("") + "</ol>";
    area.onclick = function (e) {
      var b = e.target.closest("[data-mv]");
      if (!b) return;
      var parts = b.getAttribute("data-mv").split(":");
      var i = +parts[0], j = i + +parts[1];
      var t = items[i]; items[i] = items[j]; items[j] = t;
      setAns(q, { order: items }, true);
      RENDER[7](q, area);
    };
  };

  RENDER[8] = function (q, area) {
    var a = getAns(q);
    var st = q.payload.statements || [];
    var vals = a.booleans || [];
    area.innerHTML = '<div class="grid gap-3">' + st.map(function (t, i) {
      var v = vals[i] === true ? "1" : vals[i] === false ? "0" : "";
      return '<div class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-200 p-3">' + richView(t, "min-w-0 flex-1 text-[15px]") + radioPair("b" + i, "Benar", "Salah", v) + "</div>";
    }).join("") + "</div>";
    area.onchange = function () {
      var out = st.map(function (_, i) {
        var c = area.querySelector('input[name="b' + i + '"]:checked');
        return c ? c.value === "1" : null;
      });
      setAns(q, { booleans: out }, true);
      RENDER[8](q, area);
    };
  };

  RENDER[9] = function (q, area) {
    var st = q.payload.statements || [];
    if (!st.length) { RENDER[2](q, area); return; }
    var a = getAns(q);
    var prev = {};
    String(a.text || "").split("\n").forEach(function (line) {
      var m = /^(\d+)\.\s*(Setuju|Tidak setuju)/.exec(line);
      if (m) prev[+m[1] - 1] = m[2] === "Setuju" ? "1" : "0";
    });
    area.innerHTML = '<div class="grid gap-3">' + st.map(function (t, i) {
      return '<div class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-200 p-3">' + richView(t, "min-w-0 flex-1 text-[15px]") + radioPair("s" + i, "Setuju", "Tidak setuju", prev[i] || "") + "</div>";
    }).join("") + "</div>";
    area.onchange = function () {
      var lines = [];
      st.forEach(function (t, i) {
        var c = area.querySelector('input[name="s' + i + '"]:checked');
        if (c) lines.push((i + 1) + ". " + (c.value === "1" ? "Setuju" : "Tidak setuju") + " - " + plain(t));
      });
      setAns(q, { text: lines.join("\n") }, true);
      RENDER[9](q, area);
    };
  };

  function matrix(q, area, kind) {
    var a = getAns(q);
    var cols = q.payload.columns || [], rows = q.payload.rows || [];
    var cells = kind === "text" ? (a.cells || []) : (a.checks || []);
    var h = '<div class="overflow-x-auto"><table class="w-full border-collapse text-sm"><thead><tr><th class="border border-slate-200 bg-slate-50 p-2"></th>' +
      cols.map(function (c) { return '<th class="border border-slate-200 bg-slate-50 p-2 font-semibold">' + richView(c) + "</th>"; }).join("") + "</tr></thead><tbody>";
    rows.forEach(function (r, ri) {
      h += '<tr><th class="border border-slate-200 bg-slate-50 p-2 text-left font-semibold">' + richView(r) + "</th>";
      cols.forEach(function (_, ci) {
        var k = ri * cols.length + ci;
        h += '<td class="border border-slate-200 p-2 text-center">' + (kind === "text"
          ? '<input type="text" data-k="' + k + '" value="' + esc(cells[k] || "") + '" class="field field-sm w-full min-w-24">'
          : '<input type="checkbox" data-k="' + k + '" class="chk"' + (cells[k] ? " checked" : "") + ">") + "</td>";
      });
      h += "</tr>";
    });
    area.innerHTML = h + "</tbody></table></div>";
    function collect() {
      var n = rows.length * cols.length, out = [];
      for (var k = 0; k < n; k++) {
        var el = area.querySelector('[data-k="' + k + '"]');
        out.push(kind === "text" ? (el ? el.value : "") : !!(el && el.checked));
      }
      return out;
    }
    if (kind === "text") area.oninput = function () { setAns(q, { cells: collect() }); };
    else area.onchange = function () { setAns(q, { checks: collect() }, true); };
  }
  RENDER[11] = function (q, area) { matrix(q, area, "text"); };
  RENDER[12] = function (q, area) { matrix(q, area, "check"); };

  RENDER[13] = function (q, area) {
    var a = getAns(q);
    var items = q.payload.items || [], cats = q.payload.categories || [];
    var groups = a.groups || [];
    var order = items.map(function (_, i) { return i; });
    var rnd = seeded(q.id);
    for (var i = order.length - 1; i > 0; i--) { var j = Math.floor(rnd() * (i + 1)); var t = order[i]; order[i] = order[j]; order[j] = t; }
    area.innerHTML = '<p class="mb-3 text-xs font-semibold text-slate-500 uppercase">Tentukan kelompok untuk setiap item</p><div class="grid gap-3">' +
      order.map(function (idx) {
        return '<div class="grid items-center gap-3 rounded-xl border border-slate-200 p-3 sm:grid-cols-2">' + richView(items[idx], "text-[15px] font-semibold") +
          richSelect(idx, cats, groups[idx] || "", "Pilih kelompok...") + "</div>";
      }).join("") + "</div>";
    area.onchange = null;
    bindRichSelect(area, cats, function (i, v) {
      var out = items.map(function (_, k) { return groups[k] || ""; });
      out[i] = v;
      setAns(q, { groups: out }, true);
      RENDER[13](q, area);
      math(area);
    });
  };

  RENDER[14] = function (q, area) {
    var a = getAns(q);
    var n = q.payload.blank_count || 0;
    var vals = a.blanks || [];
    var text = q.payload.cloze_text || "";
    var used = {};
    var html = esc(text).replace(/\{\{\s*(\d+)\s*\}\}|\[(\d+)\]/g, function (m, d1, d2) {
      var k = +(d1 || d2) - 1;
      if (k < 0 || k >= n) return m;
      used[k] = true;
      return '<input type="text" data-k="' + k + '" value="' + esc(vals[k] || "") + '" aria-label="Rumpang ' + (k + 1) + '" class="mx-1 inline-block h-9 w-36 rounded-lg border border-slate-300 bg-slate-50 px-2 align-middle text-sm focus:border-brand-600 focus:bg-white focus:outline-none">';
    });
    var rest = "";
    for (var k = 0; k < n; k++) {
      if (used[k]) continue;
      rest += '<div class="flex items-center gap-2"><span class="w-8 text-center font-mono text-sm text-slate-600">' + (k + 1) + '</span><input type="text" data-k="' + k + '" value="' + esc(vals[k] || "") + '" class="field w-full max-w-md"></div>';
    }
    area.innerHTML = (text ? '<div class="rounded-xl border border-slate-200 bg-slate-50 p-4 text-[15px] leading-loose whitespace-pre-line">' + html + "</div>" : "") +
      (rest ? '<div class="mt-4 grid gap-2"><p class="text-xs font-semibold text-slate-500 uppercase">Isi setiap rumpang</p>' + rest + "</div>" : "");
    area.oninput = function () {
      var out = [];
      for (var k = 0; k < n; k++) { var el = area.querySelector('[data-k="' + k + '"]'); out.push(el ? el.value : ""); }
      setAns(q, { blanks: out });
    };
  };

  RENDER[16] = function (q, area) {
    var a = getAns(q);
    var pts = q.payload.points || [], keys = q.payload.label_keys || [];
    var labels = a.labels || [];
    var img = q.payload.image_id
      ? '<div class="relative inline-block max-w-full"><img src="' + media(q.payload.image_id) + '" alt="Gambar berlabel" class="block max-h-[28rem] max-w-full rounded-xl border border-slate-200">' +
        pts.map(function (p, i) {
          return '<span class="absolute flex size-7 -translate-x-1/2 -translate-y-1/2 items-center justify-center rounded-full border-2 border-white bg-brand-600 text-xs font-bold text-white shadow" style="left:' + (+p.x) + "%;top:" + (+p.y) + '%">' + (i + 1) + "</span>";
        }).join("") + "</div>"
      : "";
    area.innerHTML = img + '<div class="mt-4 grid gap-3 sm:grid-cols-2">' + pts.map(function (_, i) {
      return '<div class="flex items-center gap-3"><span class="flex size-8 shrink-0 items-center justify-center rounded-full bg-brand-600 text-sm font-bold text-white">' + (i + 1) + "</span>" +
        '<div class="flex-1">' + selectHTML('data-i="' + i + '"', keys, labels[i] || "", "Pilih label...") + "</div></div>";
    }).join("") + "</div>";
    area.onchange = function () {
      var out = pts.map(function () { return ""; });
      area.querySelectorAll("select").forEach(function (s) { out[+s.getAttribute("data-i")] = s.value; });
      setAns(q, { labels: out }, true);
    };
  };

  // ---------- deteksi keluar halaman ----------
  function recordBlur() {
    api("POST", "/blur").then(function (r) {
      if (!r.ok) return;
      S.blurCount = r.blur_count;
      if (r.blocked) { pollStatus(); return; }
      alertInto("Peringatan: Anda meninggalkan halaman ujian (" + r.blur_count + " kali). Aktivitas ini dicatat oleh pengawas.");
    });
  }

  document.addEventListener("visibilitychange", function () {
    if (document.visibilityState !== "hidden" || S.status !== "in_progress" || !S.tick) return;
    flushAll();
    recordBlur();
  });

  window.addEventListener("beforeunload", function () { flushAll(); });

  // ---------- boot ----------
  function boot() {
    api("GET", "/config").then(function (c) {
      S.config = c.ok ? c : {};
      try { S.user = JSON.parse(sessionStorage.getItem("nalar_user") || "null"); } catch (e) { S.user = null; }
      return api("GET", "/status");
    }).then(function (st) {
      if (st.ok && ACTIVE[st.status]) { startExam(); return; }
      api("GET", "/jadwal").then(function (r) {
        if (r._status === 401) showLogin();
        else showSchedules();
      });
    });
  }

  boot();
})();
