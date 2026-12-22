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
    skew: 0,          // selisih jam server - jam perangkat (ms)
    submitOpenAt: 0,  // waktu server (ms) ujian boleh dikumpulkan; 0 = tidak diketahui
    unloading: false, // halaman sedang di-reload/ditutup
    picking: 0,       // waktu pemilih gambar jawaban dibuka
    away: false,      // fokus sedang hilang dan sudah dicatat
    lastBlurAt: 0,
    tryNo: 1,         // percobaan berjalan (ulang otomatis)
    translated: false, // halaman sedang diterjemahkan browser
  };

  function serverNow() { return Date.now() + (S.skew || 0); }

  // Util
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
      offline: '<path d="M12 20h.01"/><path d="M8.5 16.4a5 5 0 0 1 7 0"/><path d="M5 12.9a10 10 0 0 1 5.2-2.7"/><path d="M19 12.9a10 10 0 0 0-2.4-1.6"/><path d="M2 8.8a15 15 0 0 1 4.2-2.6"/><path d="M22 8.8a15 15 0 0 0-11.3-3.7"/><path d="M3 3l18 18"/>',
      login: '<path d="M9 4H6a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h3"/><path d="M14 16l4-4-4-4"/><path d="M18 12H8"/>',
      user: '<circle cx="12" cy="8" r="4"/><path d="M4 20c1.5-4 4.5-6 8-6s6.5 2 8 6"/>',
      lock: '<rect x="4.5" y="10.5" width="15" height="10" rx="2"/><path d="M8 10.5V7a4 4 0 0 1 8 0v3.5"/>',
      eye: '<path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12z"/><circle cx="12" cy="12" r="3"/>',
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
    return String(s == null ? "" : s).replace(/\/(?:adm|dapur)\/media\/([0-9a-fA-F-]{36})\/file/g, API + "/media/$1");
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
    clearTimeout(S.refresh); S.refresh = null;
    clearTimeout(S.finPoll); S.finPoll = null;
  }

  // Kerangka layar
  function brandBlock() {
    var c = S.config;
    var logo = c.school_logo
      ? '<img src="' + esc(c.school_logo) + '" alt="" class="size-14 rounded-2xl border border-slate-200 bg-white object-contain p-1">'
      : '<span class="flex size-14 items-center justify-center rounded-2xl border border-slate-200 bg-white text-2xl font-extrabold text-brand-600">N</span>';
    return '<div class="flex items-center gap-4">' + logo +
      '<div class="leading-tight"><p class="text-lg font-extrabold uppercase">' + esc(c.school_name || "Nalar CBT") + '</p>' +
      '<p class="text-sm text-slate-600 uppercase">' + esc(c.school_city || "Computer Based Test") + "</p></div></div>";
  }

  // Modal nomor soal dipasang di body (di luar root), jadi harus dibuang manual
  // setiap kali layar diganti agar tidak tertinggal di layar lain.
  function dropNav() {
    var m = document.getElementById("ex-navmodal");
    if (m && m.parentNode) m.parentNode.removeChild(m);
  }

  function shell(inner) {
    dropNav();
    root.innerHTML = '<div class="flex min-h-screen items-center justify-center p-4">' + inner + "</div>";
  }

  // below: isi di bawah baris utama, ikut menempel saat halaman digulir.
  function topbar(extra, below) {
    var u = S.user || {};
    return '<header class="sticky top-0 z-30 border-b border-slate-200 bg-white/95 backdrop-blur">' +
      '<div class="mx-auto flex h-16 max-w-6xl items-center justify-between gap-4 px-4">' +
      '<div class="flex min-w-0 items-center gap-3">' + (S.config.school_logo
        ? '<img src="' + esc(S.config.school_logo) + '" alt="" class="size-10 shrink-0 rounded-xl border border-slate-200 bg-white object-contain p-0.5">'
        : '<span class="flex size-10 shrink-0 items-center justify-center rounded-xl bg-brand-600 text-lg font-extrabold text-white">N</span>') +
      '<div class="min-w-0 leading-tight"><p class="truncate text-sm font-extrabold uppercase">' + esc(S.config.school_name || "Nalar CBT") + '</p>' +
      '<p class="truncate text-xs text-slate-500">' + esc(u.name || "") + (u.exam_no ? " &middot; " + esc(u.exam_no) : "") + "</p></div></div>" +
      '<div class="flex items-center gap-2">' + (extra || "") +
      '<button type="button" data-act="logout" class="btn btn-secondary btn-sm" aria-label="Keluar">' + icon("logout", "size-4") + '<span class="hidden sm:inline">Keluar</span></button></div>' +
      "</div>" + (below || "") + "</header>";
  }

  function alertBox(msg, kind) {
    return '<div class="alert ' + (kind === "ok" ? "alert-ok" : kind === "warn" ? "alert-warn" : "alert-err") + '" role="alert">' + esc(msg) + "</div>";
  }

  // Modal konfirmasi. single = dialog pemberitahuan dengan satu tombol.
  function confirmBox(title, body, okLabel, okClass, single) {
    return new Promise(function (resolve) {
      var prev = document.activeElement;
      var m = document.createElement("div");
      m.className = "modal ex-confirm-wrap";
      m.innerHTML = '<div class="ex-confirm card" role="alertdialog" aria-modal="true" aria-labelledby="ex-cf-title" aria-describedby="ex-cf-body">' +
        '<h2 id="ex-cf-title" class="text-lg font-extrabold text-slate-900">' + esc(title) + "</h2>" +
        '<div id="ex-cf-body" class="mt-2 text-sm leading-relaxed text-slate-600">' + body + "</div>" +
        '<div class="ex-confirm-actions' + (single ? " is-single" : "") + '">' +
        (single ? "" : '<button type="button" data-v="0" class="btn btn-secondary">Batal</button>') +
        '<button type="button" data-v="1" class="btn ' + (okClass || "btn-primary") + '">' + esc(okLabel || "Ya") + "</button></div></div>";
      document.body.appendChild(m);
      function done(v) {
        document.removeEventListener("keydown", onKey, true);
        m.remove();
        if (prev && prev.focus) prev.focus();
        resolve(v);
      }
      function onKey(e) {
        if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); done(false); }
        else if (e.key === "Tab") {
          var bs = m.querySelectorAll("button");
          var first = bs[0], last = bs[bs.length - 1];
          if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus(); }
          else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus(); }
        }
      }
      document.addEventListener("keydown", onKey, true);
      m.addEventListener("click", function (e) {
        var b = e.target.closest("[data-v]");
        if (b) done(b.getAttribute("data-v") === "1");
        else if (e.target === m) done(false);
      });
      // Fokus awal di "Batal": Enter tidak langsung mengumpulkan ujian.
      m.querySelector(single ? '[data-v="1"]' : '[data-v="0"]').focus();
    });
  }

  // infoBox menampilkan pesan yang menghalangi aksi siswa (bukan banner).
  function infoBox(title, body) {
    return confirmBox(title, body, "Mengerti", "btn-primary", true);
  }

  // Login
  // Warna aksen mengikuti setting "Warna utama" (exam.color) bila ada.
  function accent() {
    var v = String(S.config.color || "").trim();
    return /^#[0-9a-fA-F]{6}$/.test(v) ? v : "#2563eb";
  }

  function showLogin(err) {
    stopLoops();
    S.user = null;
    var c = S.config;
    var ac = accent();
    var field = 'mt-2 flex h-12 overflow-hidden rounded-xl border border-slate-300 bg-white focus-within:border-[color:var(--ac)] focus-within:ring-4 focus-within:ring-[color:var(--ac-soft)]';
    var addon = '<span class="flex w-12 items-center justify-center border-r border-slate-200 bg-slate-50 text-slate-500">';
    dropNav();
    root.onclick = null;
    root.onchange = null;
    root.onkeydown = null;
    root.innerHTML = '<div class="min-h-screen bg-slate-100" style="--ac:' + ac + ';--ac-soft:' + ac + '2e">' +
      '<div class="login-band bg-[color:var(--ac)] pt-10 pb-24"><div class="login-orn" aria-hidden="true"></div><div class="mx-auto flex max-w-md items-center gap-4 px-4">' +
      '<span class="flex size-16 shrink-0 items-center justify-center overflow-hidden rounded-2xl bg-white p-1.5">' +
      (c.school_logo ? '<img src="' + esc(c.school_logo) + '" alt="" class="size-full object-contain">' : '<span class="text-2xl font-extrabold text-[color:var(--ac)]">N</span>') + "</span>" +
      '<div class="min-w-0 leading-tight text-white"><p class="truncate text-lg font-extrabold uppercase">' + esc(c.school_name || "Nalar CBT") + "</p>" +
      '<p class="truncate text-sm text-white/80 uppercase">' + esc(c.school_name ? (c.school_city || "") : "Computer Based Test") + "</p></div></div></div>" +
      '<main class="mx-auto -mt-14 max-w-md px-4 pb-10"><div class="rounded-2xl border border-slate-200 bg-white shadow-[0_12px_32px_rgba(15,23,42,0.08)]">' +
      '<h1 class="flex items-center gap-3 border-b border-slate-200 px-6 py-4 text-xl font-bold">' + icon("login", "size-6 text-[color:var(--ac)]") + "Login peserta</h1>" +
      '<div class="px-6 py-6">' +
      (err ? '<div class="mb-5 rounded-xl border border-red-200 bg-red-50 px-4 py-3 text-sm font-semibold text-red-700" role="alert">' + esc(err) + "</div>" : "") +
      '<form data-form="login" class="space-y-5" autocomplete="off">' +
      '<div><label for="exam_no" class="block text-sm font-semibold text-slate-700">Nomor ujian</label>' +
      '<div class="' + field + '">' + addon + icon("user", "size-5") + "</span>" +
      '<input id="exam_no" name="exam_no" placeholder="Nomor ujian" autocomplete="username" required autofocus class="min-w-0 flex-1 px-4 text-[15px] focus:outline-none"></div></div>' +
      '<div><label for="password" class="block text-sm font-semibold text-slate-700">Password</label>' +
      '<div class="' + field + '">' + addon + icon("lock", "size-5") + "</span>" +
      '<input id="password" name="password" type="password" placeholder="••••••••" autocomplete="current-password" required class="min-w-0 flex-1 px-4 text-[15px] focus:outline-none">' +
      '<button type="button" data-act="togglepw" aria-label="Tampilkan password" title="Tampilkan password" class="flex w-12 items-center justify-center text-slate-500 hover:text-slate-900">' + icon("eye", "size-5") + "</button></div></div>" +
      '<button type="submit" class="h-12 w-full rounded-xl bg-[color:var(--ac)] text-base font-bold text-white hover:brightness-95 focus:ring-4 focus:ring-[color:var(--ac-soft)] focus:outline-none disabled:opacity-60">Masuk</button>' +
      "</form></div></div>" +
      // Pemisah berhias, sama dengan loginSep di auth.templ.
      '<div class="login-sep mt-8" aria-hidden="true"><svg class="size-5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.2">' +
      '<ellipse cx="12" cy="6.5" rx="2.8" ry="5.2"/><ellipse cx="12" cy="17.5" rx="2.8" ry="5.2"/><ellipse cx="6.5" cy="12" rx="5.2" ry="2.8"/><ellipse cx="17.5" cy="12" rx="5.2" ry="2.8"/>' +
      '<circle cx="12" cy="12" r="1.2" fill="currentColor"/></svg></div>' +
      '<p class="mt-3 text-center text-sm text-slate-500">&copy; ' + new Date().getFullYear() + ' Nalar CBT · <span class="font-mono">' + esc(root.dataset.version || "") + "</span></p>" +
      "</main></div>";
    var f = root.querySelector("[data-form=login]");
    var tg = root.querySelector("[data-act=togglepw]");
    tg.addEventListener("click", function () {
      var show = f.password.type === "password";
      f.password.type = show ? "text" : "password";
      tg.setAttribute("aria-label", show ? "Sembunyikan password" : "Tampilkan password");
    });
    f.addEventListener("submit", function (e) {
      e.preventDefault();
      var btn = f.querySelector("button[type=submit]");
      btn.disabled = true; btn.textContent = "Memproses...";
      var dev = deviceInfo();
      api("POST", "/login", { exam_no: f.exam_no.value.trim(), password: f.password.value, device_id: dev.id, device_os: dev.os, device_name: dev.name }).then(function (r) {
        if (!r.ok) { showLogin(r.error || "Login gagal"); return; }
        S.user = { exam_no: r.exam_no, name: r.name };
        sessionStorage.setItem("nalar_user", JSON.stringify(S.user));
        showSchedules(null, "jadwal", hashSchedule());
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
      // Jawaban dikirim dulu selagi sesi login masih ada; setelah /logout
      // server menolaknya.
      flushAll().then(flushQueue).then(function () {
        var left = Object.keys(readQueue()).length;
        if (!left) return true;
        return confirmBox("Ada jawaban yang belum terkirim",
          "<p>" + left + " jawaban belum sampai ke server. Jawaban itu tetap tersimpan di perangkat ini dan dikirim saat kamu login lagi di perangkat ini. Sebaiknya periksa koneksi dulu.</p>",
          "Tetap keluar", "btn-danger");
      }).then(function (go) {
        if (!go) return;
        api("POST", "/logout", { code: code }).then(function (r) {
          if (r && !r.ok && r.code === "LOGOUT_CODE") { logout(r.error); return; }
          stopLoops();
          // Hitungan putar attempt yang masih berjalan tetap disimpan agar
          // logout lalu login lagi tidak mengembalikan jatah putar.
          clearPlays(ACTIVE[S.status] ? S.attemptId : "");
          sessionStorage.removeItem("nalar_user");
          showLogin();
        });
      });
    });
  }

  // Jadwal
  var STATUS_LABEL = {
    not_started: ["Belum mulai", "badge-off"],
    in_progress: ["Sedang dikerjakan", "badge-info"],
    paused: ["Dijeda", "badge-warn"],
    transition: ["Jeda antar part", "badge-info"],
    blocked: ["Diblokir", "badge-err"],
    submitted: ["Selesai", "badge-ok"],
    graded: ["Selesai", "badge-ok"],
  };

  function tabsHtml(active) {
    function tab(id, label) {
      return '<button type="button" role="tab" id="ex-tab-' + id + '" data-tab="' + id + '" class="ex-tab" aria-controls="ex-tabbody" aria-selected="' + (active === id) + '" tabindex="' + (active === id ? "0" : "-1") + '">' + label + "</button>";
    }
    return '<div class="flex flex-wrap items-end justify-between gap-x-4 gap-y-1"><h1 class="page-title">Ujian</h1>' +
      '<p class="text-sm font-semibold text-slate-600" data-role="today">' + esc(fmtLongDate(new Date())) + "</p></div>" +
      '<div class="ex-tabs" role="tablist" aria-label="Ujian">' + tab("jadwal", "Jadwal ujian") + tab("hasil", "Hasil ujian") + "</div>";
  }

  function fmtLongDate(d) {
    if (isNaN(d)) return "";
    return d.toLocaleDateString("id-ID", { weekday: "long", day: "numeric", month: "long", year: "numeric" });
  }

  function fmtDateTime(iso) {
    var d = new Date(iso);
    if (isNaN(d)) return "-";
    return d.toLocaleDateString("id-ID", { day: "numeric", month: "short", year: "numeric" }) + ", " + hhmm(iso);
  }

  function loadingBox(text) {
    return '<div class="card flex items-center gap-3 p-5 text-sm text-slate-600" role="status"><span class="ex-spin" aria-hidden="true"></span>' + esc(text) + "</div>";
  }

  function errorBox(text) {
    return '<div class="card p-5" role="alert"><p class="text-sm font-semibold text-red-700">' + esc(text) + "</p>" +
      '<button type="button" data-act="retry" class="btn btn-secondary btn-sm mt-3">Muat ulang</button></div>';
  }

  // scheduleState menurunkan satu keadaan tampilan dari status attempt dan
  // sesi yang dibuka pengawas (docs/spec/sesi-ulang.md).
  function scheduleState(s) {
    if (s.retake_open) return "retake";
    if (s.locked_by && s.status === "not_started") return "locked";
    if (s.status === "in_progress" || s.status === "paused" || s.status === "transition") return "resume";
    if (s.status === "blocked") return "blocked";
    if (s.status !== "not_started") return "resume";
    if (s.session_open) return "ready";
    return s.open_session ? "other" : "waiting";
  }

  var STATE_INFO = {
    ready: ["Bisa dimulai", "badge-ok"],
    resume: ["Sedang dikerjakan", "badge-info"],
    waiting: ["Menunggu dibuka", "badge-off"],
    other: ["Bukan sesimu", "badge-off"],
    blocked: ["Diblokir", "badge-err"],
    retake: ["Harus diulang", "badge-warn"],
    locked: ["Terkunci", "badge-off"],
  };

  // scheduleFacts adalah ringkasan jam, durasi, part, dan batas kumpul.
  function scheduleFacts(s) {
    var facts = [s.duration_min + " menit"];
    if (s.start_time) facts.unshift("Mulai " + s.start_time.replace(":", "."));
    if (s.part_count > 1) facts.push(s.part_count + " part");
    if (s.min_submit_min > 0) facts.push("kumpul setelah " + s.min_submit_min + " menit");
    return facts;
  }

  function scheduleBadge(s) {
    var state = scheduleState(s);
    var info = state === "resume" && STATUS_LABEL[s.status] ? STATUS_LABEL[s.status] : STATE_INFO[state];
    return '<span class="badge ' + info[1] + '">' + esc(info[0]) + "</span>";
  }

  // scheduleCard menampilkan satu jadwal di daftar. Jadwal yang bisa
  // dikerjakan menjadi tautan ke halaman detail (token dan tombol mulai ada
  // di sana); jadwal lain hanya menampilkan keterangan.
  function scheduleCard(s) {
    var state = scheduleState(s);
    var canStart = state === "ready" || state === "resume" || state === "retake";
    var tag = canStart ? "a" : "article";
    var h = "<" + tag + ' class="ex-sch card' + (canStart ? " is-open ex-sch-link" : "") + '" data-sch="' + esc(s.id) + '"' +
      (canStart ? ' href="#jadwal-' + esc(s.id) + '" data-open-sch="' + esc(s.id) + '"' : ' aria-labelledby="sch-' + esc(s.id) + '"') + ">" +
      '<div class="ex-sch-time">' + (s.session_name
        ? '<p class="text-xs font-semibold text-slate-600">Sesimu</p><p class="ex-sch-start">' + esc(s.session_name) + "</p>"
        : '<p class="text-xs font-semibold text-slate-600">Tanpa sesi</p>') + "</div>" +
      '<div class="min-w-0 flex-1 p-4 sm:p-5">' +
      '<div class="flex flex-wrap items-start justify-between gap-2"><div class="min-w-0">' +
      '<p class="text-sm font-semibold text-slate-600">' + esc(s.event_name) + "</p>" +
      '<h2 id="sch-' + esc(s.id) + '" class="text-lg leading-snug font-extrabold text-slate-900">' + esc(s.name) + "</h2></div>" +
      scheduleBadge(s) + "</div>" +
      (s.room_name ? '<p class="mt-1 text-sm text-slate-600">' + esc(s.room_name) + "</p>" : "") +
      '<p class="mt-2 text-sm font-semibold text-slate-800 tabular-nums">' + esc(scheduleFacts(s).join(" \u00b7 ")) + "</p>";
    if (canStart) {
      if (state === "retake" && s.retake) {
        h += '<p class="mt-3 text-sm text-slate-700">' + esc(retakeScoreText(s.retake)) + "</p>";
      }
      h += '<p class="ex-sch-go mt-4 border-t border-slate-200 pt-3">' +
        (state === "retake" ? "Kerjakan ulang" : s.status === "not_started" ? "Lihat detail dan mulai" : "Lanjutkan ujian") + icon("right", "size-4") + "</p>";
    } else {
      var note = {
        waiting: "Ujian belum dibuka pengawas. Halaman ini diperbarui otomatis.",
        other: "Sedang dibuka untuk <strong>" + esc(s.open_session) + "</strong>. Tunggu " + esc(s.session_name || "sesimu") + " dibuka. Halaman ini diperbarui otomatis.",
        blocked: "Ujian ini diblokir. Hubungi pengawas ruang.",
        locked: esc(s.locked_by || ""),
      }[state];
      if (note) h += '<p class="mt-4 border-t border-slate-200 pt-3 text-sm text-slate-600">' + note + "</p>";
    }
    return h + "</div></" + tag + ">";
  }

  // showScheduleDetail adalah halaman detail satu jadwal: rincian ujian,
  // isian token (bila wajib dan belum mulai), dan tombol mulai/lanjutkan.
  function showScheduleDetail(s) {
    stopLoops();
    dropNav();
    S.tab = "detail";
    var retake = scheduleState(s) === "retake";
    var fresh = s.status === "not_started" || retake;
    var needToken = s.use_token && fresh && !retake;
    var rows = [
      ["Sesimu", s.session_name || "-"],
      ["Ruang", s.room_name || "-"],
      ["Jam mulai", s.start_time ? s.start_time.replace(":", ".") : "-"],
      ["Durasi", s.duration_min + " menit"],
    ];
    if (s.min_submit_min > 0) rows.push(["Bisa dikumpulkan", "setelah " + s.min_submit_min + " menit"]);
    if (s.part_count > 1) rows.push(["Jumlah part", String(s.part_count)]);
    if (retake && s.retake) {
      rows.push(["Nilai sebelumnya", s.retake.score != null ? fmtScore(s.retake.score) : "-"]);
      rows.push(["KKM", fmtScore(s.retake.kkm)]);
      rows.push(["Percobaan berikutnya", triesText({ try_no: (s.retake.try_no || 1) + 1, max_retakes: s.retake.max_retakes })]);
    }
    rows.push(["Token", needToken ? "Wajib, diumumkan pengawas" : retake ? "Tidak perlu (mengulang)" : (s.use_token ? "Tidak perlu lagi (sudah mulai)" : "Tidak perlu")]);
    var notes = [retake ? "Waktu " + s.duration_min + " menit dimulai lagi setelah kamu menekan Kerjakan ulang." : fresh ? "Waktu mulai berjalan setelah kamu menekan Mulai ujian." : "Waktu tetap berjalan sejak kamu pertama kali mulai."];
    if (retake) notes.push("Urutan soal dan pilihan jawaban diacak ulang. Nilai akhir adalah nilai tertinggi dari semua percobaan.");
    notes.push("Jawaban tersimpan otomatis setiap kali kamu memilih atau mengetik.");
    if (S.config.fullscreen) notes.push("Ujian dikerjakan dalam layar penuh. Keluar dari layar penuh dicatat sebagai keluar halaman.");
    notes.push("Membuka aplikasi lain, panel notifikasi, atau jendela lain dicatat sebagai keluar halaman.");
    var label = retake ? "Kerjakan ulang" : fresh ? "Mulai ujian" : "Lanjutkan ujian";

    root.innerHTML = topbar() + '<main class="mx-auto max-w-3xl px-4 py-6 sm:py-8">' +
      '<button type="button" data-act="back" class="btn btn-secondary btn-sm">' + icon("left", "size-4") + "Kembali ke jadwal</button>" +
      '<article class="card mt-4" aria-labelledby="det-title">' +
      '<div class="flex flex-wrap items-start justify-between gap-3 border-b border-slate-200 p-5 sm:p-6"><div class="min-w-0">' +
      '<p class="text-sm font-semibold text-slate-600">' + esc(s.event_name) + "</p>" +
      '<h1 id="det-title" class="text-2xl leading-tight font-extrabold text-slate-900">' + esc(s.name) + "</h1></div>" +
      scheduleBadge(s) + "</div>" +
      '<dl class="ex-det grid grid-cols-1 gap-x-6 gap-y-3 p-5 sm:grid-cols-2 sm:p-6">' +
      rows.map(function (r) { return "<div><dt>" + esc(r[0]) + "</dt><dd>" + esc(r[1]) + "</dd></div>"; }).join("") + "</dl>" +
      '<ul class="ex-det-notes mx-5 mb-5 sm:mx-6 sm:mb-6">' + notes.map(function (n) { return "<li>" + esc(n) + "</li>"; }).join("") + "</ul>" +
      '<form data-form="start" class="flex flex-wrap items-end gap-3 border-t border-slate-200 p-5 sm:p-6" novalidate>' +
      (needToken
        ? '<div class="min-w-0 flex-1 basis-56"><label for="det-token" class="label">Token dari pengawas</label>' +
          '<input id="det-token" name="token" required autofocus autocomplete="off" autocapitalize="characters" spellcheck="false" class="field w-full font-mono tracking-widest uppercase placeholder:font-sans placeholder:tracking-normal placeholder:normal-case" placeholder="Ketik token"></div>'
        : "") +
      '<button type="submit" class="btn btn-primary grow sm:grow-0">' + label + "</button>" +
      '<p data-role="err" class="w-full text-sm font-semibold text-red-700" aria-live="polite"></p></form>' +
      "</article></main>";
    window.scrollTo(0, 0);
    root.onchange = null;
    root.onkeydown = null;
    root.onclick = function (e) {
      if (e.target.closest("[data-act=logout]")) { logout(); return; }
      if (e.target.closest("[data-act=back]")) {
        // Detail dibuka dari daftar: mundur di riwayat (popstate merender daftar).
        if (history.state && history.state.sch === s.id) history.back();
        else showSchedules(null, "jadwal");
      }
    };
    var f = root.querySelector("[data-form=start]");
    // autofocus tidak berlaku untuk elemen yang disisipkan lewat innerHTML.
    if (f.token) f.token.focus(); else f.querySelector("button[type=submit]").focus();
    f.addEventListener("submit", function (e) {
      e.preventDefault();
      var tok = f.token ? f.token.value.trim().toUpperCase() : "";
      var btn = f.querySelector("button");
      var err = f.querySelector("[data-role=err]");
      if (f.token && !tok) {
        err.textContent = "Isi token ujian dulu. Token diumumkan pengawas di ruang ujian.";
        f.token.setAttribute("aria-invalid", "true");
        f.token.focus();
        return;
      }
      if (f.token) f.token.removeAttribute("aria-invalid");
      btn.disabled = true; btn.textContent = "Memproses..."; err.textContent = "";
      if (retake) {
        startRetake(s).then(function (r) {
          if (r.ok || r._status === 401) return;
          btn.disabled = false; btn.textContent = label;
          err.textContent = r.error || "Gagal memulai ulang";
        });
        return;
      }
      if (S.config.fullscreen) enterFullscreen();
      api("POST", "/mulai", { schedule_id: s.id, token: tok }).then(function (r) {
        btn.disabled = false; btn.textContent = label;
        if (!r.ok && r.code === "ALREADY_SUBMITTED") { showSchedules({ text: r.error, kind: "ok" }); return; }
        if (!r.ok) { err.textContent = r.error || "Gagal memulai ujian"; return; }
        S.schedule = s;
        sessionStorage.setItem("nalar_sch", JSON.stringify(s));
        startExam();
      });
    });
  }

  // Alamat #jadwal-ID menandai halaman detail, supaya tombol Back di browser
  // atau Android kembali ke daftar dan tautan langsung membuka detailnya.
  function hashSchedule() {
    var m = /^#jadwal-(.+)$/.exec(location.hash || "");
    return m ? decodeURIComponent(m[1]) : "";
  }

  function clearHash() {
    if (location.hash && history.replaceState) history.replaceState(null, "", location.pathname + location.search);
  }

  function openSchedule(id) {
    return (S.list || []).filter(function (x) {
      var st = scheduleState(x);
      return x.id === id && (st === "ready" || st === "resume" || st === "retake");
    })[0] || null;
  }

  window.addEventListener("popstate", function () {
    var id = hashSchedule();
    if (S.tab === "detail" && !id) { showSchedules(null, "jadwal"); return; }
    if (S.tab === "jadwal" && id) {
      var sch = openSchedule(id);
      if (sch) showScheduleDetail(sch);
    }
  });

  // showSchedules(msg, tab, openId): openId membuka detail jadwal itu setelah
  // daftar dimuat (dari #jadwal-ID saat halaman dibuka).
  function showSchedules(msg, tab, openId) {
    stopLoops();
    dropNav();
    if (!openId) clearHash();
    root.onkeydown = null;
    tab = tab === "hasil" ? "hasil" : "jadwal";
    S.tab = tab;
    root.innerHTML = topbar() + '<main class="mx-auto max-w-3xl px-4 py-6 sm:py-8">' + tabsHtml(tab) +
      '<div id="ex-tabbody" class="mt-5" role="tabpanel" aria-labelledby="ex-tab-' + tab + '" aria-busy="true">' +
      loadingBox(tab === "hasil" ? "Memuat hasil ujian..." : "Memuat jadwal ujian...") + "</div></main>";
    root.onchange = null;
    root.onclick = function (e) {
      if (e.target.closest("[data-act=logout]")) { logout(); return; }
      if (e.target.closest("[data-act=retry]")) { showSchedules(null, S.tab); return; }
      var o = e.target.closest("[data-open-sch]");
      if (o) {
        e.preventDefault();
        var sch = (S.list || []).filter(function (x) { return x.id === o.getAttribute("data-open-sch"); })[0];
        if (sch) {
          if (history.pushState) history.pushState({ sch: sch.id }, "", "#jadwal-" + sch.id);
          showScheduleDetail(sch);
        }
        return;
      }
      var t = e.target.closest("[data-tab]");
      if (t && t.getAttribute("data-tab") !== S.tab) showSchedules(null, t.getAttribute("data-tab"));
    };
    root.onkeydown = function (e) {
      var t = e.target.closest && e.target.closest("[role=tab]");
      if (!t || (e.key !== "ArrowRight" && e.key !== "ArrowLeft")) return;
      e.preventDefault();
      showSchedules(null, S.tab === "jadwal" ? "hasil" : "jadwal");
      var n = document.getElementById("ex-tab-" + S.tab);
      if (n) n.focus();
    };
    if (tab === "hasil") { loadResults(); return; }
    api("GET", "/jadwal").then(function (r) {
      if (r._status === 401) { showLogin(); return; }
      var main = document.getElementById("ex-tabbody");
      if (!main || S.tab !== "jadwal") return;
      main.setAttribute("aria-busy", "false");
      if (!r.ok) { main.innerHTML = errorBox(r.error || "Gagal memuat jadwal"); return; }
      // Jadwal yang sudah selesai tidak ditampilkan di sini; lihat tab "Hasil ujian".
      // Kecuali yang harus diulang sekarang: tampil paling atas.
      var list = (r.schedules || []).filter(function (s) { return s.retake_open || (s.status !== "submitted" && s.status !== "graded"); });
      list.sort(function (a, b) { return (b.retake_open ? 1 : 0) - (a.retake_open ? 1 : 0); });
      // Masih harus mengulang: daftar hanya berisi jadwal yang diulang (dan
      // ujian yang sudah berjalan); jadwal lain dan tab Hasil ujian disembunyikan
      // sampai nilai mencapai KKM atau kesempatan habis.
      var mustRetake = list.filter(function (s) { return s.retake_open; });
      if (mustRetake.length) list = list.filter(function (s) { return scheduleState(s) !== "locked"; });
      var tabs = root.querySelector(".ex-tabs");
      if (tabs) tabs.hidden = mustRetake.length > 0;
      S.list = list;
      var today = root.querySelector("[data-role=today]");
      if (today && r.server_time) today.textContent = fmtLongDate(new Date(r.server_time));
      var html = "";
      if (msg) html += '<div class="mb-4">' + alertBox(msg.text, msg.kind) + "</div>";
      if (mustRetake.length) {
        html += '<div class="mb-4">' + alertBox("Nilai " + mustRetake[0].name + " belum mencapai KKM. Kerjakan ulang dulu. Jadwal lain dan hasil ujian terbuka lagi setelah nilaimu mencapai KKM atau kesempatan mengulang habis.", "warn") + '</div><div class="grid gap-3">';
        list.forEach(function (s) { html += scheduleCard(s); });
        html += "</div>";
      } else if (!list.length) {
        html += '<div class="card p-6 sm:p-8"><h2 class="text-base font-extrabold text-slate-900">Tidak ada ujian yang perlu dikerjakan hari ini</h2>' +
          '<p class="mt-1 text-sm text-slate-600">Ujian yang sudah dikumpulkan ada di tab Hasil ujian.</p>' +
          '<button type="button" data-tab="hasil" class="btn btn-secondary btn-sm mt-4">Buka hasil ujian</button></div>';
      } else {
        html += '<p class="mb-3 text-sm text-slate-600">Ujian bisa dimulai setelah pengawas membuka sesimu. Pilih ujian yang terbuka untuk melihat detail dan memasukkan token.</p><div class="grid gap-3">';
        list.forEach(function (s) { html += scheduleCard(s); });
        html += "</div>";
      }
      main.innerHTML = html;
      if (openId) {
        var target = openSchedule(openId);
        if (target) { showScheduleDetail(target); return; }
        clearHash();
      }
      // Sesi dibuka pengawas kapan saja; selama ada jadwal yang menunggu,
      // daftar disegarkan tiap 30 detik.
      // Saat harus mengulang, daftar juga disegarkan: pengawas bisa menjeda atau
      // menghentikan ulang otomatis, dan jadwal lain terbuka lagi.
      var waiting = mustRetake.length > 0 || list.some(function (s) { var st = scheduleState(s); return st === "waiting" || st === "other" || st === "locked"; });
      if (waiting) {
        S.refresh = setTimeout(function () { if (S.tab === "jadwal" && document.getElementById("ex-tabbody")) showSchedules(null, "jadwal"); }, 30000);
      }
    });
  }

  function loadResults() {
    api("GET", "/hasil").then(function (r) {
      if (r._status === 401) { showLogin(); return; }
      var box = document.getElementById("ex-tabbody");
      if (!box || S.tab !== "hasil") return;
      box.setAttribute("aria-busy", "false");
      if (!r.ok) { box.innerHTML = errorBox(r.error || "Gagal memuat hasil ujian"); return; }
      var list = r.results || [];
      if (!list.length) {
        box.innerHTML = '<div class="card p-6 sm:p-8"><h2 class="text-base font-extrabold text-slate-900">Belum ada ujian yang dikumpulkan</h2>' +
          '<p class="mt-1 text-sm text-slate-600">Setelah kamu menekan Selesai di akhir ujian, hasilnya muncul di sini.</p></div>';
        return;
      }
      // Kelompokkan per tanggal selesai; API sudah mengurutkan terbaru dulu.
      var groups = [], byDay = {};
      list.forEach(function (x) {
        var d = new Date(x.submitted_at || x.started_at);
        var key = isNaN(d) ? "-" : d.toDateString();
        if (!byDay[key]) { byDay[key] = { label: isNaN(d) ? "Tanpa tanggal" : fmtLongDate(d), items: [] }; groups.push(byDay[key]); }
        byDay[key].items.push(x);
      });
      var html = "";
      groups.forEach(function (g, gi) {
        var gid = "res-day-" + gi;
        html += '<section class="' + (gi ? "mt-6" : "") + '" aria-labelledby="' + gid + '">' +
          '<h2 id="' + gid + '" class="mb-2 text-sm font-bold text-slate-700">' + esc(g.label) + "</h2>" +
          '<ul class="card divide-y divide-slate-200 overflow-hidden">';
        g.items.forEach(function (x) { html += resultRow(x); });
        html += "</ul></section>";
      });
      box.innerHTML = html;
    });
  }

  function resultRow(x) {
    var hasScore = x.show_result && x.score != null;
    var used = x.started_at && x.submitted_at ? Math.max(1, Math.round((Date.parse(x.submitted_at) - Date.parse(x.started_at)) / 60000)) : 0;
    var when = x.submitted_at ? "Dikumpulkan " + hhmm(x.submitted_at) : "Belum dikumpulkan";
    var spent = used && used <= x.duration_min ? " \u00b7 dikerjakan " + used + " menit" : "";
    // Kolom kanan hanya untuk angka nilai; status tanpa nilai cukup satu baris kecil.
    var score = hasScore
      ? '<div class="shrink-0 text-right"><p class="ex-score tabular-nums">' + esc(String(Math.round(x.score * 100) / 100).replace(".", ",")) + '</p><p class="mt-1 text-xs font-semibold text-slate-600">Nilai</p></div>'
      : "";
    var note = hasScore ? "" : '<p class="mt-1 text-xs font-semibold text-slate-600">' + (x.show_result ? "Menunggu penilaian" : "Nilai tidak ditampilkan") + "</p>";
    return '<li class="flex items-center gap-4 px-4 py-4 sm:px-5">' +
      '<div class="min-w-0 flex-1"><p class="text-sm font-semibold text-slate-600">' + esc(x.event_name) + "</p>" +
      '<h3 class="text-base leading-snug font-extrabold text-slate-900 sm:text-lg">' + esc(x.name) + "</h3>" +
      '<p class="mt-0.5 text-sm text-slate-600 tabular-nums">' + esc(when + spent) + "</p>" + note + "</div>" +
      score + "</li>";
  }

  function hhmm(iso) {
    var d = new Date(iso);
    if (isNaN(d)) return "";
    return String(d.getHours()).padStart(2, "0") + ":" + String(d.getMinutes()).padStart(2, "0");
  }

  // Ujian
  // loadFail menampilkan galat muat ujian dengan tombol muat ulang. Soal tidak
  // ditampilkan supaya jawaban kosong tidak menimpa jawaban di server.
  function loadFail(text) {
    dropNav();
    root.innerHTML = topbar() + '<main class="mx-auto max-w-3xl px-4 py-8">' + errorBox(text) + "</main>";
    root.onchange = null;
    root.onkeydown = null;
    root.onclick = function (e) {
      if (e.target.closest("[data-act=logout]")) { logout(); return; }
      if (e.target.closest("[data-act=retry]")) startExam();
    };
  }

  function startExam() {
    dropNav();
    S.tab = "exam";
    clearHash();
    root.innerHTML = topbar() + '<main class="mx-auto max-w-3xl px-4 py-8">' + loadingBox("Memuat soal...") + "</main>";
    if (!S.schedule) {
      try { S.schedule = JSON.parse(sessionStorage.getItem("nalar_sch") || "null"); } catch (e) { S.schedule = null; }
    }
    Promise.all([api("GET", "/status"), api("GET", "/soal"), api("GET", "/jawaban")]).then(function (rs) {
      var st = rs[0], pk = rs[1], ans = rs[2];
      if (st._status === 401 || pk._status === 401 || ans._status === 401) { showLogin(); return; }
      if (!st.ok) {
        if (st._status === 0 || st._status >= 500) loadFail(st.error || "Gagal memuat status ujian.");
        else showSchedules({ text: st.error || "Gagal memuat status", kind: "err" });
        return;
      }
      S.attemptId = st.attempt_id || "";
      S.tryNo = st.try_no || pk.try_no || 1;
      if (st.status === "submitted" || st.status === "graded") { showFinished(st); return; }
      if (!ACTIVE[st.status]) { showSchedules({ text: "Ujian ini belum dimulai. Pilih ujian dari daftar jadwal.", kind: "warn" }); return; }
      if (!pk.ok) { loadFail(pk.error || "Soal gagal dimuat."); return; }
      if (!ans.ok) { loadFail("Jawaban yang sudah tersimpan belum bisa dimuat. Muat ulang dulu sebelum mengerjakan."); return; }
      S.parts = pk.parts || [];
      S.answers = {};
      (ans.answers || []).forEach(function (a) {
        S.answers[a.question_id] = { answer: a.answer || null, doubtful: !!a.doubtful, version: a.version };
      });
      S.blurCount = st.blur_count || 0;
      S.idx = 0;
      S.submitOpenAt = 0;
      S.finishing = false;
      S.submitting = false;
      mergeQueue();
      applyStatus(st, true);
      S.tick = setInterval(tick, 1000);
      S.poll = setInterval(pollStatus, 15000);
      flushQueue();
      checkFullscreen();
    });
  }

  // Antrean offline. Jawaban yang belum terkonfirmasi server disimpan di localStorage per attempt,
  // lalu dikirim ulang saat koneksi kembali.
  // Percobaan ulang memakai antrean sendiri, jadi jawaban percobaan lama yang
  // tertahan di perangkat tidak ikut terkirim.
  function qKey() { return "nalar_q_" + S.attemptId + (S.tryNo > 1 ? "_" + S.tryNo : ""); }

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

  // Kode balasan yang membuat jawaban tidak mungkin diterima walau dikirim ulang.
  var FINAL_CODES = { BAD_ANSWER: 1, WRONG_PART: 1, TOO_LARGE: 1 };

  // saveResult memproses balasan simpan jawaban untuk item antrean `it`:
  //   "ok"    diterima server
  //   "stale" server sudah punya versi yang lebih baru (disinkronkan ulang)
  //   "net"   tidak ada koneksi; tetap di antrean
  //   "hold"  status ujian tidak menerima jawaban (jeda, blokir, sesi habis);
  //           tetap di antrean sampai status jelas
  //   "final" ditolak permanen; dibuang dari antrean
  //   "retry" galat server lain; tetap di antrean dan dicoba lagi
  function saveResult(it, r) {
    var qid = it.question_id;
    if (r._status === 0) { setOffline(true); return "net"; }
    if (S.offline) setOffline(false);
    if (r.code === "STALE" || (r.ok && r.stale)) {
      dequeue(qid, it.version);
      resyncAnswer(qid, it.version);
      return "stale";
    }
    if (r.ok) { dequeue(qid, it.version); return "ok"; }
    if (r.code === "STALE_TRY") {
      // Jawaban percobaan sebelumnya, atau percobaan sudah berganti di
      // perangkat lain: buang, lalu status memuat ulang soal bila perlu.
      dequeue(qid, it.version);
      pollStatus();
      return "final";
    }
    if (FINAL_CODES[r.code]) { dequeue(qid, it.version); return "final"; }
    if (r.code === "INVALID_STATE" || r._status === 401) {
      // Ujian yang sudah dikumpulkan membersihkan antrean di showFinished;
      // jeda atau blokir mengirim ulang antrean setelah kembali berjalan.
      pollStatus();
      return "hold";
    }
    return "retry";
  }

  // resyncAnswer mengambil salinan server untuk satu soal setelah kiriman
  // ditolak sebagai basi, supaya layar tidak menampilkan jawaban yang tidak
  // tersimpan.
  function resyncAnswer(qid, v) {
    var mine = S.answers[qid];
    if (mine && mine.version > v) return; // kiriman yang lebih baru sudah berangkat
    api("GET", "/jawaban").then(function (r) {
      var cur = S.answers[qid];
      if (cur && cur.version > v) return;
      if (!r.ok) {
        if (cur) cur.dirty = true;
        saveStatus("Jawaban terakhir belum tersimpan. Pilih atau ketik jawabanmu lagi.", true);
        return;
      }
      var srv = (r.answers || []).filter(function (a) { return a.question_id === qid; })[0];
      if (!srv) {
        if (cur) cur.dirty = true;
        saveStatus("Jawaban terakhir belum tersimpan. Pilih atau ketik jawabanmu lagi.", true);
        return;
      }
      // Kiriman ganda dengan versi yang sama: jawaban ini memang sudah tersimpan.
      if (srv.version === v) { saveStatus("Jawaban tersimpan"); return; }
      if (cur && cur.dirty) {
        // Siswa sudah mengubah lagi; kiriman berikutnya memakai versi di atas server.
        cur.version = Math.max(cur.version || 0, srv.version || 0);
        return;
      }
      S.answers[qid] = { answer: srv.answer || null, doubtful: !!srv.doubtful, version: srv.version };
      dequeue(qid, srv.version);
      var part = curPart();
      var no = 0;
      if (part && part.questions) part.questions.forEach(function (q, i) { if (q.id === qid) no = i + 1; });
      var shown = part && part.questions && part.questions[S.idx];
      if (S.status === "in_progress" && shown && shown.id === qid && document.getElementById("ex-q")) renderQuestion();
      else renderNav();
      saveStatus((no ? "Jawaban soal " + no : "Satu jawaban") + " diganti dengan versi yang lebih baru dari server. Periksa lagi jawabanmu.", true);
    });
  }

  // flushQueue mengirim ulang antrean. Item hanya dibuang bila diterima atau
  // ditolak dengan kode final. Mengembalikan promise pengiriman yang sedang
  // berjalan supaya pemanggil (selesai, logout) menunggu hasil yang sama.
  function flushQueue() {
    if (S.flushing) return S.flushing;
    var q = readQueue(), ids = Object.keys(q);
    if (!ids.length) {
      if (S.offline && navigator.onLine !== false) setOffline(false);
      return Promise.resolve();
    }
    // Saat jeda/blokir/transisi server menolak semua jawaban; tunggu status berjalan lagi.
    if (S.status !== "in_progress") return Promise.resolve();
    var net = false;
    var chain = Promise.resolve(true);
    ids.forEach(function (qid) {
      chain = chain.then(function (cont) {
        if (!cont) return false;
        var it = q[qid];
        return api("POST", "/jawab", it).then(function (r) {
          var res = saveResult(it, r);
          if (res === "net") { net = true; return false; }
          return res !== "hold";
        });
      });
    });
    S.flushing = chain.then(function () {
      S.flushing = null;
      var left = Object.keys(readQueue()).length;
      if (net) setOffline(true);
      else if (!left) saveStatus("Semua jawaban tersimpan di server");
      else saveStatus(left + " jawaban belum diterima server. Dikirim ulang otomatis.", true);
    });
    return S.flushing;
  }

  function setOffline(off) {
    S.offline = off;
    var el = document.getElementById("ex-net");
    if (!el) return;
    var n = Object.keys(readQueue()).length;
    var key = off ? "off" + n : "";
    if (el.dataset.k === key) return;
    el.dataset.k = key;
    el.hidden = !off;
    // Di HP cukup keadaan dan jumlahnya; penjelasan tampil di layar lebar.
    el.innerHTML = off ? '<div class="ex-net-in">' + icon("offline", "ex-net-ic") + "<p><b>Offline</b> &middot; " +
      (n ? n + " jawaban belum terkirim" : "jawaban tetap tersimpan di perangkat") +
      '<span class="hidden sm:inline">. Tetap kerjakan, jawaban dikirim otomatis saat koneksi kembali.</span></p></div>' : "";
  }

  window.addEventListener("online", function () { if (S.tick) flushQueue(); });
  window.addEventListener("offline", function () { if (S.tick) setOffline(true); });

  // Layar penuh wajib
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
    if (!fsRequired() || isFullscreen()) { S.fsKbd = false; if (ov) ov.remove(); return; }
    // Keluar layar penuh karena keyboard: ajakan masuk lagi menunggu sampai
    // siswa selesai mengetik, supaya kotak isian tidak tertutup.
    if (S.fsKbd && isEditable(document.activeElement)) return;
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
      // Sebagian browser HP keluar dari layar penuh saat keyboard muncul.
      if (keyboardMoment() && document.visibilityState === "visible") S.fsKbd = true;
      else onLeave("layar_penuh");
    }
    checkFullscreen();
  }
  document.addEventListener("fullscreenchange", onFsChange);
  document.addEventListener("webkitfullscreenchange", onFsChange);

  function applyStatus(st, first) {
    if (st.server_time) {
      var srvT = Date.parse(st.server_time);
      if (!isNaN(srvT)) S.skew = srvT - Date.now();
    }
    // Server lama tidak mengirim submit_open_at: biarkan server yang menolak (MIN_TIME).
    if ("submit_open_at" in st) S.submitOpenAt = (st.submit_open_at && Date.parse(st.submit_open_at)) || 0;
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
    if (!ACTIVE[st.status]) { leaveExam(st.status); return; }
    // Percobaan ulang dimulai dari perangkat lain: muat soal percobaan baru.
    if (!first && st.try_no && st.try_no !== S.tryNo) { stopLoops(); startExam(); return; }
    if (first || prevStatus !== S.status || prevPart !== S.part) {
      if (prevPart !== S.part) S.idx = 0;
      renderExam();
    }
    // Jawaban yang tertahan selama jeda atau blokir dikirim setelah ujian berjalan lagi.
    if (!first && prevStatus !== "in_progress" && S.status === "in_progress") flushQueue();
    checkFullscreen();
  }

  // leaveExam keluar dari layar ujian karena attempt tidak aktif lagi,
  // misalnya direset pengawas. Antrean attempt ini dibuang supaya tidak
  // terkirim ke pengerjaan yang baru.
  function leaveExam(status) {
    stopLoops();
    writeQueue({});
    clearPlays();
    var fs = document.getElementById("ex-fs");
    if (fs) fs.remove();
    sessionStorage.removeItem("nalar_sch");
    S.schedule = null;
    showSchedules({
      text: status === "not_started" ? "Ujianmu direset pengawas. Mulai lagi dari daftar jadwal." : "Ujian ini tidak aktif lagi. Pilih ujian dari daftar jadwal.",
      kind: "warn",
    });
  }

  function pollStatus() {
    api("GET", "/status").then(function (st) {
      if (!S.tick) return; // sudah keluar dari layar ujian
      if (st._status === 401) { stopLoops(); showLogin("Login kamu sudah berakhir. Masuk lagi untuk melanjutkan."); return; }
      if (st._status === 0) { setOffline(true); return; }
      if (S.offline) setOffline(false);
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
    updateSubmitLock();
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
      el.parentNode.classList.toggle("is-low", left <= 300);
    }
    if (left <= 0 && !S.finishing && S.status !== "submitted" && S.status !== "paused" && Date.now() >= (S.finishRetryAt || 0)) {
      S.finishing = true;
      // Antrean offline ikut dikirim sebelum ujian ditutup; sisanya dilaporkan di layar selesai.
      flushAll().then(flushQueue).then(function () { return api("POST", "/selesai", { auto: true }); }).then(function (r) {
        S.finishing = false;
        if (r.ok) { stopLoops(); showFinished(r); return; }
        S.finishRetryAt = Date.now() + 5000;
        pollStatus();
      });
    }
  }

  // submitWait adalah sisa ms sampai ujian boleh dikumpulkan (0 = sudah boleh
  // atau tidak diketahui). Hanya berlaku di part terakhir (/selesai).
  function submitWait() {
    if (!S.submitOpenAt || !isLastPart()) return 0;
    return Math.max(0, S.submitOpenAt - serverNow());
  }

  function submitLockText(long) {
    var d = new Date(S.submitOpenAt);
    var at = String(d.getHours()).padStart(2, "0") + "." + String(d.getMinutes()).padStart(2, "0");
    if (!long) return "Bisa dikumpulkan pukul " + at;
    var min = (S.schedule && S.schedule.min_submit_min) || 0;
    var left = Math.max(1, Math.ceil(submitWait() / 60000));
    return "Ujian baru bisa dikumpulkan pukul " + at + (min ? ", setelah " + min + " menit pengerjaan" : "") + ". Sisa " + left + " menit lagi.";
  }

  // updateSubmitLock meredupkan tombol Selesai sampai waktu minimal tercapai.
  // Tombol tetap bisa diklik agar dialog menjelaskan alasannya.
  function updateSubmitLock() {
    var locked = submitWait() > 0;
    document.querySelectorAll("[data-act=finish],[data-act=finish-nav]").forEach(function (b) {
      b.classList.toggle("ex-locked", locked);
      if (locked) b.setAttribute("aria-disabled", "true"); else b.removeAttribute("aria-disabled");
    });
    var note = locked ? submitLockText(false) : "";
    document.querySelectorAll("[data-role=lock-note]").forEach(function (n) {
      if (n.textContent !== note) n.textContent = note;
      n.hidden = !locked;
    });
  }

  function curPart() {
    return S.parts.filter(function (p) { return p.index === S.part; })[0] || S.parts[S.part] || null;
  }

  function isLastPart() { return S.part >= S.parts.length - 1; }

  function renderExam() {
    var part = curPart();
    var timer = '<div class="ex-timer" role="timer" aria-label="Sisa waktu">' + icon("clock", "size-4") + '<span id="ex-timer">--:--</span></div>';
    var body;
    if (S.status === "transition") {
      body = transitionView();
    } else if (S.status === "paused") {
      body = lockView("Ujian dijeda", "Pengawas sedang menjeda ujian. Waktu tidak berjalan selama jeda. Tunggu hingga ujian dilanjutkan.");
    } else if (S.status === "blocked") {
      body = lockView("Ujian diblokir", "Kamu terlalu sering meninggalkan halaman ujian. Minta pengawas membuka blokir.");
    } else if (!part || !part.questions || !part.questions.length) {
      body = '<div class="card p-8 text-center text-sm text-slate-500">Tidak ada soal pada part ini.</div>' + finishBar();
    } else {
      body = examLayout(part);
    }
    dropNav();
    root.innerHTML = topbar(timer, '<div id="ex-net" class="ex-net" role="status" hidden></div>') + '<div id="ex-banner"></div><main class="mx-auto max-w-3xl px-4 py-5 sm:py-8">' + body + "</main>";
    mountNav();
    bindExam();
    tick();
    renderBannerFromStore();
    setOffline(S.offline);
    if (S.status === "in_progress" && part && part.questions && part.questions.length) renderQuestion();
  }

  function finishBar() {
    return '<div class="mt-4 flex flex-col items-end gap-1"><button type="button" data-act="finish" class="btn btn-primary">' + (isLastPart() ? "Selesai ujian" : "Selesai part") + "</button>" +
      '<p data-role="lock-note" class="text-xs font-semibold text-slate-600" hidden></p></div>';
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

  // Ukuran font soal
  var FONT_STEPS = [0.875, 1, 1.125, 1.25, 1.375, 1.5];
  var FONT_KEY = "nalar_font_scale";

  function fontIdx() {
    var v = parseFloat(localStorage.getItem(FONT_KEY));
    var i = FONT_STEPS.indexOf(v);
    return i < 0 ? 1 : i;
  }

  function applyFont() {
    var el = document.getElementById("ex-q");
    if (el) el.style.fontSize = FONT_STEPS[fontIdx()] + "em";
    var minus = root.querySelector("[data-act=font-minus]");
    var plus = root.querySelector("[data-act=font-plus]");
    var i = fontIdx();
    if (minus) minus.disabled = i <= 0;
    if (plus) plus.disabled = i >= FONT_STEPS.length - 1;
  }

  function setFont(d) {
    var i = Math.max(0, Math.min(FONT_STEPS.length - 1, fontIdx() + d));
    localStorage.setItem(FONT_KEY, String(FONT_STEPS[i]));
    applyFont();
  }

  function fontBtns() {
    return '<div class="flex items-center gap-1 rounded-xl border border-slate-200 bg-slate-50 p-1">' +
      '<button type="button" data-act="font-minus" class="flex size-8 items-center justify-center rounded-lg text-sm font-bold text-slate-700 hover:bg-white disabled:opacity-40" aria-label="Perkecil huruf" title="Perkecil huruf">A&minus;</button>' +
      '<button type="button" data-act="font-plus" class="flex size-8 items-center justify-center rounded-lg text-base font-bold text-slate-700 hover:bg-white disabled:opacity-40" aria-label="Perbesar huruf" title="Perbesar huruf">A+</button></div>';
  }

  // Modal nomor soal
  function navModal() {
    return '<div id="ex-navmodal" class="modal ex-navwrap hidden" role="dialog" aria-modal="true" aria-labelledby="ex-navtitle">' +
      '<div class="ex-navcard card">' +
      '<div class="flex items-start justify-between gap-3">' +
      '<div><h2 id="ex-navtitle" class="text-lg font-extrabold text-slate-900">Nomor soal</h2>' +
      '<p id="ex-navsum" class="mt-0.5 text-sm text-slate-600"></p></div>' +
      '<button type="button" data-act="nav-close" class="ex-navclose" aria-label="Tutup">' + icon("x", "size-5") + "</button></div>" +
      '<div id="ex-nav" class="ex-nav mt-4"></div>' +
      '<ul class="ex-navlegend">' +
      '<li><i class="ex-nb is-done" aria-hidden="true"></i>Sudah dijawab</li>' +
      '<li><i class="ex-nb is-doubt" aria-hidden="true"></i>Ragu-ragu</li>' +
      '<li><i class="ex-nb" aria-hidden="true"></i>Belum dijawab</li></ul>' +
      '<button type="button" data-act="finish" class="btn btn-success mt-5 w-full">' + icon("check", "size-4") + (isLastPart() ? "Selesai ujian" : "Selesai part") + "</button>" +
      '<p data-role="lock-note" class="mt-2 text-center text-xs font-semibold text-slate-600" hidden></p></div></div>';
  }

  function openNav() {
    var m = document.getElementById("ex-navmodal");
    if (!m) return;
    renderNav();
    S.navReturn = document.activeElement;
    m.classList.remove("hidden");
    var b = m.querySelector(".ex-nb.is-current") || m.querySelector("[data-act=nav-close]");
    if (b) b.focus();
  }

  function closeNav() {
    var m = document.getElementById("ex-navmodal");
    if (!m || m.classList.contains("hidden")) return;
    m.classList.add("hidden");
    var r = S.navReturn;
    S.navReturn = null;
    if (r && r.focus && document.body.contains(r)) r.focus();
  }

  function navOpen() {
    var m = document.getElementById("ex-navmodal");
    return !!m && !m.classList.contains("hidden");
  }

  // Modal nomor soal dipasang di body agar menutup seluruh layar.
  // Karena berada di luar #exam-app, klik di dalamnya ditangani listener sendiri.
  function mountNav() {
    var m = document.getElementById("ex-navmodal");
    if (!m) return;
    if (m.parentNode !== document.body) document.body.appendChild(m);
    m.onkeydown = function (e) {
      if (e.key !== "Tab") return;
      var f = m.querySelectorAll("button:not([disabled])");
      var first = f[0], last = f[f.length - 1];
      if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus(); }
      else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus(); }
    };
    m.onclick = function (e) {
      if (e.target === m) { closeNav(); return; }
      var t = e.target.closest("[data-act],[data-go]");
      if (!t) return;
      if (t.hasAttribute("data-go")) { closeNav(); go(+t.getAttribute("data-go")); return; }
      var act = t.getAttribute("data-act");
      if (act === "nav-close") closeNav();
      else if (act === "finish") finish();
    };
  }

  function examTitle(part) {
    var sch = S.schedule || {};
    var name = sch.name || (part && part.bank_name) || "Ujian";
    var sub = [];
    if (sch.event_name) sub.push(esc(sch.event_name));
    if (S.parts.length > 1) sub.push("Part " + (S.part + 1) + " dari " + S.parts.length + (part ? " &middot; " + esc(part.bank_name) : ""));
    return '<div class="min-w-0"><h1 class="truncate text-lg font-extrabold sm:text-xl">' + esc(name) + "</h1>" +
      (sub.length ? '<p class="truncate text-sm text-slate-500">' + sub.join(" &middot; ") + "</p>" : "") + "</div>";
  }

  function examLayout(part) {
    var n = part.questions.length;
    return '<div class="mb-4 flex flex-wrap items-end justify-between gap-x-4 gap-y-3">' + examTitle(part) +
      '<div class="flex items-center gap-2">' + fontBtns() +
      '<button type="button" data-act="nav-open" class="btn btn-secondary btn-sm">' + icon("grid", "size-4") + '<span class="hidden sm:inline">Nomor soal</span></button></div></div>' +
      '<div class="mb-4"><div class="flex items-center justify-between text-xs text-slate-600"><span id="ex-progress-text">0 dari ' + n + ' soal terjawab</span><span id="ex-progress-ragu"></span></div>' +
      '<div class="ex-progress mt-1.5" aria-hidden="true"><i id="ex-progress-bar"></i></div></div>' +
      '<section class="card min-w-0 p-0">' +
      '<div class="flex items-center justify-between gap-2 border-b border-slate-200 px-4 py-3 sm:px-6">' +
      '<p class="text-sm font-bold text-slate-900">Soal <span id="ex-no"></span> <span class="font-medium text-slate-500">dari ' + n + "</span></p>" +
      '<span id="ex-type" class="badge badge-off"></span></div>' +
      '<div id="ex-q" class="ex-q ex-noselect px-4 py-5 sm:px-6 sm:py-6"></div>' +
      '<div class="ex-navbar flex items-center justify-between gap-2 border-t border-slate-200 px-3 py-3 sm:px-6">' +
      '<button type="button" data-act="prev" class="btn btn-secondary btn-sm sm:btn" aria-label="Soal sebelumnya">' + icon("left", "size-4") + '<span class="hidden sm:inline">Sebelumnya</span></button>' +
      '<label class="ex-ragu"><input type="checkbox" data-act="ragu" class="chk"> Ragu-ragu</label>' +
      '<button type="button" data-act="next" class="btn btn-primary btn-sm sm:btn" aria-label="Soal berikutnya"><span class="hidden sm:inline">Berikutnya</span>' + icon("right", "size-4") + "</button></div>" +
      '<div class="flex flex-wrap items-center justify-between gap-x-3 gap-y-1 border-t border-slate-200 bg-slate-50 px-4 py-2 sm:px-6"><p id="ex-save" class="text-xs text-slate-500" role="status" aria-live="polite"></p>' +
      '<p data-role="lock-note" class="text-xs font-semibold text-slate-600" hidden></p></div></section>' +
      navModal();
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
    var done = 0, doubt = 0;
    nav.innerHTML = part.questions.map(function (q, i) {
      var s = S.answers[q.id];
      var cls = "ex-nb", st = "belum dijawab";
      if (s && s.doubtful) { cls += " is-doubt"; st = "ragu-ragu"; doubt++; if (answered(q)) done++; }
      else if (answered(q)) { cls += " is-done"; st = "sudah dijawab"; done++; }
      var cur = i === S.idx;
      if (cur) cls += " is-current";
      return '<button type="button" data-go="' + i + '" class="' + cls + '" aria-label="Soal ' + (i + 1) + ", " + st + (cur ? ", sedang dibuka" : "") + '"' + (cur ? ' aria-current="true"' : "") + ">" + (i + 1) + "</button>";
    }).join("");
    var sum = document.getElementById("ex-navsum");
    if (sum) sum.textContent = done + " dari " + part.questions.length + " terjawab" + (doubt ? " · " + doubt + " ragu-ragu" : "");
    updateNavBtn();
  }

  // Tombol "Nomor soal": putih (belum ada), merah (sedang dikerjakan), hijau (semua terjawab)
  function updateNavBtn() {
    var btn = document.querySelector("[data-act=nav-open]");
    var part = curPart();
    if (!btn || !part) return;
    var total = part.questions.length;
    var done = part.questions.filter(answered).length;
    var cls = "btn btn-sm";
    if (done === 0) cls += " btn-secondary";
    else if (done < total) cls += " btn-danger";
    else cls += " btn-success";
    btn.className = cls;
    var badge = btn.querySelector("[data-nav-count]");
    if (!badge) {
      badge = document.createElement("span");
      badge.setAttribute("data-nav-count", "");
      badge.className = "ml-0.5 rounded-md bg-black/10 px-1.5 py-0.5 text-[11px] font-extrabold leading-none";
      btn.appendChild(badge);
    }
    badge.textContent = done + "/" + total;
    btn.setAttribute("aria-label", "Nomor soal, " + done + " dari " + total + " terjawab");
    var ragu = part.questions.filter(function (q) { var s = S.answers[q.id]; return s && s.doubtful; }).length;
    var pt = document.getElementById("ex-progress-text");
    if (pt) pt.textContent = done + " dari " + total + " soal terjawab";
    var pr = document.getElementById("ex-progress-ragu");
    if (pr) pr.textContent = ragu ? ragu + " ragu-ragu" : "";
    var pb = document.getElementById("ex-progress-bar");
    if (pb) pb.style.width = (total ? Math.round(done / total * 100) : 0) + "%";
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

  // err: true untuk galat (merah), "warn" untuk jawaban yang aman di
  // perangkat tetapi belum sampai ke server (kuning).
  function saveStatus(t, err) {
    var el = document.getElementById("ex-save");
    if (!el) return;
    el.textContent = t;
    el.className = "text-xs " + (err === "warn" ? "font-semibold text-amber-800" : err ? "font-semibold text-red-700" : "text-slate-500");
  }

  function save(q, path) {
    var s = S.answers[q.id];
    if (!s) return Promise.resolve();
    clearTimeout(S.timers[q.id]);
    s.dirty = false;
    var v = Date.now();
    if (v <= (s.version || 0)) v = s.version + 1;
    s.version = v;
    var item = { question_id: q.id, part_index: S.part, answer: s.answer || {}, doubtful: !!s.doubtful, version: v, try_no: S.tryNo || 1 };
    enqueue(item);
    return api("POST", path || "/jawab", item).then(function (r) {
      var wasOffline = S.offline;
      var res = saveResult(item, r);
      if (res === "ok") {
        // Koneksi baru kembali: kirim juga antrean yang tertahan.
        if (wasOffline) flushQueue();
        saveStatus("Jawaban tersimpan " + new Date().toLocaleTimeString("id-ID", { hour: "2-digit", minute: "2-digit", second: "2-digit" }));
      } else if (res === "net") {
        saveStatus("Jawaban disimpan di perangkat, dikirim saat koneksi kembali.", "warn");
      } else if (res === "hold") {
        saveStatus("Jawaban belum diterima server. Jawaban disimpan di perangkat dan dikirim lagi setelah ujian berjalan.", "warn");
      } else if (res === "final") {
        saveStatus(r.error || "Jawaban ditolak server.", true);
      } else if (res === "retry") {
        saveStatus("Server belum menerima jawaban. Dikirim ulang otomatis.", true);
      }
      // "stale": pesan ditulis resyncAnswer setelah salinan server diambil.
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
      if (t.hasAttribute("data-go")) { closeNav(); go(+t.getAttribute("data-go")); return; }
      var act = t.getAttribute("data-act");
      if (act === "logout") { confirmBox("Keluar dari aplikasi?", "Jawaban yang sudah tersimpan tidak hilang. Login lagi untuk melanjutkan.", "Keluar", "btn-danger").then(function (ok) { if (ok) logout(); }); }
      else if (act === "prev") go(S.idx - 1);
      else if (act === "next") go(S.idx + 1);
      else if (act === "finish" || act === "finish-nav") finish();
      else if (act === "continue") cont(t);
      else if (act === "refresh") pollStatus();
      else if (act === "bc-close") closeBroadcast();
      else if (act === "nav-open") openNav();
      else if (act === "font-minus") setFont(-1);
      else if (act === "font-plus") setFont(1);
    };
    root.onkeydown = function (e) {
      if (e.key === "Escape" && navOpen()) { closeNav(); e.preventDefault(); }
    };
    document.onkeydown = function (e) {
      if (e.key === "Escape" && navOpen()) { closeNav(); e.preventDefault(); }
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
        infoBox("Belum bisa lanjut", "<p>" + esc(r.error || "Gagal melanjutkan ke part berikutnya. Coba lagi.") + "</p>");
        return;
      }
      S.idx = 0;
      pollStatus();
    });
  }

  // alertInto menulis pesan yang tidak menghalangi aksi ke banner atas.
  // Elemen selalu dibuat baru agar pembaca layar dan animasi ex-flash
  // terpicu lagi walau pesannya sama, lalu halaman digulir ke banner.
  function alertInto(msg) {
    var b = document.getElementById("ex-banner");
    if (!b) return;
    b.innerHTML = '<div class="mx-auto max-w-6xl px-4 pt-4"><div class="ex-flash">' + alertBox(msg) + "</div></div>";
    window.scrollTo({ top: 0, behavior: "smooth" });
  }

  function finish() {
    closeNav();
    var part = curPart();
    var qs = (part && part.questions) || [];
    var empty = qs.filter(function (q) { return !answered(q); }).length;
    var doubt = qs.filter(function (q) { return S.answers[q.id] && S.answers[q.id].doubtful; }).length;
    var last = isLastPart();
    if (last && submitWait() > 0) {
      infoBox("Belum bisa dikumpulkan", "<p>" + esc(submitLockText(true)) + "</p>");
      return;
    }
    if (S.allowVoid === false && empty > 0) {
      infoBox("Masih ada soal yang belum dijawab", "<p>Masih ada " + empty + " soal yang belum dijawab. Semua soal wajib dijawab sebelum " + (last ? "menyelesaikan ujian." : "lanjut ke part berikutnya.") + "</p>");
      return;
    }
    function stat(n, label, cls) {
      return '<div class="ex-cf-stat ' + cls + '"><dt>' + label + '</dt><dd class="ex-cf-num">' + n + "</dd></div>";
    }
    var body = "<p>" + (last ? "Setelah ujian diselesaikan, jawaban tidak bisa diubah lagi." : "Setelah part ini diselesaikan, kamu tidak bisa kembali ke soal part ini.") + "</p>" +
      '<dl class="ex-cf-stats">' +
      stat(qs.length - empty, "Terjawab", "is-done") +
      stat(empty, "Belum dijawab", empty ? "is-empty" : "") +
      stat(doubt, "Ragu-ragu", doubt ? "is-doubt" : "") + "</dl>" +
      (empty || doubt ? '<p class="mt-3 text-sm text-slate-600">Pilih <strong class="text-slate-900">Batal</strong> untuk memeriksa ' + (empty ? "soal yang belum dijawab" : "soal yang ragu-ragu") + " dulu.</p>" : "");
    confirmBox(last ? "Selesaikan ujian?" : "Selesaikan part ini?", body, last ? "Ya, selesai" : "Ya, lanjut", "btn-success").then(function (ok) {
      if (!ok || S.submitting) return;
      S.submitting = true;
      flushAll().then(flushQueue).then(function () {
        var left = Object.keys(readQueue()).length;
        if (left) {
          S.submitting = false;
          infoBox("Jawaban belum terkirim", "<p>" + left + " jawaban belum sampai ke server. Tunggu sebentar atau periksa koneksi, lalu tekan Selesai lagi.</p>");
          return;
        }
        return api("POST", last ? "/selesai" : "/part").then(function (r) {
          S.submitting = false;
          if (r.ok) {
            if (last) { stopLoops(); showFinished(r); } else pollStatus();
            return;
          }
          if (r.code === "MIN_TIME") {
            // Jam perangkat berbeda dengan server: pakai waktu dan pesan dari server.
            if (r.submit_open_at) {
              var t = Date.parse(r.submit_open_at);
              if (!isNaN(t)) { S.submitOpenAt = t; updateSubmitLock(); }
            }
            infoBox("Belum bisa dikumpulkan", "<p>" + esc(r.error || "Waktu minimal pengerjaan belum terpenuhi.") + "</p>");
            return;
          }
          if (r.code === "INVALID_STATE") pollStatus();
          infoBox(last ? "Ujian belum bisa diselesaikan" : "Part belum bisa diselesaikan",
            "<p>" + esc(r.error || (last ? "Gagal menyelesaikan ujian. Coba lagi." : "Gagal menyelesaikan part. Coba lagi.")) + "</p>");
        });
      }).catch(function () { S.submitting = false; });
    });
  }

  function showFinished(r) {
    stopLoops();
    // Attempt sudah ditutup server: sisa antrean tidak mungkin diterima lagi.
    var pending = Object.keys(readQueue()).length;
    writeQueue({});
    clearPlays();
    S.status = r.status || "submitted";
    var fs = document.getElementById("ex-fs");
    if (fs) fs.remove();
    if (isFullscreen() && document.exitFullscreen) document.exitFullscreen().catch(function () {});
    sessionStorage.removeItem("nalar_sch");
    // Teks dari pengaturan admin (/config) didahulukan; /status lama mengirim teks bawaan env.
    var text = S.config.finish_text || r.finish_text || S.finishText || "Silakan hubungi pengawas bila ada kendala.";
    var sch = S.schedule || {};
    var at = r.submitted_at ? new Date(r.submitted_at) : new Date();
    var when = isNaN(at) ? "" : at.toLocaleString("id-ID", { weekday: "long", day: "numeric", month: "long", hour: "2-digit", minute: "2-digit" }).replace(/\./g, ":");
    var hasScore = r.show_result && r.score != null;
    var rt = r.retake || null;
    // Jawaban uraian masih dinilai Koreksi AI: tunggu paling lama 2 menit.
    var aiWait = r.grading === "ai_pending";
    if (!aiWait) S.aiWaitSince = 0;
    else if (!S.aiWaitSince) S.aiWaitSince = Date.now();
    var aiLate = aiWait && Date.now() - S.aiWaitSince > 120000;
    var wait = aiLate ? "late" : aiWait ? "ai" : "";
    var row = function (k, v) { return '<div class="ex-fin-row"><dt>' + k + "</dt><dd>" + v + "</dd></div>"; };
    dropNav();
    root.innerHTML = topbar() + '<main class="mx-auto max-w-md px-4 py-10 sm:py-16"><section class="ex-fin card" aria-labelledby="ex-fin-title">' +
      '<div class="ex-fin-head"><span class="ex-fin-icon">' + icon("check", "size-6") + "</span>" +
      '<h1 id="ex-fin-title" tabindex="-1" class="mt-4 text-2xl font-extrabold tracking-tight">' + (pending ? "Ujian sudah dikumpulkan" : "Jawaban sudah terkirim") + "</h1>" +
      (sch.name ? '<p class="mt-1 text-sm font-semibold text-slate-700">' + esc(sch.name) + (sch.event_name ? '<span class="font-normal text-slate-500"> &middot; ' + esc(sch.event_name) + "</span>" : "") + "</p>" : "") +
      (pending ? '<div class="mt-4 text-left">' + alertBox(pending + " jawaban terakhir tidak sampai ke server sebelum ujian ditutup. Beri tahu pengawas.", "warn") + "</div>" : "") +
      "</div>" +
      (hasScore
        ? '<div class="ex-fin-score"><p class="text-sm font-semibold text-slate-600">Nilaimu</p><p class="ex-score mt-1">' + esc(fmtScore(r.score)) + "</p></div>"
        : "") +
      (rt ? '<div class="ex-fin-kkm">' + retakeAlert(rt, wait) + "</div>" : "") +
      '<dl class="ex-fin-list">' +
      (when ? row("Diserahkan", esc(when)) : "") +
      (hasScore ? "" : row("Nilai", '<span class="text-slate-600">' + (aiWait && !aiLate ? "Sedang dinilai" : rt && !rt.state ? "Menunggu penilaian" : "Belum ditampilkan") + "</span>")) +
      (rt && rt.try_no > 1 && rt.score != null && hasScore && rt.score !== r.score ? row("Nilai akhir (tertinggi)", esc(fmtScore(rt.score))) : "") +
      (rt && rt.try_no > 1 ? row("Percobaan", esc(String(rt.try_no))) : "") +
      "</dl>" +
      '<p class="ex-fin-note">' + esc(text) + "</p>" +
      // Di bawah KKM dan masih ada kesempatan: hanya bisa mengerjakan ulang,
      // tidak ada jalan kembali ke jadwal. Selama nilai AI ditunggu (paling
      // lama 2 menit) juga belum ada tombol, karena hasilnya belum diketahui.
      (rt && wait === "ai" ? "" : '<div class="ex-fin-actions">' +
      (rt && rt.state === "can_retake"
        ? '<button type="button" data-act="retake" class="btn btn-primary w-full">Kerjakan ulang</button>'
        : '<button type="button" data-act="back" class="btn btn-primary w-full">Lihat hasil ujian</button>' +
          '<button type="button" data-act="home" class="btn btn-secondary w-full">Kembali ke jadwal</button>') +
      "</div>") +
      "</section></main>";
    S.schedule = null;
    // Nilai belum ada (dinilai worker setelah waktu habis, atau jawaban
    // uraian masih dinilai AI): periksa lagi sampai nilai bisa ditampilkan.
    // Penantian AI berhenti setelah 2 menit; siswa melihatnya nanti di daftar.
    if (((rt && !rt.state) || (aiWait && r.show_result)) && !aiLate) {
      S.finPoll = setTimeout(function () {
        api("GET", "/status").then(function (st) {
          if (!document.getElementById("ex-fin-title")) return;
          if (st.ok && (st.status === "submitted" || st.status === "graded")) {
            S.schedule = sch;
            showFinished(st);
          }
        });
      }, aiWait ? 3000 : 5000);
    }
    var h = document.getElementById("ex-fin-title");
    if (h) h.focus({ preventScroll: true });
    root.onclick = function (e) {
      var t = e.target.closest("[data-act]");
      if (!t) return;
      var act = t.getAttribute("data-act");
      if (act === "back") showSchedules(null, "hasil");
      if (act === "home") showSchedules(null, "jadwal");
      if (act === "logout") logout();
      if (act === "retake") askRetake(sch, t);
    };
    root.onchange = null;
  }

  // Ulang otomatis bila nilai di bawah KKM.
  function fmtScore(v) { return String(Math.round(Number(v) * 100) / 100).replace(".", ","); }

  function triesText(rt) {
    var n = rt.try_no || 1;
    if (!rt.max_retakes) return "Percobaan " + n + " \u00b7 tanpa batas";
    var t = "Percobaan " + n + " dari " + (rt.max_retakes + 1);
    if (rt.tries_left > 0) t += " \u00b7 sisa " + rt.tries_left + " kali";
    return t;
  }

  function retakeScoreText(rt) {
    return "Nilaimu " + (rt.score != null ? fmtScore(rt.score) : "-") + ", KKM " + fmtScore(rt.kkm) + ". " + triesText(rt) + ".";
  }

  // retakeAlert adalah keterangan KKM di layar selesai. wait: "ai" bila
  // jawaban uraian sedang dinilai AI, "late" bila penantian itu sudah habis.
  function retakeAlert(rt, wait) {
    var kkm = fmtScore(rt.kkm), fin = rt.score != null ? fmtScore(rt.score) : "-";
    switch (rt.state) {
      case "passed": return alertBox("Sudah mencapai KKM " + kkm + ".", "ok");
      case "can_retake": return alertBox("Belum mencapai KKM " + kkm + ". " + triesText(rt) + ". Kerjakan ulang sekarang. Jadwal lain terbuka setelah nilaimu mencapai KKM atau kesempatan mengulang habis.", "warn");
      case "exhausted": return alertBox("Kesempatan mengulang sudah habis. Nilai akhirmu " + fin + " (KKM " + kkm + "). Hubungi guru mapel.", "warn");
      case "stopped": return alertBox("Ulang otomatis dihentikan pengawas. Nilai akhirmu " + fin + " (KKM " + kkm + ").", "warn");
      default:
        if (wait === "late") return alertBox("Nilai belum keluar. Lihat lagi di daftar jadwal.", "warn");
        return '<p class="text-sm text-slate-600" role="status">' + (wait === "ai" ? "Jawaban uraian sedang dinilai." : "Menunggu penilaian.") + " Halaman ini diperbarui otomatis.</p>";
    }
  }

  function askRetake(sch, btn) {
    var name = sch.name || "ujian ini";
    var dur = sch.duration_min ? "Waktu " + sch.duration_min + " menit dimulai lagi" : "Waktu dimulai lagi dari awal";
    confirmBox("Ulangi " + name + "?", "<p>" + esc(dur + " dan soal diacak ulang.") + "</p>", "Kerjakan ulang", "btn-primary").then(function (ok) {
      if (!ok) return;
      if (btn) { btn.disabled = true; btn.textContent = "Memproses..."; }
      startRetake(sch).then(function (r) {
        if (r.ok || r._status === 401) return;
        // Ditolak server (sesi ditutup, dijeda, atau dihentikan pengawas):
        // daftar jadwal mengikuti keadaan terbaru, jadi siswa tidak tertahan
        // di layar yang tombolnya hanya Kerjakan ulang.
        if (r._status === 409) { showSchedules({ text: r.error || "Belum bisa mengulang.", kind: "warn" }, "jadwal"); return; }
        if (btn) { btn.disabled = false; btn.textContent = "Kerjakan ulang"; }
        infoBox("Belum bisa mengulang", "<p>" + esc(r.error || "Gagal memulai ulang. Coba lagi.") + "</p>");
      });
    });
  }

  // startRetake memulai percobaan berikutnya. Tanpa sch.id, server memakai
  // jadwal dari sesi login (layar selesai setelah halaman dimuat ulang).
  function startRetake(sch) {
    if (S.config.fullscreen) enterFullscreen();
    return api("POST", "/ulang", { schedule_id: sch.id || "" }).then(function (r) {
      if (r._status === 401) { showLogin(); return r; }
      if (!r.ok) return r;
      if (sch.id) {
        S.schedule = sch;
        sessionStorage.setItem("nalar_sch", JSON.stringify(sch));
      }
      startExam();
      return r;
    });
  }

  // Broadcast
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

  // Render soal
  function renderQuestion() {
    var part = curPart();
    var q = part.questions[S.idx];
    var p = q.payload || {};
    var s = S.answers[q.id];
    document.getElementById("ex-no").textContent = S.idx + 1;
    document.getElementById("ex-type").textContent = TYPE_NAME[q.type] || "Soal";
    root.querySelector("[data-act=ragu]").checked = !!(s && s.doubtful);
    root.querySelector("[data-act=prev]").disabled = S.idx === 0;
    // Di soal terakhir, tombol "Berikutnya" berganti menjadi tombol selesai.
    var nextBtn = root.querySelector("[data-act=next],[data-act=finish-nav]");
    if (nextBtn) {
      if (S.idx >= part.questions.length - 1) {
        nextBtn.setAttribute("data-act", "finish-nav");
        nextBtn.className = "btn btn-success btn-sm sm:btn";
        nextBtn.setAttribute("aria-label", isLastPart() ? "Selesai ujian" : "Selesai part");
        nextBtn.innerHTML = '<span class="hidden sm:inline">' + (isLastPart() ? "Selesai ujian" : "Selesai part") + "</span>" + icon("check", "size-4");
      } else {
        nextBtn.setAttribute("data-act", "next");
        nextBtn.removeAttribute("aria-disabled");
        nextBtn.className = "btn btn-primary btn-sm sm:btn";
        nextBtn.setAttribute("aria-label", "Soal berikutnya");
        nextBtn.innerHTML = '<span class="hidden sm:inline">Berikutnya</span>' + icon("right", "size-4");
      }
      nextBtn.disabled = false;
    }

    var box = document.getElementById("ex-q");
    var html = '<div class="ex-text prose-sm max-w-none leading-relaxed">' + (p.text || "") + "</div>";
    if (p.media_id) html += '<img src="' + media(p.media_id) + '" alt="Gambar soal" class="mt-4 max-h-80 rounded-xl border border-slate-200">';
    if (p.image_id && q.type !== 16) html += '<img src="' + media(p.image_id) + '" alt="Gambar soal" class="mt-4 max-h-80 rounded-xl border border-slate-200">';
    if (p.audio_id) html += audioBlock(q);
    html += '<div class="mt-6" data-role="answer"></div>';
    box.innerHTML = html;
    var area = box.querySelector("[data-role=answer]");
    var r = RENDER[q.type] || RENDER[2];
    r(q, area);
    math(box);
    applyFont();
    renderNav();
    updateSubmitLock();
    if (window.NalarUI) window.NalarUI.enhance(box);
  }

  // Hitungan putar audio per attempt: PC lab dipakai bergantian dan attempt
  // yang direset mulai dari nol.
  function playKey(q) { return "nalar_play_" + S.attemptId + "_" + q.id; }

  // clearPlays menghapus hitungan putar di perangkat ini, kecuali milik
  // attempt `keep`. Kunci lama "nalar_play_<soal>" ikut terhapus.
  function clearPlays(keep) {
    var mine = keep ? "nalar_play_" + keep + "_" : "";
    try {
      for (var i = localStorage.length - 1; i >= 0; i--) {
        var k = localStorage.key(i);
        if (k && k.indexOf("nalar_play_") === 0 && (!mine || k.indexOf(mine) !== 0)) localStorage.removeItem(k);
      }
    } catch (e) { /* localStorage tidak tersedia */ }
  }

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
    return '<label class="ex-opt' + (type === "checkbox" ? " is-multi" : "") + (checked ? " is-on" : "") + '">' +
      '<input type="' + type + '" name="' + name + '" value="' + esc(value) + '"' + (checked ? " checked" : "") + ' class="sr-only">' +
      label.replace("%IMG%", img ? '<img src="' + media(img) + '" alt="" class="mt-2 max-h-48 rounded-lg border border-slate-200">' : "") + "</label>";
  }

  function optionLabel(o) {
    return '<span class="ex-opt-key" aria-hidden="true">' + esc(o.key) + '</span><span class="ex-opt-text"><span class="sr-only">' + esc(o.key) + ". </span>" + (o.text || "") + "%IMG%</span>";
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
    return '<div class="dd rs w-full" data-i="' + i + '" data-ph="' + esc(placeholder || "Pilih...") + '"><button type="button" class="dd-btn field w-full" aria-haspopup="listbox" aria-expanded="false">' + cur +
      '<svg class="dd-chev" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M6 9l6 6 6-6"/></svg></button>' +
      '<div class="dd-pop" role="listbox"><div class="dd-list">' +
      '<div class="dd-opt rs-opt" role="option" tabindex="-1" aria-selected="false" data-v="-1"><span class="dd-ph">Kosongkan</span></div>' +
      options.map(function (o, k) {
        return '<div class="dd-opt rs-opt' + (k === idx ? " dd-active" : "") + '" role="option" tabindex="-1" aria-selected="' + (k === idx) + '" data-v="' + k + '"><span class="rte-view min-w-0 flex-1">' + rich(o) + "</span></div>";
      }).join("") + "</div></div></div>";
  }

  function rsOpen(dd) {
    document.querySelectorAll(".rs.dd-open").forEach(function (o) { if (o !== dd) rsClose(o); });
    dd.classList.add("dd-open");
    dd.querySelector(".dd-btn").setAttribute("aria-expanded", "true");
    var a = dd.querySelector(".rs-opt.dd-active") || dd.querySelector(".rs-opt");
    if (a) a.focus();
  }

  function rsClose(dd, focusBtn) {
    dd.classList.remove("dd-open");
    var b = dd.querySelector(".dd-btn");
    b.setAttribute("aria-expanded", "false");
    if (focusBtn) b.focus();
  }

  // rsShow mengganti isi tombol dan tanda pilihan tanpa render ulang,
  // supaya fokus keyboard tetap di dropdown ini.
  function rsShow(dd, k, options) {
    var b = dd.querySelector(".dd-btn");
    var old = b.querySelector(".rs-cur,.dd-ph");
    var span = document.createElement("span");
    if (k >= 0) { span.className = "rte-view rs-cur min-w-0 flex-1"; span.innerHTML = rich(options[k]); }
    else { span.className = "dd-ph min-w-0 flex-1"; span.textContent = dd.getAttribute("data-ph") || "Pilih..."; }
    if (old) b.replaceChild(span, old); else b.insertBefore(span, b.firstChild);
    dd.querySelectorAll(".rs-opt").forEach(function (o) {
      var on = k >= 0 && +o.getAttribute("data-v") === k;
      o.classList.toggle("dd-active", on);
      o.setAttribute("aria-selected", on ? "true" : "false");
    });
    math(span);
  }

  // bindRichSelect memasang buka/tutup, pemilihan, dan keyboard (panah,
  // Home/End, Enter/Spasi, Escape); onPick(i, nilaiAsli).
  function bindRichSelect(area, options, onPick) {
    function choose(dd, opt) {
      var k = +opt.getAttribute("data-v");
      rsShow(dd, k, options);
      rsClose(dd, true);
      onPick(+dd.getAttribute("data-i"), k >= 0 ? options[k] : "");
    }
    area.onclick = function (e) {
      var opt = e.target.closest(".rs-opt");
      var dd = e.target.closest(".rs");
      if (opt && dd) { choose(dd, opt); return; }
      var btn = e.target.closest(".rs .dd-btn");
      area.querySelectorAll(".rs.dd-open").forEach(function (o) { if (!btn || o !== btn.parentNode) rsClose(o); });
      if (btn) {
        if (btn.parentNode.classList.contains("dd-open")) rsClose(btn.parentNode); else rsOpen(btn.parentNode);
      }
    };
    area.onkeydown = function (e) {
      var dd = e.target.closest && e.target.closest(".rs");
      if (!dd) return;
      var open = dd.classList.contains("dd-open");
      if (e.target.classList.contains("dd-btn")) {
        // Enter dan Spasi di tombol sudah memicu click.
        if (e.key === "ArrowDown" || e.key === "ArrowUp") { e.preventDefault(); rsOpen(dd); }
        else if (e.key === "Escape" && open) { e.preventDefault(); e.stopPropagation(); rsClose(dd, true); }
        return;
      }
      var opt = e.target.closest(".rs-opt");
      if (!opt) return;
      var opts = Array.prototype.slice.call(dd.querySelectorAll(".rs-opt"));
      var i = opts.indexOf(opt);
      if (e.key === "ArrowDown") { e.preventDefault(); opts[Math.min(opts.length - 1, i + 1)].focus(); }
      else if (e.key === "ArrowUp") { e.preventDefault(); opts[Math.max(0, i - 1)].focus(); }
      else if (e.key === "Home") { e.preventDefault(); opts[0].focus(); }
      else if (e.key === "End") { e.preventDefault(); opts[opts.length - 1].focus(); }
      else if (e.key === "Enter" || e.key === " ") { e.preventDefault(); choose(dd, opt); }
      else if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); rsClose(dd, true); }
      else if (e.key === "Tab") rsClose(dd);
    };
    if (!document.__rsClose) {
      document.__rsClose = true;
      document.addEventListener("click", function (e) {
        document.querySelectorAll(".rs.dd-open").forEach(function (o) { if (!o.contains(e.target)) rsClose(o); });
      });
      document.addEventListener("keydown", function (e) {
        if (e.key === "Escape") document.querySelectorAll(".rs.dd-open").forEach(function (o) { rsClose(o); });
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

  // Opsi yang semuanya berupa gambar (tanpa teks) tampil dua kolom.
  function allImageOptions(opts) {
    return opts.length > 0 && opts.every(function (o) {
      var t = String(o.text || "");
      var hasImg = !!o.media_id || /<img\b/i.test(t);
      return hasImg && !t.replace(/<img\b[^>]*>/gi, "").replace(/<[^>]+>/g, "").replace(/&nbsp;/g, "").trim();
    });
  }

  function renderChoice(q, area) {
    var a = getAns(q);
    var opts = q.payload.options || [];
    area.innerHTML = '<div class="grid gap-3' + (allImageOptions(opts) ? " sm:grid-cols-2" : "") + '">' + opts.map(function (o) {
      return choiceCard("q", "radio", o.key, a.choice === o.key, optionLabel(o), o.media_id);
    }).join("") + "</div>";
    area.onchange = function (e) {
      setAns(q, { choice: e.target.value }, true);
      syncOpts(area);
    };
  }
  RENDER[1] = RENDER[3] = renderChoice;

  // syncOpts menandai kartu pilihan yang tercentang tanpa render ulang,
  // supaya fokus keyboard tetap di pilihan yang sama.
  function syncOpts(area) {
    area.querySelectorAll(".ex-opt").forEach(function (l) {
      var i = l.querySelector("input");
      l.classList.toggle("is-on", !!(i && i.checked));
    });
  }

  var PAIR_ON = ["border-brand-600", "bg-blue-50", "text-brand-700"];
  var PAIR_OFF = ["border-slate-200", "text-slate-600", "hover:bg-slate-50"];

  // syncPairs memperbarui gaya tombol Benar/Salah dan Setuju/Tidak di tempat.
  function syncPairs(area) {
    area.querySelectorAll("input[type=radio]").forEach(function (i) {
      var l = i.closest("label");
      if (!l) return;
      PAIR_ON.forEach(function (c) { l.classList.toggle(c, i.checked); });
      PAIR_OFF.forEach(function (c) { l.classList.toggle(c, !i.checked); });
    });
  }

  RENDER[4] = function (q, area) {
    var a = getAns(q);
    var sel = a.choices || [];
    area.innerHTML = '<p class="mb-3 text-sm font-semibold text-slate-600">Pilih semua jawaban yang benar.</p><div class="grid gap-3">' +
      (q.payload.options || []).map(function (o) {
        return choiceCard("q", "checkbox", o.key, sel.indexOf(o.key) >= 0, optionLabel(o), o.media_id);
      }).join("") + "</div>";
    area.onchange = function () {
      var picked = Array.prototype.map.call(area.querySelectorAll("input:checked"), function (i) { return i.value; });
      setAns(q, { choices: picked }, true);
      syncOpts(area);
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
    area.innerHTML = '<label class="label">Jawabanmu</label><textarea rows="8" class="field w-full" placeholder="Tulis jawaban di sini...">' + esc(a.text || "") + "</textarea>" + up;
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
    if (fi) {
      // Membuka pemilih gambar (galeri/kamera di HP) bukan keluar halaman.
      fi.addEventListener("click", function () { S.picking = Date.now(); });
      fi.addEventListener("cancel", function () { S.picking = 0; });
    }
    if (fi) fi.onchange = function () {
      S.picking = 0;
      var f = fi.files && fi.files[0];
      var err = area.querySelector("[data-role=uperr]");
      err.textContent = "";
      if (!f) return;
      if (f.size > 5 * 1024 * 1024) { err.textContent = "Ukuran gambar maksimal 5 MB."; fi.value = ""; return; }
      var fd = new FormData();
      fd.append("file", f);
      err.textContent = "";
      fi.disabled = true;
      fetch(API + "/upload", { method: "POST", credentials: "same-origin", body: fd }).then(function (r) {
        // Respons bukan JSON (misal ditolak proxy) tetap dilaporkan dengan kodenya,
        // bukan sebagai koneksi terputus.
        return r.json().catch(function () {
          return { ok: false, error: r.status === 413 ? "Gambar terlalu besar untuk diunggah." : "Gagal mengunggah gambar (kode " + r.status + ")." };
        });
      }).then(function (r) {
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
    area.innerHTML = '<label class="label">Jawabanmu</label><input type="text" class="field w-full max-w-md" placeholder="Tulis jawaban singkat" value="' + esc(a.text || "") + '">';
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
      // Fokus ikut item yang dipindah; bila tombol arah itu nonaktif, pakai arah sebaliknya.
      var nb = area.querySelector('[data-mv="' + j + ":" + parts[1] + '"]');
      if (!nb || nb.disabled) nb = area.querySelector('[data-mv="' + j + ":" + (-parts[1]) + '"]');
      if (nb) nb.focus();
    };
  };

  RENDER[8] = function (q, area) {
    var a = getAns(q);
    var st = q.payload.statements || [];
    var vals = a.booleans || [];
    area.innerHTML = '<div class="grid gap-3">' + st.map(function (t, i) {
      var v = vals[i] === true ? "1" : vals[i] === false ? "0" : "";
      return '<div class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-200 p-3">' + richView(t, "block min-w-0 grow basis-auto text-[15px]") + radioPair("b" + i, "Benar", "Salah", v) + "</div>";
    }).join("") + "</div>";
    area.onchange = function () {
      var out = st.map(function (_, i) {
        var c = area.querySelector('input[name="b' + i + '"]:checked');
        return c ? c.value === "1" : null;
      });
      setAns(q, { booleans: out }, true);
      syncPairs(area);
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
      return '<div class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-200 p-3">' + richView(t, "block min-w-0 grow basis-auto text-[15px]") + radioPair("s" + i, "Setuju", "Tidak setuju", prev[i] || "") + "</div>";
    }).join("") + "</div>";
    area.onchange = function () {
      var lines = [];
      st.forEach(function (t, i) {
        var c = area.querySelector('input[name="s' + i + '"]:checked');
        if (c) lines.push((i + 1) + ". " + (c.value === "1" ? "Setuju" : "Tidak setuju") + " - " + plain(t));
      });
      setAns(q, { text: lines.join("\n") }, true);
      syncPairs(area);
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
    var rnd = seeded(S.tryNo > 1 ? q.id + "#" + S.tryNo : q.id);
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
      groups = out;
      setAns(q, { groups: out }, true);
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

  // Deteksi keluar halaman
  // kind (jenis) hanya untuk log server: tersembunyi, layar_penuh, atau fokus.
  function recordBlur(reason, kind) {
    var q = [];
    if (reason) q.push("sebab=" + reason);
    if (kind) q.push("jenis=" + kind);
    api("POST", "/blur" + (q.length ? "?" + q.join("&") : "")).then(function (r) {
      if (!r.ok) return;
      S.blurCount = r.blur_count;
      if (r.blocked) { pollStatus(); return; }
      alertInto("Kamu sudah " + r.blur_count + " kali meninggalkan halaman ujian. Pengawas bisa melihat catatan ini.");
    });
  }

  // onLeave dipanggil saat halaman tersembunyi atau keluar layar penuh.
  // Reload/menutup tab dan pemilih gambar jawaban tidak dicatat; hide dan
  // keluar layar penuh yang terjadi hampir bersamaan dihitung sekali.
  function onLeave(kind) {
    if (S.status !== "in_progress" || !S.tick) return;
    flushAll();
    if (S.unloading) return;
    if (S.picking && Date.now() - S.picking < 120000) return;
    var now = Date.now();
    if (now - S.lastBlurAt < 1500) return;
    S.lastBlurAt = now;
    recordBlur("", kind);
  }

  document.addEventListener("visibilitychange", function () {
    if (document.visibilityState === "hidden") {
      // Fokus sudah hilang dan tercatat (mis. dari panel notifikasi lalu
      // membuka aplikasi lain): satu kejadian, dicatat sekali.
      if (S.away) { if (S.status === "in_progress" && S.tick) flushAll(); return; }
      S.away = true;
      onLeave("tersembunyi");
      return;
    }
    // Kembali dari pemilih gambar: change/cancel biasanya sudah mereset; ini cadangan.
    if (S.picking) setTimeout(function () { S.picking = 0; }, 1000);
  });

  window.addEventListener("focus", function () {
    focusBack();
    if (S.picking) setTimeout(function () { S.picking = 0; }, 1000);
  });

  // Fokus hilang tanpa halaman tersembunyi: panel notifikasi atau pengaturan
  // cepat ditarik, jendela mengambang, aplikasi berdampingan, atau jendela
  // lain di laptop. visibilitychange tidak terpicu pada kasus itu, jadi
  // dipakai blur ditambah pemeriksaan document.hasFocus() tiap detik untuk
  // perangkat yang tidak mengirim blur. Satu kali hilang fokus dicatat sekali.
  // Di halaman ujian tidak ada popup <select> bawaan (ui.js menggantinya
  // dengan dropdown sendiri), jadi tidak ada jendela sah yang mengambil fokus.
  function focusLost() {
    if (S.away || S.status !== "in_progress" || !S.tick) return;
    // Kedipan fokus saat keyboard muncul, atau fokus dilaporkan hilang
    // padahal siswa sedang mengetik: periksa lagi setelah masa tenggang.
    // Hanya fokus yang tetap hilang yang dihitung.
    if (keyboardMoment() || Date.now() - (S.typedAt || 0) < 1500) {
      clearTimeout(S.kbdCheck);
      S.kbdCheck = setTimeout(function () {
        if (document.visibilityState === "visible" && !document.hasFocus()) focusLost();
      }, KBD_MS + 100);
      return;
    }
    S.away = true;
    onLeave("fokus");
  }

  // Keyboard HP. Mengetuk kotak isian memunculkan keyboard, dan di sebagian
  // HP itu membuat browser keluar dari layar penuh atau fokus jendela
  // berkedip. Kejadian itu dalam 2 detik setelah kotak isian disentuh tidak
  // dihitung keluar halaman. Pindah aplikasi (halaman tersembunyi) tetap
  // selalu dihitung.
  var KBD_MS = 2000;
  function isEditable(el) {
    if (!el || el.nodeType !== 1 || !el.closest) return false;
    var t = el.closest("textarea, input, [contenteditable=true]");
    if (!t) return false;
    return t.tagName !== "INPUT" || /^(text|search|number|email|tel|url|password)$/i.test(t.getAttribute("type") || "text");
  }
  function markKeyboard(e) { if (isEditable(e.target)) S.kbdAt = Date.now(); }
  function keyboardMoment() { return Date.now() - (S.kbdAt || 0) < KBD_MS; }
  document.addEventListener("pointerdown", markKeyboard, true);
  document.addEventListener("focusin", markKeyboard, true);
  // Keyboard naik atau turun mengubah tinggi viewport.
  if (window.visualViewport) {
    window.visualViewport.addEventListener("resize", function () {
      if (isEditable(document.activeElement)) S.kbdAt = Date.now();
    });
  }
  document.addEventListener("input", function (e) { if (isEditable(e.target)) S.typedAt = Date.now(); }, true);
  document.addEventListener("focusout", function () {
    if (S.fsKbd) setTimeout(function () { if (!isEditable(document.activeElement)) checkFullscreen(); }, 300);
  }, true);

  function focusBack() { S.away = false; }

  // Fokus yang pindah ke iframe di dalam halaman tetap dihitung fokus oleh
  // document.hasFocus(). Jeda 300 ms melewatkan kedipan fokus dari sistem,
  // misalnya saat animasi masuk layar penuh.
  window.addEventListener("blur", function () {
    setTimeout(function () { if (!document.hasFocus()) focusLost(); }, 300);
  });
  setInterval(function () {
    if (document.visibilityState !== "visible") return;
    if (document.hasFocus()) focusBack(); else focusLost();
    // Kotak isian bisa hilang tanpa focusout (soal berganti): ajakan layar
    // penuh yang tertunda ditampilkan.
    if (S.fsKbd && !isEditable(document.activeElement)) checkFullscreen();
  }, 1000);

  // Penanda unload. Di Chrome urutannya beforeunload, lalu visibilitychange
  // (hidden) saat dokumen baru dimuat. Penanda dilepas lagi bila halaman
  // ternyata tidak jadi ditutup (reload dibatalkan), atau saat siswa menekan
  // tombol/klik, supaya tidak bisa dipakai untuk menyembunyikan keluar halaman.
  function markUnload() {
    S.unloading = true;
    clearTimeout(S.unloadTimer);
    S.unloadTimer = setTimeout(function () { S.unloading = false; }, 10000);
  }
  window.addEventListener("beforeunload", function () { markUnload(); flushAll(); });
  window.addEventListener("pagehide", markUnload);
  window.addEventListener("pageshow", function () { S.unloading = false; });
  document.addEventListener("keydown", function () { S.unloading = false; }, true);
  document.addEventListener("pointerdown", function () { S.unloading = false; }, true);

  // Anti-terjemah. exam.templ menandai halaman translate="no"; bila tetap
  // diterjemahkan (menu browser atau ekstensi), soal ditutup, kejadian
  // dicatat sebagai keluar layar, dan soal dimuat ulang setelah terjemahan
  // dimatikan supaya teks kembali asli.
  function translatedNow() {
    var h = document.documentElement;
    if (/(^|\s)translated-(ltr|rtl)(\s|$)/.test(h.className)) return true;
    var lang = (h.getAttribute("lang") || "").toLowerCase();
    if (lang && lang.indexOf("id") !== 0) return true;
    var q = document.getElementById("ex-q");
    return !!(q && q.querySelector("font"));
  }

  function checkTranslate() {
    if (!S.tick) return;
    var on = translatedNow();
    var ov = document.getElementById("ex-tr");
    if (on && !S.translated) {
      S.translated = true;
      if (S.status === "in_progress") recordBlur("terjemah");
    }
    if (on && !ov) {
      ov = document.createElement("div");
      ov.id = "ex-tr";
      ov.className = "notranslate fixed inset-0 z-[70] flex items-center justify-center bg-slate-900/90 p-4";
      ov.setAttribute("translate", "no");
      ov.innerHTML = '<div class="card w-full max-w-md p-8 text-center" role="alertdialog" aria-modal="true" aria-labelledby="ex-tr-title">' +
        '<span class="mx-auto flex size-14 items-center justify-center rounded-2xl bg-amber-50 text-amber-600">' + icon("lock", "size-7") + "</span>" +
        '<h2 id="ex-tr-title" class="mt-4 text-xl font-extrabold">Terjemahan tidak diizinkan</h2>' +
        '<p class="mt-2 text-sm text-slate-600">Matikan terjemahan di browser untuk melanjutkan. Kejadian ini dicatat sebagai keluar halaman.</p></div>';
      document.body.appendChild(ov);
    }
    if (!on && S.translated) {
      S.translated = false;
      if (ov) ov.remove();
      // Teks soal yang sempat diterjemahkan dimuat ulang dari server.
      stopLoops();
      startExam();
    }
  }

  if (window.MutationObserver) {
    new MutationObserver(checkTranslate).observe(document.documentElement, { attributes: true, attributeFilter: ["class", "lang"] });
    new MutationObserver(function (ms) {
      if (!S.tick) return;
      // Saat sudah terdeteksi, setiap perubahan diperiksa lagi: terjemahan
      // yang hanya menyisipkan <font> dimatikan dengan menghapus elemen itu.
      if (S.translated) { checkTranslate(); return; }
      for (var i = 0; i < ms.length; i++) {
        for (var j = 0; j < ms[i].addedNodes.length; j++) {
          var n = ms[i].addedNodes[j];
          if (n.nodeName === "FONT" || (n.querySelector && n.querySelector("font"))) { checkTranslate(); return; }
        }
      }
    }).observe(root, { childList: true, subtree: true });
  }

  // Salin, potong, menu klik kanan, dan seleksi teks dibatalkan di area soal
  // selama ujian; kotak isian jawaban tetap bisa dipakai.
  function guardSelect(e) {
    if (!S.tick || S.status !== "in_progress") return;
    var t = e.target && e.target.nodeType === 1 ? e.target : e.target && e.target.parentNode;
    if (!t || !t.closest || !t.closest(".ex-noselect")) return;
    if (t.closest("input, textarea, [contenteditable=true]")) return;
    e.preventDefault();
  }
  ["copy", "cut", "contextmenu", "selectstart"].forEach(function (ev) { document.addEventListener(ev, guardSelect); });

  // Boot
  function boot() {
    api("GET", "/config").then(function (c) {
      S.config = c.ok ? c : {};
      try { S.user = JSON.parse(sessionStorage.getItem("nalar_user") || "null"); } catch (e) { S.user = null; }
      return api("GET", "/status");
    }).then(function (st) {
      if (st.ok && ACTIVE[st.status]) { startExam(); return; }
      api("GET", "/jadwal").then(function (r) {
        if (r._status === 401) showLogin();
        else showSchedules(null, "jadwal", hashSchedule());
      });
    });
  }

  boot();
})();
