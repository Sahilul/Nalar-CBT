// exam.js: aplikasi ujian peserta (login, jadwal, token, soal, selesai).
// Berbicara dengan /api/peserta. Tampilannya di exam.css.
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
    polledAt: 0,      // cek status terakhir; performance.now() supaya tidak terpengaruh jam HP yang diubah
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
    save: "",         // keadaan simpan terakhir (lihat SAVE_TEXT)
    pita: {},         // pesan di bawah kepala ujian, per jenis
    audio: {},        // pemutar rekaman per soal
    finishSheet: null, // lembar kumpulkan yang sedang terbuka
    queue: null,      // antrean login yang sedang ditunggu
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

  // Ikon garis 24x24 dengan ujung siku, mengikuti gaya lembar jawaban.
  var ICON = {
    cek: '<path d="M5 12.5l4.5 4.5L19 7.5"/>',
    kiri: '<path d="M15 5l-7 7 7 7"/>',
    kanan: '<path d="M9 5l7 7-7 7"/>',
    naik: '<path d="M12 19V6M6 11l6-6 6 6"/>',
    turun: '<path d="M12 5v13M6 13l6 6 6-6"/>',
    silang: '<path d="M6 6l12 12M18 6L6 18"/>',
    kisi: '<circle cx="7" cy="7" r="2.6"/><circle cx="17" cy="7" r="2.6"/><circle cx="7" cy="17" r="2.6"/><circle cx="17" cy="17" r="2.6"/>',
    ingat: '<path d="M12 4l9 16H3zM12 10v4.5M12 17v.6"/>',
    jam: '<circle cx="12" cy="12" r="8.5"/><path d="M12 7v5l3.5 2"/>',
    kunci: '<rect x="5" y="11" width="14" height="9"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/>',
    keluar: '<path d="M10 4.5H5v15h5M10 12h10M16 8l4 4-4 4"/>',
    hp: '<rect x="7" y="3" width="10" height="18"/><path d="M11 18h2"/>',
    putar: '<path d="M8 5.5v13l10.5-6.5z" fill="currentColor"/>',
    jeda: '<path d="M8.5 5.5v13M15.5 5.5v13"/>',
    foto: '<rect x="4" y="5" width="16" height="14"/><path d="M4 16l5-5 4 4 2.5-2.5L20 17"/><circle cx="15.5" cy="9.5" r="1.2"/>',
    penuh: '<path d="M4 9V4h5M15 4h5v5M20 15v5h-5M9 20H4v-5"/>',
    pesan: '<path d="M4 5h16v11h-9l-5 4v-4H4z"/>',
    putus: '<path d="M4 4l16 16M7.5 18.5h9.5a4 4 0 0 0 2.6-1M19.9 14.2A4 4 0 0 0 17 11a5.5 5.5 0 0 0-8-3.6M7 10.2a4.3 4.3 0 0 0 .5 8.3"/>',
  };

  function icon(name, size, weight) {
    size = size || 24;
    return '<svg width="' + size + '" height="' + size + '" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="' + (weight || 2.2) + '" stroke-linecap="square" aria-hidden="true">' + (ICON[name] || "") + "</svg>";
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

  // KaTeX diambil setelah siswa masuk, bukan saat halaman dibuka: ukurannya
  // hampir separuh unduhan halaman, dan ribuan siswa membukanya bersamaan.
  // Soal yang sudah tampil sebelum KaTeX tiba dirender ulang.
  var mathTag = null, mathRetry = 3000;
  function loadMath() {
    if (mathTag) return;
    mathTag = document.createElement("script");
    mathTag.src = root.getAttribute("data-rumus");
    mathTag.onload = function () {
      root.querySelectorAll("#ex-q, #ex-baki").forEach(math);
    };
    mathTag.onerror = function () {
      mathTag.remove();
      mathTag = null;
      setTimeout(loadMath, mathRetry);
      mathRetry = Math.min(mathRetry * 2, 60000);
    };
    document.head.appendChild(mathTag);
  }

  function fmtTime(sec) {
    sec = Math.max(0, Math.floor(sec));
    var h = Math.floor(sec / 3600), m = Math.floor((sec % 3600) / 60), s = sec % 60;
    function p(n) { return (n < 10 ? "0" : "") + n; }
    return (h > 0 ? h + ":" : "") + p(m) + ":" + p(s);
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
    if (S.queue) S.queue.stop();
  }

  // Kerangka layar

  // applyColor memakai setting "Warna utama" (exam.color) sebagai warna dasar
  // dan menghitung warna turunannya. Warna yang terlalu terang digelapkan
  // sampai teks putih di atasnya terbaca.
  function applyColor() {
    var v = String(S.config.color || "").trim().toLowerCase();
    if (!/^#[0-9a-f]{6}$/.test(v) || v === "#2140b5") return;
    var c = [1, 3, 5].map(function (i) { return parseInt(v.slice(i, i + 2), 16); });
    function mix(a, b, t) { return a.map(function (x, i) { return Math.round(x + (b[i] - x) * t); }); }
    function lum(a) {
      var l = a.map(function (x) { x /= 255; return x <= 0.03928 ? x / 12.92 : Math.pow((x + 0.055) / 1.055, 2.4); });
      return 0.2126 * l[0] + 0.7152 * l[1] + 0.0722 * l[2];
    }
    var white = [255, 255, 255], black = [0, 0, 0];
    for (var n = 0; n < 60 && 1.05 / (lum(c) + 0.05) < 5; n++) c = mix(c, black, 0.05);
    var set = { "--tinta": c, "--tinta-tua": mix(c, black, 0.2), "--tipis": mix(c, white, 0.93), "--garis": mix(c, white, 0.68), "--kotak": mix(c, white, 0.45), "--sorot": mix(c, white, 0.5), "--di-tinta": mix(c, white, 0.81) };
    Object.keys(set).forEach(function (k) { document.documentElement.style.setProperty(k, "rgb(" + set[k].join(",") + ")"); });
  }

  // paint mengganti seluruh layar dan melepas penangan layar sebelumnya.
  // o.warna: layar satu warna (tinta, kuning, merah, tipis); o.tepi: garis
  // penanda di tepi kiri; o.kolom: nama susunan, menjadi kelas app-<nama>.
  function paint(html, o) {
    o = o || {};
    closeSheets();
    stopAudio();
    root.onclick = null;
    root.onchange = null;
    root.onkeydown = null;
    if (o.warna) document.body.setAttribute("data-warna", o.warna);
    else document.body.removeAttribute("data-warna");
    root.innerHTML = '<div class="app' + (o.kolom ? " app-" + o.kolom : "") + '"' + (o.tepi ? ' data-tepi="' + o.tepi + '"' : "") + ">" + html + "</div>";
    window.scrollTo(0, 0);
  }

  // focusTitle memindahkan fokus ke judul layar baru agar dibacakan pembaca layar.
  function focusTitle() {
    var h = root.querySelector("h1");
    if (!h) return;
    h.setAttribute("tabindex", "-1");
    h.focus({ preventScroll: true });
  }

  function alertBox(msg, kind) {
    var cls = kind === "ok" ? " pesan-ok" : kind === "warn" ? " pesan-ingat" : "";
    return '<div class="pesan' + cls + '" role="alert">' + icon(kind === "ok" ? "cek" : "ingat", 24) + "<div>" + esc(msg) + "</div></div>";
  }

  function loadingBox(text) {
    return '<div class="muat" role="status"><div class="isi-jajar" aria-hidden="true"><span></span><span></span><span></span><span></span><span></span></div>' + esc(text) + "</div>";
  }

  function errorBox(text) {
    return '<div class="muat">' + alertBox(text) + '<button type="button" data-act="retry" class="tb tb-putih tb-kecil">Muat ulang</button></div>';
  }

  // digits menulis angka satu karakter per kotak. Lebar kotaknya diatur CSS
  // lewat data-n supaya nilai seperti 69,23 tetap muat.
  function digits(text, cls) {
    text = String(text);
    return '<span class="angka' + (cls ? " " + cls : "") + '" data-n="' + text.length + '" role="img" aria-label="' + esc(text) + '">' + text.split("").map(function (c) {
      return '<span aria-hidden="true"' + (c === "," ? ' class="koma"' : "") + ">" + esc(c) + "</span>";
    }).join("") + "</span>";
  }

  function examNoBoxes(no) {
    return '<span class="nomor-kotak mono" role="img" aria-label="' + esc(no) + '">' + String(no || "").split("").map(function (c) { return '<span aria-hidden="true">' + esc(c) + "</span>"; }).join("") + "</span>";
  }

  // bindCells mengatur isian kotak per huruf (.kh). Teks yang lebih panjang
  // dari jumlah kotak, atau huruf yang harus bersambung seperti Arab, memakai
  // kotak isian biasa.
  function bindCells(input) {
    var box = input.parentNode;
    var n = +box.getAttribute("data-n");
    function fit() { box.classList.toggle("polos", input.value.length > n || /[^\u0000-\u024f\u2000-\u22ff]/.test(input.value)); }
    input.addEventListener("input", fit);
    fit();
  }

  // Lembar dialog
  var sheets = [];

  // openSheet membuka lembar dialog di atas layar. Escape dan ketukan di luar
  // lembar menutupnya, lalu fokus kembali ke elemen sebelumnya.
  // o.title: id judul; o.cls dan o.inner: gaya lapis dan lembar; o.focus:
  // selektor fokus awal; o.onClose(nilai) dipanggil sekali saat ditutup.
  function openSheet(html, o) {
    var prev = document.activeElement;
    var m = document.createElement("div");
    m.className = "lapis notranslate" + (o.cls ? " " + o.cls : "");
    m.setAttribute("translate", "no");
    m.innerHTML = '<div class="lembar' + (o.inner ? " " + o.inner : "") + '" role="' + (o.role || "dialog") + '" aria-modal="true" aria-labelledby="' + o.title + '">' + html + "</div>";
    var sh = {
      el: m,
      close: function (v, quiet) {
        var i = sheets.indexOf(sh);
        if (i < 0) return;
        sheets.splice(i, 1);
        m.remove();
        document.body.classList.toggle("terkunci", sheets.length > 0);
        if (!quiet && prev && prev.focus && document.body.contains(prev)) prev.focus({ preventScroll: true });
        if (o.onClose) o.onClose(v);
      },
    };
    m.addEventListener("click", function (e) { if (e.target === m) sh.close(); });
    document.body.appendChild(m);
    sheets.push(sh);
    document.body.classList.add("terkunci");
    var f = (o.focus && m.querySelector(o.focus)) || m.querySelector("button, input");
    if (f) f.focus({ preventScroll: true });
    return sh;
  }

  function closeSheets() {
    sheets.slice().reverse().forEach(function (sh) { sh.close(undefined, true); });
  }

  document.addEventListener("keydown", function (e) {
    var sh = sheets[sheets.length - 1];
    // Layar penutup (layar penuh, terjemahan) ada di atas lembar.
    if (!sh || document.getElementById("ex-fs") || document.getElementById("ex-tr")) return;
    if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); sh.close(); return; }
    if (e.key !== "Tab") return;
    var f = sh.el.querySelectorAll("button:not([disabled]), input:not([disabled]), a[href]");
    if (!f.length) return;
    var first = f[0], last = f[f.length - 1];
    if (!sh.el.contains(document.activeElement)) { e.preventDefault(); first.focus(); }
    else if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus(); }
    else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus(); }
  }, true);

  // confirmBox menanyakan satu hal; hasilnya true bila disetujui. Fokus awal
  // di "Batal" supaya Enter tidak langsung menjalankan aksinya.
  // single: pemberitahuan dengan satu tombol. okClass: gaya tombol setuju.
  function confirmBox(title, body, okLabel, okClass, single) {
    return new Promise(function (resolve) {
      var sh = openSheet('<h1 id="ex-cf">' + esc(title) + '</h1><div class="lembar-teks">' + body + "</div>" +
        '<div class="tb-pasang">' + (single ? "" : '<button type="button" data-v="0" class="tb tb-putih">Batal</button>') +
        '<button type="button" data-v="1" class="tb ' + (okClass || "") + '">' + esc(okLabel) + "</button></div>",
        { title: "ex-cf", role: "alertdialog", focus: single ? '[data-v="1"]' : '[data-v="0"]', onClose: function (v) { resolve(v === true); } });
      sh.el.addEventListener("click", function (e) {
        var b = e.target.closest("[data-v]");
        if (b) sh.close(b.getAttribute("data-v") === "1");
      });
    });
  }

  // infoBox menampilkan pesan yang menghalangi aksi siswa (bukan pita).
  function infoBox(title, body) { return confirmBox(title, body, "Mengerti", "", true); }

  // Login

  // nalarGrid menggambar kisi nama lembar jawaban dengan kata NALAR terisi.
  // kosong: kisinya saja, untuk diisi pensil di layar tunggu.
  function nalarGrid(kosong) {
    var abc = "ABCDEFGHIJKLMNOPQR", h = "";
    "NALAR".split("").forEach(function (c, i) {
      var y = 29 * i;
      if (kosong) c = "";
      h += '<rect x="1" y="' + (y + 1) + '" width="21" height="21" fill="#fff" stroke="var(--tinta)" stroke-width="2"/>' +
        '<text x="11.5" y="' + (y + 17) + '" text-anchor="middle" font-size="15" font-weight="800" fill="var(--pensil)">' + c + "</text>";
      for (var k = 0; k < abc.length; k++) {
        var x = (40 + 17.6 * k).toFixed(1);
        h += abc[k] === c
          ? '<circle cx="' + x + '" cy="' + (y + 11.5) + '" r="8" fill="var(--pensil)"/>'
          : '<circle cx="' + x + '" cy="' + (y + 11.5) + '" r="7" fill="#fff" stroke="var(--tinta)" stroke-width="1.2"/><text x="' + x + '" y="' + (y + 14.8) + '" text-anchor="middle" font-size="9" font-weight="700" fill="var(--tinta)">' + abc[k] + "</text>";
      }
    });
    return '<svg class="lg-kisi mono" role="img" aria-label="Kata Nalar diisi pada kisi nama lembar jawaban" viewBox="0 0 350 140" width="350" height="140">' + h + "</svg>";
  }

  // nalarSheet: kisi yang sama untuk layar lebar, satu kolom untuk satu huruf
  // seperti lembar jawaban sungguhan. Kolomnya sengaja lebih dari lebar panel.
  function nalarSheet(kosong) {
    var abc = "ABCDEFGHIJKLMNOPQR", h = "", isi = "";
    for (var k = 0; k < 26; k++) {
      var c = (!kosong && "NALAR"[k]) || "", x = 22 + 44 * k;
      h += '<rect x="' + (x - 18) + '" y="1.5" width="36" height="42"/>';
      if (c) isi += '<rect x="' + (x - 18) + '" y="1.5" width="36" height="42" fill="#fff"/><text x="' + x + '" y="32" font-size="27" font-weight="800" fill="var(--pensil)">' + c + "</text>";
      for (var i = 0; i < abc.length; i++) {
        var y = 76 + 40 * i;
        if (abc[i] === c) isi += '<circle cx="' + x + '" cy="' + y + '" r="16" fill="#fff"/>';
        else h += '<circle cx="' + x + '" cy="' + y + '" r="14"/><text x="' + x + '" y="' + (y + 5) + '" font-size="14">' + abc[i] + "</text>";
      }
    }
    return '<div class="lg-lembar" aria-hidden="true"><svg class="mono" viewBox="0 0 1144 774" text-anchor="middle"><g class="lg-kosong">' + h + "</g>" + isi + "</svg></div>";
  }

  var LOGIN_TEXT = {
    LOGIN_FAILED: "Nomor ujian atau password salah. Cocokkan lagi dengan kartu ujianmu.",
    INACTIVE: "Akunmu sedang nonaktif. Minta pengawas mengaktifkannya.",
    TOO_MANY: "Terlalu banyak percobaan. Tunggu beberapa menit, lalu coba lagi.",
    NETWORK: "Koneksi ke server terputus. Periksa jaringan, lalu coba lagi.",
  };

  function wait(ms) { return new Promise(function (ok) { setTimeout(ok, ms); }); }

  function postLogin(no, pw) {
    var dev = deviceInfo();
    return api("POST", "/login", { exam_no: no, password: pw, device_id: dev.id, device_os: dev.os, device_name: dev.name });
  }

  function enter(r) {
    S.user = { exam_no: r.exam_no, name: r.name };
    sessionStorage.setItem("nalar_user", JSON.stringify(S.user));
    showSchedules(null, "jadwal", hashSchedule());
  }

  // sendLogin mengirim nomor dan password; bila diterima, langsung ke jadwal.
  // Antrean yang pendek ditunggu di layar yang sama.
  function sendLogin(no, pw) {
    return postLogin(no, pw).then(function (r) {
      if (r.ok) enter(r);
      if (r.code === "QUEUED" && r.wait_ms <= 3000) return wait(r.wait_ms + Math.random() * 300).then(function () { return sendLogin(no, pw); });
      return r;
    });
  }

  function loginHead(kosong) {
    var c = S.config;
    return '<header class="lg-atas' + (kosong ? " an-atas" : "") + '"><div class="lg-sekolah">' +
      (c.school_logo ? '<img src="' + esc(c.school_logo) + '" alt="" width="48" height="48">' : "") +
      '<div><p class="lg-nama">' + esc(c.school_name || "Nalar CBT") + "</p>" +
      '<p class="lg-kota">' + esc(c.school_city || (c.school_name ? "" : "Ujian berbasis komputer")) + "</p></div></div>" +
      nalarGrid(kosong) + nalarSheet(kosong) + (kosong ? '<p class="an-kata" aria-hidden="true"></p>' : "") + "</header>";
  }

  function showLogin(err, no) {
    stopLoops();
    S.user = null;
    var c = S.config;
    paint(loginHead() +
      '<main class="lg-isi"><h1>Masuk ke ujian</h1>' +
      '<p class="lg-sambut">' + esc(c.welcome_text || "Selamat datang. Kerjakan dengan tenang dan jujur.") + "</p>" +
      '<div data-role="err">' + (err ? alertBox(err) : "") + "</div>" +
      '<form data-form="login" autocomplete="off" novalidate>' +
      '<div><label class="label" for="exam_no">Nomor ujian</label><div class="kh" data-n="12">' +
      '<input id="exam_no" name="exam_no" value="' + esc(no || "") + '" autocomplete="username" autocapitalize="characters" autocorrect="off" spellcheck="false"></div></div>' +
      '<div><label class="label" for="password">Password</label><div class="sandi">' +
      '<input id="password" name="password" type="password" autocomplete="current-password" autocapitalize="none" autocorrect="off" spellcheck="false">' +
      '<button type="button" data-act="togglepw" aria-pressed="false" aria-label="Lihat password">Lihat</button></div></div>' +
      '<button type="submit" class="tb">Masuk</button></form>' +
      '<p class="lg-kaki">Nomor dan password ada di kartu ujianmu. Kartu hilang? Tanyakan ke pengawas ruangan.<br>Nalar CBT ' + esc(root.dataset.version || "") + "</p></main>",
      { kolom: "masuk" });
    var f = root.querySelector("[data-form=login]");
    var box = root.querySelector("[data-role=err]");
    var btn = f.querySelector("button[type=submit]");
    bindCells(f.exam_no);
    f.querySelector("[data-act=togglepw]").addEventListener("click", function (e) {
      var show = f.password.type === "password";
      f.password.type = show ? "text" : "password";
      e.currentTarget.textContent = show ? "Tutup" : "Lihat";
      e.currentTarget.setAttribute("aria-pressed", show ? "true" : "false");
    });
    function fail(text, mark) {
      box.innerHTML = alertBox(text);
      f.classList.toggle("is-galat", !!mark);
    }
    f.addEventListener("submit", function (e) {
      e.preventDefault();
      if (btn.disabled) return;
      var exam = f.exam_no.value.trim(), pw = f.password.value;
      if (!exam || !pw) {
        fail(!exam ? "Isi nomor ujian dulu. Nomornya ada di kartu ujianmu." : "Isi password dulu. Password ada di kartu ujianmu.");
        (exam ? f.password : f.exam_no).focus();
        return;
      }
      btn.disabled = true;
      btn.textContent = "Memeriksa…";
      sendLogin(exam, pw).then(function (r) {
        if (r.ok) return;
        if (r.code === "QUEUED") { showQueue(exam, pw, r); return; }
        if (DEVICE_TEXT[r.code]) { showDevice(r.code, exam, pw); return; }
        btn.disabled = false;
        btn.textContent = "Masuk";
        fail(LOGIN_TEXT[r.code] || r.error || "Gagal masuk. Coba lagi.", r.code === "LOGIN_FAILED");
        if (r.code === "LOGIN_FAILED") f.password.select();
      });
    });
    if (window.matchMedia && window.matchMedia("(hover: hover)").matches) (no ? f.password : f.exam_no).focus();
  }

  // Layar tunggu login

  var QUEUE_TEXT = {
    tunggu: ["Tunggu giliranmu", "Kamu masuk otomatis saat giliranmu tiba. Jangan tutup halaman ini."],
    dekat: ["Sebentar lagi", "Siapkan dirimu. Kamu masuk otomatis."],
    putus: ["Koneksi terputus", "Tempatmu di antrean masih disimpan. Periksa jaringanmu, halaman ini mencoba lagi sendiri."],
  };

  function waitText(sec) {
    if (sec > 90) return "Sekitar " + Math.round(sec / 60) + " menit";
    return sec > 5 ? "Sekitar " + Math.ceil(sec / 5) * 5 + " detik" : "Beberapa detik";
  }

  // rollDigits mengganti angka antrean; angka lama bergulir ke atas.
  function rollDigits(box, n) {
    var s = String(n), still = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    if (box.dataset.n === s) return;
    if (box.children.length !== s.length) {
      box.innerHTML = s.split("").map(function (c) { return "<span><b>" + c + "</b></span>"; }).join("");
    } else {
      s.split("").forEach(function (c, i) {
        var cell = box.children[i], old = cell.lastElementChild, b = document.createElement("b");
        if (old.textContent === c) return;
        while (cell.firstChild !== old) cell.removeChild(cell.firstChild);
        b.textContent = c;
        cell.appendChild(b);
        if (still || !b.animate) { old.remove(); return; }
        old.animate([{ transform: "none" }, { transform: "translateY(-100%)" }], { duration: 260, easing: "ease-in-out", fill: "forwards" });
        b.animate([{ transform: "translateY(100%)" }, { transform: "none" }], { duration: 260, easing: "ease-in-out" }).onfinish = function () { old.remove(); };
      });
    }
    box.dataset.n = s;
  }

  // showQueue menahan login sampai giliran siswa tiba, lalu masuk sendiri.
  // Password hanya disimpan di memori halaman ini. r: jawaban QUEUED.
  function showQueue(no, pw, r) {
    stopLoops();
    paint(loginHead(true) +
      '<main class="lg-isi an-isi"><div role="status"><h1></h1><p class="lg-sambut"></p></div>' +
      '<div class="an-baris"><div class="an-kotak mono"></div><p class="an-lama"><span></span><strong></strong></p></div>' +
      '<div class="an-garis" aria-hidden="true">' + new Array(25).join("<i></i>") + "</div>" +
      '<button type="button" data-act="retry" class="tb" hidden>Coba sekarang</button>' +
      '<p class="an-aman">Waktu ujianmu belum berjalan. Hitungannya mulai saat kamu menekan <b>Mulai</b>.</p>' +
      '<div class="lg-kaki"><span>Nomor ujian <b class="mono">' + esc(r.exam_no) + '</b></span><button type="button" data-act="change" class="tb-teks">Ganti nomor ujian</button></div></main>',
      { kolom: "masuk" });
    function q(s) { return root.querySelector(s); }
    var box = q(".an-kotak"), eta = q(".an-lama strong"), bars = q(".an-garis").children;
    var art = window.NalarAntre ? window.NalarAntre.buka(q(".lg-atas")) : null;
    // first: jarak saat mulai mengantre; shown: angka di layar, tidak pernah naik.
    var first = r.ahead, shown = r.ahead, rate = r.ahead / r.wait_ms, t0 = Date.now(), seen = t0, ahead = r.ahead;
    var mode = "", fails = 0, busy = false, over = false, timer = 0, lock = null;

    function setMode(m) {
      if (mode === m) return;
      mode = m;
      q("h1").textContent = QUEUE_TEXT[m][0];
      q(".lg-sambut").textContent = QUEUE_TEXT[m][1];
      q(".an-isi").classList.toggle("an-putus", m === "putus");
      q("[data-act=retry]").hidden = m !== "putus";
      eta.hidden = m === "putus";
      q(".an-lama span").textContent = m === "putus" ? "saat terakhir tersambung" : "siswa di depanmu";
      if (!art) return;
      art.laju(m === "dekat" ? 1.5 : 1);
      art.atur(m === "putus" ? "tidur" : "tulis");
    }

    // draw menurunkan angka di antara dua jawaban server.
    function draw() {
      if (mode === "putus") return;
      shown = Math.max(1, Math.min(shown, Math.ceil(ahead - rate * (Date.now() - seen))));
      rollDigits(box, shown);
      eta.textContent = waitText(shown / rate / 1000);
      var on = Math.round(bars.length * (1 - shown / first));
      for (var i = 0; i < bars.length; i++) bars[i].classList.toggle("isi", i < on);
      setMode(shown / rate < 4000 ? "dekat" : "tunggu");
    }

    function update(a) {
      ahead = a.ahead;
      seen = Date.now();
      // Laju nyata dipakai bila server lebih lambat dari perkiraannya.
      if (seen - t0 > 4000) rate = Math.min(a.ahead / a.wait_ms, Math.max(first - ahead, 1) / (seen - t0)) || rate;
      fails = 0;
      if (mode === "putus") mode = "";
      draw();
      next();
    }

    // next menjadwalkan pertanyaan berikutnya: makin dekat makin sering.
    function next() {
      var left = Math.max(0, ahead / rate - (Date.now() - seen));
      var ms = left < 1500 ? left + 100 : Math.max(1500, Math.min(10000, left / 2));
      clearTimeout(timer);
      timer = setTimeout(left < 1500 ? login : ask, ms * (0.9 + Math.random() * 0.2));
    }

    function failed() {
      if (over) return;
      fails++;
      if (fails > 1 || navigator.onLine === false) setMode("putus");
      clearTimeout(timer);
      timer = setTimeout(ask, Math.min(8000, 1500 * fails) * (0.8 + Math.random() * 0.4));
    }

    function ask() {
      if (busy || over) return;
      busy = true;
      Promise.race([api("POST", "/antrean", { exam_no: r.exam_no }), wait(12000)]).then(function (a) {
        busy = false;
        if (S.queue !== me) return;
        if (!a || !a.ok) { failed(); return; }
        if (a.ahead > 0) { update(a); return; }
        login();
      });
    }

    function login() {
      if (busy || over) return;
      busy = true;
      clearTimeout(timer);
      postLogin(no, pw).then(function (a) {
        busy = false;
        if (S.queue !== me) return;
        if (a.code === "QUEUED") { update(a); return; }
        if (a.ok) { done(a); return; }
        if (a._status === 0 || a._status >= 500) { failed(); return; }
        if (DEVICE_TEXT[a.code]) { stopLoops(); showDevice(a.code, no, pw); return; }
        showLogin((LOGIN_TEXT[a.code] || a.error || "Gagal masuk. Coba lagi.") + (a.code === "LOGIN_FAILED" ? " Kamu tidak perlu mengantre lagi." : ""), no);
      });
    }

    // done: login diterima. Sejak ini tidak ada permintaan antrean lagi.
    function done(a) {
      var opened = false;
      over = true;
      function open(reveal) {
        if (!opened) enter(a);
        opened = true;
        if (reveal) reveal();
      }
      if (!art) { open(); return; }
      clearInterval(tick);
      art.giliran().then(open, function () { open(); });
      setTimeout(open, 2500); // animasi tidak boleh menahan siswa
    }

    function wake() { if (!document.hidden) { keepOn(); ask(); } }
    // Layar HP dijaga tetap menyala supaya siswa bisa masuk otomatis.
    function keepOn() {
      if (!navigator.wakeLock || lock) return;
      navigator.wakeLock.request("screen").then(function (l) {
        if (S.queue !== me) { l.release(); return; }
        lock = l;
        l.addEventListener("release", function () { lock = null; });
      }).catch(function () { /* ditolak saat baterai hemat */ });
    }

    var tick = setInterval(draw, 1000);
    var me = S.queue = {
      stop: function () {
        S.queue = null;
        clearInterval(tick);
        clearTimeout(timer);
        document.removeEventListener("visibilitychange", wake);
        window.removeEventListener("online", ask);
        window.removeEventListener("offline", failed);
        if (art) art.henti();
        if (lock) lock.release();
      },
    };
    document.addEventListener("visibilitychange", wake);
    window.addEventListener("online", ask);
    window.addEventListener("offline", failed);
    root.onclick = function (e) {
      if (e.target.closest("[data-act=change]")) showLogin();
      if (e.target.closest("[data-act=retry]")) ask();
    };
    keepOn();
    draw();
    next();
    focusTitle();
  }

  // DEV: sebutan perangkat siswa di teks layar.
  var DEV = /Android|iPhone|iPad|Mobile/i.test(navigator.userAgent || "") ? "HP" : "perangkat";

  var DEVICE_TEXT = {
    DEVICE_UNVERIFIED: [DEV === "HP" ? "HP ini belum diverifikasi" : "Perangkat ini belum diverifikasi", "Pengawas perlu menyetujui " + DEV + " ini satu kali. Setelah disetujui, tekan Coba lagi."],
    ALREADY_LOGGED_IN: ["Akunmu masih masuk di perangkat lain", "Keluar dulu dari perangkat itu, atau minta pengawas mereset login-mu."],
    BROWSER_DENIED: ["Browser ini tidak bisa dipakai ujian", "Buka ujian dengan browser yang ditentukan sekolah. Pengawas bisa membantu memasangnya."],
  };

  // showDevice: login ditolak karena perangkatnya, bukan karena password.
  function showDevice(code, no, pw) {
    var t = DEVICE_TEXT[code], dev = deviceInfo();
    paint('<main class="layar"><span class="bulat-ikon" aria-hidden="true">' + icon("hp", 40) + "</span>" +
      '<h1>' + esc(t[0]) + '</h1><p class="layar-teks">' + esc(t[1]) + "</p>" +
      '<section class="panel pr-panel"><h2>Tunjukkan ke pengawas</h2><dl><dt>Nomor ujian</dt><dd>' + examNoBoxes(no.toUpperCase()) + "</dd>" +
      "<dt>Perangkat</dt><dd>" + esc(dev.name) + "</dd></dl></section>" +
      '<div data-role="err" role="status"></div>' +
      '<div class="layar-kaki"><button type="button" data-act="again" class="tb">Coba lagi</button>' +
      '<button type="button" data-act="change" class="tb tb-putih">Ganti nomor ujian</button></div></main>',
      { kolom: "kecil", tepi: "pensil" });
    focusTitle();
    root.onclick = function (e) {
      if (e.target.closest("[data-act=change]")) { showLogin(); return; }
      var b = e.target.closest("[data-act=again]");
      if (!b) return;
      b.disabled = true;
      b.textContent = "Memeriksa…";
      sendLogin(no, pw).then(function (r) {
        if (r.ok) return;
        if (r.code === "QUEUED") { showQueue(no, pw, r); return; }
        if (r.code !== code && DEVICE_TEXT[r.code]) { showDevice(r.code, no, pw); return; }
        if (r.code !== code && r._status !== 0) { showLogin(LOGIN_TEXT[r.code] || r.error, no); return; }
        b.disabled = false;
        b.textContent = "Coba lagi";
        root.querySelector("[data-role=err]").innerHTML = alertBox(r._status === 0 ? LOGIN_TEXT.NETWORK : "Belum bisa masuk. Tunggu pengawas selesai, lalu coba lagi.", "warn");
      });
    };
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

  // askLogout meminta kode keluar dari pengawas, atau konfirmasi saja bila
  // sekolah tidak memakai kode. Hasilnya kode, atau null bila batal.
  function askLogout(err) {
    var useCode = !!S.config.logout_code;
    var note = S.tick ? " Waktu ujian tetap berjalan." : "";
    return new Promise(function (resolve) {
      var sh = openSheet('<h1 id="ex-out">Keluar dari akunmu?</h1><p class="lembar-teks">' +
        (useCode ? "Minta kode keluar ke pengawas. Tanpa kode, kamu tetap masuk di " + DEV + " ini." : "Untuk masuk lagi kamu perlu nomor ujian dan password.") + note + "</p>" +
        '<form autocomplete="off" novalidate>' +
        (err ? alertBox(err) : "") +
        (useCode ? '<label class="label" for="ex-kode">Kode keluar</label><input id="ex-kode" name="code" class="lembar-kode" autocomplete="off" autocapitalize="none" spellcheck="false">' : "") +
        '<div class="tb-pasang"><button type="button" data-v="0" class="tb tb-putih">Batal</button><button type="submit" class="tb tb-gelap">Keluar</button></div></form>',
        { title: "ex-out", focus: useCode ? "input" : '[data-v="0"]', onClose: function (v) { resolve(typeof v === "string" ? v : null); } });
      var f = sh.el.querySelector("form");
      f.addEventListener("submit", function (e) {
        e.preventDefault();
        if (useCode && !f.code.value.trim()) { f.code.focus(); return; }
        sh.close(useCode ? f.code.value.trim() : "");
      });
      f.querySelector('[data-v="0"]').addEventListener("click", function () { sh.close(); });
    });
  }

  function logout(err) {
    askLogout(err).then(function (code) {
      if (code === null) return;
      // Jawaban dikirim dulu selagi sesi login masih ada; setelah /logout
      // server menolaknya.
      flushAll().then(flushQueue).then(function () {
        var left = Object.keys(readQueue()).length;
        if (!left) return true;
        return confirmBox("Ada jawaban yang belum terkirim",
          "<p>" + left + " jawaban masih tersimpan di " + DEV + " ini dan baru terkirim saat kamu masuk lagi di sini. Sebaiknya tunggu koneksi kembali dulu.</p>",
          "Tetap keluar", "tb-gelap");
      }).then(function (go) {
        if (!go) return;
        api("POST", "/logout", { code: code }).then(function (r) {
          if (r && !r.ok && r.code === "LOGOUT_CODE") { logout("Kode keluar salah. Tanyakan lagi ke pengawas."); return; }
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
  function dot(t) { return String(t || "").replace(":", "."); }

  // dayLabel: "Selasa, 22 Desember"; tahun ditulis bila bukan tahun ini.
  function dayLabel(d) {
    if (isNaN(d)) return "Tanpa tanggal";
    var o = { weekday: "long", day: "numeric", month: "long" };
    if (d.getFullYear() !== new Date(serverNow()).getFullYear()) o.year = "numeric";
    return d.toLocaleDateString("id-ID", o);
  }

  function accountBar() {
    var u = S.user || {}, c = S.config;
    return '<header class="akun"><p class="akun-sekolah">' + (c.school_logo ? '<img src="' + esc(c.school_logo) + '" alt="" width="44" height="44">' : "") + "<span>" + esc(c.school_name || "Nalar CBT") + "</span></p>" +
      '<div><p class="akun-nama">' + esc(u.name || "Peserta") + '</p><p class="akun-no mono">' + esc(u.exam_no || "") + "</p></div>" +
      '<button type="button" data-act="logout" class="tb-keluar">' + icon("keluar", 20) + "Keluar</button></header>";
  }

  function tabsHtml(active) {
    function tab(id, label) {
      return '<button type="button" role="tab" id="ex-tab-' + id + '" data-tab="' + id + '" aria-controls="ex-tabbody" aria-selected="' + (active === id) + '" tabindex="' + (active === id ? "0" : "-1") + '">' + label + "</button>";
    }
    return '<div class="tabs" role="tablist" aria-label="Ujian">' + tab("jadwal", "Jadwal") + tab("hasil", "Hasil") + "</div>";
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

  function canOpen(s) {
    var st = scheduleState(s);
    return st === "ready" || st === "resume" || st === "retake";
  }

  function facts(list) {
    return list.filter(function (f) { return f[1]; }).map(function (f) { return "<div><dt>" + esc(f[0]) + "</dt><dd>" + esc(f[1]) + "</dd></div>"; }).join("");
  }

  function openLink(s, label, cls) {
    return '<a class="tb ' + cls + '" href="#jadwal-' + esc(s.id) + '" data-open-sch="' + esc(s.id) + '">' + label + '<span class="sr"> ' + esc(s.name) + "</span></a>";
  }

  // scheduleCard: jadwal yang bisa dikerjakan sekarang. Token dan tombol
  // mulai ada di layar detailnya.
  function scheduleCard(s) {
    var state = scheduleState(s);
    if (state === "retake") {
      var rt = s.retake || {};
      return '<article class="kt kt-ulang sudut"><h3>' + esc(s.name) + '</h3><p class="kt-kecil">' + esc(s.event_name) + ", " + s.duration_min + " menit</p>" +
        '<div class="kt-nilai">' + (rt.score != null ? '<div class="is-merah">Nilaimu' + digits(fmtScore(rt.score), "is-merah") + "</div>" : "") +
        "<div>Batas lulus" + digits(fmtScore(rt.kkm)) + "</div></div>" +
        '<p class="kt-sisa">' + (rt.max_retakes ? "Sisa kesempatan: " + (rt.tries_left || 0) + " kali" : "Kesempatan mengulang tidak dibatasi") + "</p>" +
        openLink(s, "Kerjakan ulang", "") + "</article>";
    }
    var run = state === "resume";
    var label = !run ? "Siap dikerjakan" : s.status === "paused" ? "Dijeda pengawas" : s.status === "transition" ? "Pindah bagian" : "Sedang dikerjakan";
    return '<article class="kt sudut' + (run ? " kt-jalan" : "") + '"><div class="kt-atas"><span class="kt-jam mono">' + esc(dot(s.start_time)) + '</span><span class="lencana">' + label + "</span></div>" +
      "<h3>" + esc(s.name) + "</h3>" +
      (run
        ? '<p class="kt-teks">' + (s.status === "paused" ? "Waktumu berhenti selama ujian dijeda." : "Waktumu tetap berjalan.") + " Jawaban sebelumnya sudah tersimpan.</p>" + openLink(s, "Lanjutkan", "tb-gelap")
        : '<dl class="kt-fakta">' + facts([["Durasi", s.duration_min + " menit"], ["Ruang", s.room_name], ["Sesi", s.session_name], ["Bagian", s.part_count > 1 ? String(s.part_count) : ""]]) + "</dl>" + openLink(s, "Mulai", "tb-terang")) +
      "</article>";
  }

  // scheduleRow: jadwal yang belum bisa dibuka, dengan sebabnya.
  function scheduleRow(s) {
    var info = {
      waiting: ["jam", "Menunggu dibuka pengawas"],
      other: ["jam", "Sedang dibuka untuk " + s.open_session + "." + (s.session_name ? " Kamu di " + s.session_name + "." : "")],
      blocked: ["ingat", "Terblokir. Hubungi pengawas."],
      locked: ["kunci", "Terkunci. " + (s.locked_by || "")],
    }[scheduleState(s)];
    return '<li class="br"><span class="br-jam mono">' + esc(dot(s.start_time) || "-") + "</span><div><h3>" + esc(s.name) + "</h3>" +
      '<p class="br-ket">' + esc([s.duration_min + " menit", s.room_name].filter(Boolean).join(", ")) + "</p>" +
      '<p class="br-status' + (info[0] === "ingat" ? " is-merah" : "") + '">' + icon(info[0], 20) + "<span>" + esc(info[1]) + "</span></p></div></li>";
  }

  // showScheduleDetail adalah layar detail satu jadwal: rincian ujian, isian
  // token (bila wajib dan belum mulai), dan tombol mulai atau lanjutkan.
  function showScheduleDetail(s) {
    stopLoops();
    S.tab = "detail";
    var retake = scheduleState(s) === "retake";
    var fresh = s.status === "not_started" || retake;
    var needToken = s.use_token && fresh && !retake;
    var rt = s.retake || {};
    var rows = [
      ["Kegiatan", s.event_name],
      ["Tempat", [s.room_name, s.session_name].filter(Boolean).join(", ")],
      ["Durasi", s.duration_min + " menit"],
      ["Jumlah bagian", s.part_count > 1 ? String(s.part_count) : ""],
      ["Boleh dikumpulkan", s.min_submit_min > 0 ? "setelah " + s.min_submit_min + " menit" : ""],
    ];
    if (retake) {
      rows.push(["Nilaimu", rt.score != null ? fmtScore(rt.score) : ""], ["Batas lulus", fmtScore(rt.kkm)],
        ["Percobaan berikutnya", triesText((rt.try_no || 1) + 1, rt.max_retakes)]);
    }
    var note = retake ? "Waktu mulai lagi dari awal dan soal diacak ulang. Nilai akhirmu adalah nilai tertinggi. " : "";
    note += "Waktu terus berjalan walau kamu menutup aplikasi. Setiap kali kamu keluar dari layar ujian akan tercatat.";
    if (S.config.fullscreen) note += " Ujian ini tampil layar penuh.";
    var label = retake ? "Kerjakan ulang" : fresh ? "Mulai ujian" : "Lanjutkan";
    var go = '<button type="submit" class="tb">' + label + "</button>";
    paint(accountBar() + '<header class="dt-kepala"><button type="button" data-act="back" class="kembali">' + icon("kiri", 28, 2.6) + "Jadwal</button></header>" +
      '<main class="dt-isi"><h1>' + esc(s.name) + '</h1><dl class="daftar-fakta">' + facts(rows) + '</dl><div class="dt-samping"><p class="dt-catatan">' + esc(note) + "</p>" +
      '<form data-form="start" class="dt-mulai' + (needToken ? " panel" : "") + '" autocomplete="off" novalidate>' +
      (needToken
        ? '<label class="label" for="det-token">Token dari pengawas</label><div class="kh" data-n="6" style="--n:6">' +
          '<input id="det-token" name="token" autocomplete="off" autocapitalize="characters" autocorrect="off" spellcheck="false" aria-describedby="det-err"></div>'
        : "") +
      '<p id="det-err" class="dt-galat" role="alert"></p>' + go + "</form></div></main>", { kolom: "detail" });
    var f = root.querySelector("[data-form=start]");
    var err = document.getElementById("det-err");
    var btn = f.querySelector("button[type=submit]");
    if (f.token) bindCells(f.token);
    if (f.token && window.matchMedia && window.matchMedia("(hover: hover)").matches) f.token.focus();
    else focusTitle();
    function fail(text) {
      btn.disabled = false;
      btn.textContent = label;
      err.innerHTML = icon("ingat", 20) + "<span>" + esc(text) + "</span>";
      if (f.token) {
        f.classList.add("is-galat");
        f.token.setAttribute("aria-invalid", "true");
        f.token.focus();
      }
    }
    root.onclick = function (e) {
      if (e.target.closest("[data-act=logout]")) { logout(); return; }
      if (!e.target.closest("[data-act=back]")) return;
      // Detail dibuka dari daftar: mundur di riwayat (popstate merender daftar).
      if (history.state && history.state.sch === s.id) history.back();
      else showSchedules(null, "jadwal");
    };
    f.addEventListener("submit", function (e) {
      e.preventDefault();
      if (btn.disabled) return;
      var tok = f.token ? f.token.value.replace(/\s+/g, "").toUpperCase() : "";
      if (f.token && tok.length < 6) { fail("Isi enam huruf atau angka token dulu."); return; }
      btn.disabled = true;
      btn.textContent = "Memproses…";
      err.innerHTML = "";
      f.classList.remove("is-galat");
      if (f.token) f.token.removeAttribute("aria-invalid");
      if (retake) {
        startRetake(s).then(function (r) { if (!r.ok && r._status !== 401) fail(r.error || "Gagal memulai ulang. Coba lagi."); });
        return;
      }
      if (S.config.fullscreen) enterFullscreen();
      api("POST", "/mulai", { schedule_id: s.id, token: tok }).then(function (r) {
        if (!r.ok && r.code === "ALREADY_SUBMITTED") { showSchedules({ text: r.error, kind: "ok" }); return; }
        if (!r.ok) {
          fail(r.code === "TOKEN_INVALID" ? "Token salah. Cek lagi huruf dan angkanya." : r.code === "TOKEN_EXPIRED" ? "Token sudah berganti. Minta token terbaru." : r.error || "Gagal memulai ujian. Coba lagi.");
          return;
        }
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
    return (S.list || []).filter(function (x) { return x.id === id && canOpen(x); })[0] || null;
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
    loadMath();
    if (!openId) clearHash();
    tab = tab === "hasil" ? "hasil" : "jadwal";
    S.tab = tab;
    S.listHtml = "";
    paint(accountBar() + tabsHtml(tab) + '<main id="ex-tabbody" class="jd" role="tabpanel" aria-labelledby="ex-tab-' + tab + '" aria-busy="true">' +
      loadingBox(tab === "hasil" ? "Memuat hasil ujian…" : "Memuat jadwal…") + "</main>", { kolom: "jadwal" });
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
    if (tab === "hasil") loadResults();
    else loadSchedules(msg, openId);
  }

  // loadSchedules mengisi daftar jadwal. Dipanggil ulang tiap 30 detik selama
  // ada yang ditunggu; daftar hanya digambar lagi bila isinya berubah.
  function loadSchedules(msg, openId) {
    function again() {
      S.refresh = setTimeout(function () { if (S.tab === "jadwal" && document.getElementById("ex-tabbody")) loadSchedules(msg); }, 30000);
    }
    api("GET", "/jadwal").then(function (r) {
      if (r._status === 401) { showLogin(); return; }
      var main = document.getElementById("ex-tabbody");
      if (!main || S.tab !== "jadwal") return;
      main.setAttribute("aria-busy", "false");
      if (!r.ok) {
        if (S.listHtml) again();
        else main.innerHTML = errorBox(r.error || "Gagal memuat jadwal");
        return;
      }
      // Jadwal yang sudah selesai ada di tab Hasil, kecuali yang harus
      // diulang sekarang.
      var all = r.schedules || [];
      var list = all.filter(function (s) { return s.retake_open || (s.status !== "submitted" && s.status !== "graded"); });
      // Masih harus mengulang: daftar hanya berisi jadwal yang diulang (dan
      // ujian yang sudah berjalan); jadwal lain dan tab Hasil disembunyikan
      // sampai nilai mencapai KKM atau kesempatan habis.
      var must = list.some(function (s) { return s.retake_open; });
      if (must) list = list.filter(function (s) { return scheduleState(s) !== "locked"; });
      list.sort(function (a, b) { return (b.retake_open ? 1 : 0) - (a.retake_open ? 1 : 0); });
      S.list = list;
      var app = root.firstElementChild;
      if (must) app.setAttribute("data-tepi", "merah");
      else if (!list.length) app.setAttribute("data-tepi", "garis");
      else app.removeAttribute("data-tepi");
      var tabs = root.querySelector(".tabs");
      if (tabs) tabs.hidden = must;

      var open = list.filter(canOpen), rest = list.filter(function (s) { return !canOpen(s); });
      var day = '<h2 class="jd-hari">' + esc(dayLabel(new Date(r.server_time || serverNow()))) + "</h2>";
      var html = msg ? alertBox(msg.text, msg.kind) : "";
      if (must) {
        html += '<div class="wajib-judul"><h1>Selesaikan ujian ini dulu</h1><p>Jadwal lain muncul lagi setelah kamu lulus atau kesempatanmu habis.</p></div>';
      } else if (!list.length) {
        html += '<div class="kosong"><div class="huruf-jajar" aria-hidden="true"><span>A</span><span>B</span><span>C</span><span>D</span><span>E</span></div>' + (all.length
          ? "<h1>Semua ujian hari ini sudah selesai</h1><p>Hasilnya ada di tab Hasil. Kalau ada jadwal baru, daftarnya muncul sendiri di sini.</p>" + '<button type="button" data-tab="hasil" class="tb tb-putih tb-kecil">Lihat hasil</button>'
          : "<h1>Belum ada ujian untukmu</h1><p>Daftar ini diperbarui sendiri, jadi tunggu saja di sini. Kalau seharusnya ada ujian hari ini, beri tahu pengawas.</p>") + "</div>";
      } else {
        html += '<h1 class="sr">Jadwal ujian</h1>' + day;
      }
      if (open.length) html += '<div class="jd-kini">' + open.map(scheduleCard).join("") + "</div>";
      if (rest.length) html += '<div class="jd-nanti">' + (open.length ? '<h2 class="jd-hari jd-lagi">' + (must ? "Jadwal lain" : "Setelah ini") + "</h2>" : "") + "<ul>" + rest.map(scheduleRow).join("") + "</ul></div>";
      main.classList.toggle("jd-dua", !!(open.length && rest.length && !must));
      main.classList.toggle("jd-wajib", must);
      if (html !== S.listHtml) {
        var at = document.activeElement && main.contains(document.activeElement) ? document.activeElement.getAttribute("data-open-sch") : "";
        main.innerHTML = html;
        S.listHtml = html;
        var back = at && main.querySelector('[data-open-sch="' + at + '"]');
        if (back) back.focus({ preventScroll: true });
      }
      if (openId) {
        var target = openSchedule(openId);
        if (target) { showScheduleDetail(target); return; }
        clearHash();
      }
      // Pengawas membuka sesi, atau menghentikan ulang otomatis, kapan saja.
      if (must || !list.length || rest.length) again();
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
        box.innerHTML = '<div class="kosong"><h1>Belum ada hasil</h1><p>Ujian yang sudah kamu kumpulkan muncul di sini.</p></div>';
        return;
      }
      // Kelompokkan per tanggal selesai; API sudah mengurutkan terbaru dulu.
      var groups = [], byDay = {};
      list.forEach(function (x) {
        var d = new Date(x.submitted_at || x.started_at);
        var key = isNaN(d) ? "-" : d.toDateString();
        if (!byDay[key]) { byDay[key] = { label: dayLabel(d), items: [] }; groups.push(byDay[key]); }
        byDay[key].items.push(x);
      });
      var hidden = list.some(function (x) { return !x.show_result; });
      box.innerHTML = '<h1 class="sr">Hasil ujian</h1>' + groups.map(function (g) {
        return '<section class="hs"><h2 class="jd-hari">' + esc(g.label) + "</h2><ul>" + g.items.map(resultRow).join("") + "</ul></section>";
      }).join("") + (hidden ? '<p class="hs-catatan">Beberapa nilai tidak ditampilkan di sini. Gurumu yang akan mengumumkannya.</p>' : "");
    });
  }

  function resultRow(x) {
    var side = !x.show_result
      ? '<p class="hs-status">' + icon("cek", 24) + "<span>Sudah terkirim</span></p>"
      : x.score == null
        ? '<p class="hs-status">' + icon("jam", 24) + "<span>Menunggu koreksi</span></p>"
        : '<div><span class="sr">Nilai </span>' + digits(fmtScore(x.score)) + "</div>";
    return "<li><div><h3>" + esc(x.name) + "</h3><p>" + esc(x.event_name) + "</p><p>" +
      (x.submitted_at ? "Dikumpulkan " + hhmm(x.submitted_at) : "Belum dikumpulkan") + "</p></div>" + side + "</li>";
  }

  function hhmm(iso) {
    var d = new Date(iso);
    if (isNaN(d)) return "";
    return String(d.getHours()).padStart(2, "0") + "." + String(d.getMinutes()).padStart(2, "0");
  }

  // Ujian
  // loadFail menampilkan galat muat ujian dengan tombol muat ulang. Soal tidak
  // ditampilkan supaya jawaban kosong tidak menimpa jawaban di server.
  function loadFail(text) {
    paint('<main class="layar"><h1 class="sedang">Soal belum bisa dibuka</h1><p class="layar-teks">' + esc(text) + "</p>" +
      '<p class="layar-teks">Jawaban yang sudah tersimpan tetap aman. Kalau terus gagal, panggil pengawas.</p>' +
      '<div class="layar-kaki"><button type="button" data-act="retry" class="tb">Muat ulang</button><button type="button" data-act="logout" class="tb-teks">Keluar dari akun</button></div></main>',
      { tepi: "merah" });
    focusTitle();
    root.onclick = function (e) {
      if (e.target.closest("[data-act=logout]")) { logout(); return; }
      if (e.target.closest("[data-act=retry]")) startExam();
    };
  }

  function startExam() {
    S.tab = "exam";
    loadMath();
    clearHash();
    paint('<main class="layar">' + loadingBox("Memuat soal…") + "</main>");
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
      S.moving = false;
      S.save = "";
      S.pita = {};
      S.audio = {};
      S.broadcastAt = "";
      S.polledAt = performance.now();
      mergeQueue();
      applyStatus(st, true);
      S.tick = setInterval(tick, 1000);
      S.poll = setInterval(function () {
        // Saat mengerjakan cukup sekitar 30 detik sekali. Layar jeda dan blokir menunggu pengawas, jadi tetap 15 detik.
        if (S.status === "in_progress" && !S.offline && performance.now() - S.polledAt < 16000) return;
        pollStatus();
      }, 15000);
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
        saveStatus("gagal", "Jawaban terakhir belum tersimpan. Pilih atau ketik jawabanmu lagi.");
        return;
      }
      var srv = (r.answers || []).filter(function (a) { return a.question_id === qid; })[0];
      if (!srv) {
        if (cur) cur.dirty = true;
        saveStatus("gagal", "Jawaban terakhir belum tersimpan. Pilih atau ketik jawabanmu lagi.");
        return;
      }
      // Kiriman ganda dengan versi yang sama: jawaban ini memang sudah tersimpan.
      if (srv.version === v) { saveStatus("ok"); return; }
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
      saveStatus("ok", (no ? "Jawaban soal " + no : "Satu jawaban") + " diganti dengan versi yang lebih baru dari server. Periksa lagi jawabanmu.");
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
      else if (!left) saveStatus("ok");
      else saveStatus("lokal", left + " jawaban belum diterima server. Dikirim ulang otomatis.");
    });
    return S.flushing;
  }

  // setOffline menandai koneksi terputus. Jawaban tetap disimpan di perangkat
  // dan dikirim flushQueue saat koneksi kembali.
  function setOffline(off) {
    S.offline = off;
    var el = document.getElementById("ex-net");
    if (!el) return;
    var n = Object.keys(readQueue()).length;
    if (off && n) saveStatus("lokal");
    var key = off ? "off" + n : "";
    if (el.dataset.k === key) return;
    el.dataset.k = key;
    el.hidden = !off;
    el.innerHTML = off ? '<div class="pita pita-gelap">' + icon("putus", 26) + "<div><b>Koneksi terputus</b><p>Terus kerjakan. " +
      (n ? n + " jawaban aman di " + DEV + " ini dan terkirim sendiri saat tersambung." : "Jawabanmu disimpan di " + DEV + " ini dan terkirim sendiri saat tersambung.") + "</p></div></div>" : "";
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
    ov.className = "tutup tutup-gelap notranslate";
    ov.setAttribute("translate", "no");
    ov.innerHTML = '<span class="siku"></span><span class="siku"></span><span class="siku"></span><span class="siku"></span>' +
      '<div class="app app-kecil"><div class="fs-isi" role="alertdialog" aria-modal="true" aria-labelledby="ex-fs-t"><h1 id="ex-fs-t">Ujian harus layar penuh</h1>' +
      '<p class="layar-teks">Soal ditutup sampai ujian tampil layar penuh. Setiap kali kamu keluar dari layar penuh akan tercatat.</p>' +
      '<button type="button" data-act="fs" class="tb tb-terang">' + icon("penuh", 22) + '<span>Buka layar penuh</span></button><p>Waktu ujian tetap berjalan.</p></div></div>';
    ov.addEventListener("click", function (e) {
      if (e.target.closest("[data-act=fs]")) enterFullscreen().then(checkFullscreen);
    });
    document.body.appendChild(ov);
    ov.querySelector("button").focus({ preventScroll: true });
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
    S.polledAt = performance.now();
    api("GET", "/status").then(function (st) {
      if (!S.tick) return; // sudah keluar dari layar ujian
      if (st._status === 401) { stopLoops(); showLogin("Login kamu sudah berakhir. Masuk lagi untuk melanjutkan."); return; }
      if (st._status === 0) { setOffline(true); return; }
      if (S.offline) setOffline(false);
      if (st.ok) applyStatus(st, false);
    });
  }

  // tickTransition memperbarui hitungan jeda antarbagian dan membuka
  // tombolnya setelah hitungan selesai.
  function tickTransition() {
    var btn = root.querySelector("[data-act=continue]");
    if (!btn || S.moving) return;
    var left = S.transitionEnd ? Math.ceil((S.transitionEnd - Date.now()) / 1000) : 0;
    var box = document.getElementById("ex-trans");
    if (box) {
      box.hidden = left <= 0;
      showTime(box.querySelector(".waktu-besar"), fmtTime(left));
    }
    btn.disabled = left > 0;
    btn.textContent = left > 0 ? "Tunggu hitungan selesai" : "Mulai Bagian " + (S.part + 1);
  }

  // showTime menulis waktu; data-n dipakai CSS mengecilkan angka yang panjang.
  function showTime(el, text) {
    if (!el || el.textContent === text) return;
    el.textContent = text;
    el.setAttribute("data-n", text.length);
  }

  // paintTimer menulis sisa waktu di semua tempat yang menampilkannya.
  function paintTimer(left) {
    var text = S.deadline ? fmtTime(left) : "--:--";
    var low = !!S.deadline && left <= 300;
    document.querySelectorAll("[data-timer]").forEach(function (el) {
      showTime(el, text);
      if (el.classList.contains("waktu")) el.classList.toggle("is-low", low);
    });
    var strip = document.getElementById("ex-low");
    if (!strip) return;
    var key = !low ? "" : left > 0 ? "low" : "end";
    if (strip.dataset.k === key) return;
    strip.dataset.k = key;
    strip.hidden = !low;
    strip.innerHTML = low ? '<div class="pita pita-merah">' + icon("jam", 26) + "<div>" + (key === "end"
      ? "<b>Waktu habis</b><p>Jawabanmu sedang dikumpulkan. Tunggu sebentar.</p>"
      : "<b>Kurang dari 5 menit lagi</b><p>Jawaban dikumpulkan otomatis saat waktu habis.</p>") + "</div></div>" : "";
  }

  function tick() {
    tickTransition();
    S.tickN = (S.tickN || 0) + 1;
    if (S.tickN % 10 === 0 && (S.offline || Object.keys(readQueue()).length)) flushQueue();
    updateSubmitLock();
    if (S.finishSheet) S.finishSheet.draw();
    if (!S.deadline) { paintTimer(0); return; }
    if (S.status === "paused") {
      // Waktu berhenti selama jeda; geser deadline agar sisa waktu tetap.
      S.deadline += Date.now() - (S.pauseTick || Date.now());
      S.pauseTick = Date.now();
    } else S.pauseTick = 0;
    var left = (S.deadline - Date.now()) / 1000;
    paintTimer(left);
    if (left <= 0 && !S.finishing && S.status !== "submitted" && S.status !== "paused" && Date.now() >= (S.finishRetryAt || 0)) {
      S.finishing = true;
      // Antrean offline ikut dikirim sebelum ujian ditutup; sisanya dilaporkan di layar selesai.
      flushAll().then(flushQueue).then(function () { return sendFinish({ auto: true }); }).then(function (r) {
        S.finishing = false;
        if (isFinished()) return;
        if (r.ok) { stopLoops(); showFinished(r); return; }
        S.finishRetryAt = Date.now() + 5000 + Math.random() * 5000;
        pollStatus();
      });
    }
  }

  // submitWait adalah sisa ms sampai ujian boleh dikumpulkan (0 = sudah boleh
  // atau tidak diketahui). Hanya berlaku di bagian terakhir (/selesai).
  function submitWait() {
    if (!S.submitOpenAt || !isLastPart()) return 0;
    return Math.max(0, S.submitOpenAt - serverNow());
  }

  // updateSubmitLock meredupkan tombol Kumpulkan sampai waktu minimal
  // tercapai. Tombol tetap bisa ditekan; finish() menjelaskan alasannya.
  function updateSubmitLock() {
    var locked = submitWait() > 0;
    document.querySelectorAll("[data-act=finish]").forEach(function (b) {
      if (locked) b.setAttribute("aria-disabled", "true"); else b.removeAttribute("aria-disabled");
    });
    var note = locked ? "Bisa dikumpulkan pukul " + hhmm(S.submitOpenAt) : "";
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
    if (S.status === "transition") transitionView(part);
    else if (S.status === "paused") pausedView();
    else if (S.status === "blocked") blockedView();
    else {
      paint(examLayout(part), { kolom: "ujian" });
      if (headSize) { headSize.disconnect(); headSize.observe(root.querySelector(".kepala")); }
    }
    bindExam();
    tick();
    drawPita();
    drawSave();
    setOffline(S.offline);
    if (S.status !== "in_progress") focusTitle();
    else if (part && part.questions && part.questions.length) renderQuestion();
  }

  var LEAVE_LINK = '<button type="button" data-act="logout" class="tb-teks">Keluar dari akun</button>';

  function transitionView(next) {
    var n = next && next.questions ? next.questions.length : 0;
    paint('<main class="layar"><div class="langkah" aria-hidden="true"><span>' + icon("cek", 30, 3) + "</span><i></i><span>" + (S.part + 1) + "</span></div>" +
      "<h1>Bagian " + S.part + ' selesai</h1><p class="layar-teks">Istirahat sebentar. Jawaban Bagian ' + S.part + " sudah dikunci dan tidak bisa dibuka lagi.</p>" +
      '<div id="ex-trans" class="pindah-waktu" hidden><p class="waktu-judul">Bagian ' + (S.part + 1) + ' dibuka dalam</p><p class="waktu-besar" role="timer"></p></div>' +
      '<p class="layar-teks">' + esc(next ? next.bank_name : "") + (n ? ", " + n + " soal" : "") + "</p>" +
      (S.deadline ? '<p>Sisa waktu ujian <b class="mono" data-timer></b> dan tetap berjalan.</p>' : "") +
      '<div id="ex-net" role="status" hidden></div>' +
      '<div class="layar-kaki"><button type="button" data-act="continue" class="tb tb-terang tb-garis" disabled></button></div></main>',
      { warna: "tinta", tepi: "putih" });
  }

  function pausedView() {
    paint('<main class="layar"><div class="jeda" aria-hidden="true"><i></i><i></i></div><h1 class="besar">Ujian dijeda pengawas</h1>' +
      '<p class="layar-teks">Jawabanmu aman. Soal terbuka lagi sendiri saat pengawas melanjutkan ujian.</p>' +
      (S.deadline ? '<div class="pindah-waktu"><p class="waktu-judul">Waktumu berhenti di</p><p class="waktu-besar" data-timer></p></div>' : "") +
      '<div class="layar-kaki">' + LEAVE_LINK + "</div></main>", { warna: "kuning", tepi: "pensil" });
  }

  function blockedView() {
    var u = S.user || {}, sch = S.schedule || {};
    var seat = [sch.room_name, sch.session_name].filter(Boolean).join(", ");
    paint('<main class="layar"><svg class="larang" viewBox="0 0 104 104" fill="none" stroke="currentColor" stroke-width="10" aria-hidden="true"><circle cx="52" cy="52" r="47"/><path d="M19 19L85 85"/></svg>' +
      '<h1 class="besar">Ujianmu diblokir</h1><p class="layar-teks">Kamu terlalu sering keluar dari layar ujian. Angkat tangan dan tunggu di tempatmu.</p>' +
      '<section class="bl-kartu"><h2>Tunjukkan ke pengawas</h2><p class="bl-nama">' + esc(u.name || "Peserta") + "</p>" +
      (u.exam_no ? examNoBoxes(u.exam_no) : "") +
      '<p class="bl-ket">' + (seat ? "<span>" + esc(seat) + "</span>" : "") + "<span>Keluar layar " + (S.blurCount || 0) + " kali</span></p></section>" +
      '<p class="layar-teks">Layar ini terbuka sendiri setelah pengawas membuka blokir.' + (S.deadline ? ' Sisa waktumu <b class="mono" data-timer></b> dan tetap berjalan.' : "") + "</p>" +
      '<div class="layar-kaki">' + LEAVE_LINK + "</div></main>", { warna: "merah", tepi: "putih" });
  }

  // Ukuran huruf soal
  var FONT_STEPS = [0.875, 1, 1.125, 1.25, 1.375, 1.5];
  var FONT_KEY = "nalar_font_scale";

  function fontIdx() {
    var v = parseFloat(localStorage.getItem(FONT_KEY));
    var i = FONT_STEPS.indexOf(v);
    return i < 0 ? 1 : i;
  }

  function applyFont() { document.documentElement.style.setProperty("--uk", FONT_STEPS[fontIdx()]); }

  // openFont membuka pilihan ukuran; perubahannya langsung terlihat di soal.
  function openFont() {
    var sh = openSheet('<h1 id="ex-uk">Ukuran huruf soal</h1><div class="uk-pilih">' + FONT_STEPS.map(function (_, i) {
      return '<button type="button" data-i="' + i + '" style="font-size:' + (15 + 4 * i) + 'px" aria-label="Ukuran ' + (i + 1) + " dari " + FONT_STEPS.length + '" aria-pressed="' + (i === fontIdx()) + '">A</button>';
    }).join("") + '</div><button type="button" data-v="1" class="tb">Pakai ukuran ini</button>', { title: "ex-uk", cls: "lapis-huruf", focus: '[aria-pressed="true"]' });
    sh.el.addEventListener("click", function (e) {
      if (e.target.closest("[data-v]")) { sh.close(); return; }
      var b = e.target.closest("[data-i]");
      if (!b) return;
      localStorage.setItem(FONT_KEY, String(FONT_STEPS[+b.getAttribute("data-i")]));
      applyFont();
      sh.el.querySelectorAll("[data-i]").forEach(function (x) { x.setAttribute("aria-pressed", x === b ? "true" : "false"); });
    });
  }

  // Daftar nomor
  // countAnswers merangkum keadaan soal di bagian yang sedang dikerjakan.
  function countAnswers() {
    var part = curPart(), qs = (part && part.questions) || [];
    var c = { total: qs.length, done: 0, doubt: 0, empty: [] };
    qs.forEach(function (q, i) {
      if (answered(q)) c.done++; else c.empty.push(i);
      if (S.answers[q.id] && S.answers[q.id].doubtful) c.doubt++;
    });
    return c;
  }

  // numberGrid menggambar nomor soal sebagai bulatan lembar jawaban.
  function numberGrid() {
    var qs = (curPart() || {}).questions || [];
    return '<div class="kisi' + (qs.length > 30 ? " kisi-banyak" : "") + '">' + qs.map(function (q, i) {
      var s = S.answers[q.id], on = answered(q), doubt = !!(s && s.doubtful), cur = i === S.idx;
      return '<button type="button" data-go="' + i + '" class="' + (doubt ? "is-ragu" : on ? "is-isi" : "") + (cur ? " is-buka" : "") + '"' + (cur ? ' aria-current="true"' : "") +
        ' aria-label="Soal ' + (i + 1) + ", " + (on ? "terjawab" : "kosong") + (doubt ? ", ragu" : "") + (cur ? ", sedang dibuka" : "") + '"><span>' + (i + 1) + "</span>" +
        (doubt ? '<span class="tanya" aria-hidden="true">?</span>' : "") + "</button>";
    }).join("") + "</div>";
  }

  function legend(c) {
    return '<ul class="legenda"><li><i class="is-isi"></i>' + c.done + ' terjawab</li><li><i></i>' + c.empty.length + ' kosong</li><li><i class="is-ragu"></i>' + c.doubt + ' ragu</li><li><i class="is-buka"></i>Sedang dibuka</li></ul>';
  }

  function openNav() {
    var c = countAnswers(), u = S.user || {};
    var next = c.empty.filter(function (i) { return i > S.idx; })[0];
    if (next === undefined) next = c.empty[0];
    var sh = openSheet('<div class="lembar-kepala"><h1 id="ex-nav-t">Daftar nomor</h1><button type="button" data-v="0" class="tb-kotak" aria-label="Tutup daftar nomor">' + icon("silang", 26) + "</button></div>" +
      legend(c) + numberGrid() +
      '<div class="tb-pasang">' + (next === undefined ? "" : '<button type="button" data-go="' + next + '" class="tb tb-putih">Ke nomor kosong</button>') +
      '<button type="button" data-act="finish" class="tb">' + (isLastPart() ? "Kumpulkan" : "Selesai Bagian " + (S.part + 1)) + "</button></div>" +
      '<p data-role="lock-note" class="kunci-catatan" hidden></p>' +
      '<p class="nomor-akun"><span>' + esc(u.name || "Peserta") + (u.exam_no ? '<br><span class="mono">' + esc(u.exam_no) + "</span>" : "") + '</span><button type="button" data-act="logout" class="tb-teks">Keluar</button></p>',
      { title: "ex-nav-t", cls: "lapis-nomor", focus: ".is-buka" });
    updateSubmitLock();
    var cur = sh.el.querySelector(".kisi .is-buka");
    if (cur) cur.scrollIntoView({ block: "nearest" });
    sh.el.addEventListener("click", function (e) {
      var t = e.target.closest("[data-v],[data-go],[data-act]");
      if (!t) return;
      sh.close();
      if (t.hasAttribute("data-go")) go(+t.getAttribute("data-go"));
      else if (t.getAttribute("data-act") === "finish") finish();
      else if (t.getAttribute("data-act") === "logout") logout();
    });
  }

  function examLayout(part) {
    var n = part && part.questions ? part.questions.length : 0;
    var name = (S.schedule || {}).name || (part && part.bank_name) || "Ujian";
    var head = '<header class="kepala"><div class="kepala-atas"><div><h1>' + esc(name) + '</h1><p id="ex-save" class="simpan" role="status"></p></div>' +
      '<div class="waktu" role="timer" aria-label="Sisa waktu" data-timer>--:--</div></div>' +
      (n ? '<button type="button" id="ex-garis" data-act="nav-open" class="garis-nomor"' + (n > 30 ? " data-rapat" : "") + ' style="--jarak:' + (n <= 20 ? 5 : n <= 30 ? 3 : 2) + 'px"></button>' : "") +
      '<div id="ex-banner" role="status"></div></header><div id="ex-net" role="status" hidden></div><div id="ex-low" role="status" hidden></div>';
    if (!n) {
      return head + '<main class="soal"><div class="kosong"><h2 class="waktu-judul">Tidak ada soal di bagian ini</h2><p>Beri tahu pengawas, atau lanjutkan bila memang kosong.</p>' +
        '<button type="button" data-act="finish" class="tb">' + (isLastPart() ? "Kumpulkan" : "Selesai Bagian " + (S.part + 1)) + '</button><p data-role="lock-note" class="hitung" hidden></p></div></main>';
    }
    return head + '<main class="soal"><div class="soal-kepala"><h2 class="soal-no"><span class="sr">Soal </span><span id="ex-no"></span></h2>' +
      '<div class="petunjuk"><p id="ex-hint"></p>' + (S.parts.length > 1 ? "<p>Bagian " + (S.part + 1) + " dari " + S.parts.length + ", " + esc(part.bank_name) + "</p>" : "") + "</div>" +
      '<button type="button" data-act="font" class="tb-huruf" aria-label="Ukuran huruf"><span>A</span><span>A</span></button></div>' +
      '<div id="ex-q" class="ex-q ex-noselect"></div></main>' +
      '<footer class="kaki"><div id="ex-baki" class="ex-noselect"></div><p data-role="lock-note" class="kunci-catatan" hidden></p><div class="pindah">' +
      '<button type="button" data-act="prev" aria-label="Soal sebelumnya">' + icon("kiri", 24, 2.6) + '<span aria-hidden="true">Sebelumnya</span></button>' +
      '<button type="button" data-act="ragu" aria-pressed="false">Ragu-ragu</button>' +
      '<button type="button" data-role="next" class="lanjut"></button></div></footer>' + sideHtml();
  }

  // sideHtml: panel daftar nomor di samping soal, hanya terlihat di layar
  // lebar. Isinya digambar drawSide.
  function sideHtml() {
    var u = S.user || {};
    return '<aside class="samping" aria-label="Daftar nomor"><div id="ex-samping"></div>' +
      '<button type="button" data-act="finish" class="tb tb-putih">' + (isLastPart() ? "Kumpulkan" : "Selesai Bagian " + (S.part + 1)) + "</button>" +
      '<p data-role="lock-note" class="samping-catatan" hidden></p>' +
      '<p class="nomor-akun"><span>' + esc(u.name || "Peserta") + (u.exam_no ? '<br><span class="mono">' + esc(u.exam_no) + "</span>" : "") + '</span><button type="button" data-act="logout" class="tb-teks">Keluar</button></p></aside>';
  }

  var WIDE = window.matchMedia ? window.matchMedia("(min-width: 960px)") : { matches: false };
  if (WIDE.addEventListener) WIDE.addEventListener("change", function () { drawSide(); });

  // Kepala ujian meninggi saat ada pesan; panel nomor menempel tepat di bawahnya.
  var headSize = window.ResizeObserver ? new ResizeObserver(function (es) {
    root.style.setProperty("--atas", es[0].target.offsetHeight + "px");
  }) : null;

  function drawSide() {
    var el = document.getElementById("ex-samping");
    if (!el || !WIDE.matches) return;
    var html = legend(countAnswers()) + '<div class="samping-gulir">' + numberGrid() + "</div>";
    if (html === S.sideHtml && el.firstChild) return;
    S.sideHtml = html;
    var box = el.querySelector(".samping-gulir"), top = box ? box.scrollTop : 0;
    var at = el.contains(document.activeElement) ? document.activeElement.getAttribute("data-go") : null;
    el.innerHTML = html;
    box = el.querySelector(".samping-gulir");
    var cur = box.querySelector(".is-buka");
    if (cur) top = Math.max(cur.offsetTop + cur.offsetHeight + 8 - box.clientHeight, Math.min(top, cur.offsetTop - 8));
    box.scrollTop = top;
    if (at !== null) box.querySelector('[data-go="' + at + '"]').focus({ preventScroll: true });
  }

  var HINT = {
    1: "Pilih satu jawaban", 2: "Tulis jawabanmu", 3: "Dengarkan, lalu pilih satu jawaban", 4: "Boleh lebih dari satu jawaban", 5: "Pasangkan setiap baris",
    6: "Tulis jawaban singkat", 7: "Susun sesuai urutan yang benar", 8: "Tentukan benar atau salah", 9: "Nyatakan pendapatmu", 10: "Pasangkan setiap baris",
    11: "Isi setiap kotak", 12: "Centang yang sesuai", 13: "Kelompokkan semua pilihan", 14: "Isi setiap rumpang", 15: "Pilih satu jawaban", 16: "Beri nama setiap bagian",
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

  // renderNav memperbarui garis nomor di kepala: satu kotak untuk satu soal.
  function renderNav() {
    var bar = document.getElementById("ex-garis");
    var qs = (curPart() || {}).questions;
    if (!bar || !qs) return;
    bar.innerHTML = qs.map(function (q, i) {
      var s = S.answers[q.id];
      return '<i class="' + (s && s.doubtful ? "is-ragu" : answered(q) ? "is-isi" : "") + (i === S.idx ? " is-buka" : "") + '"></i>';
    }).join("") + icon("kisi", 24);
    var c = countAnswers();
    bar.setAttribute("aria-label", "Buka daftar nomor. Soal " + (S.idx + 1) + " dari " + c.total + ", " + c.done + " terjawab" + (c.doubt ? ", " + c.doubt + " ragu" : ""));
    drawSide();
  }

  function getAns(q) { return (S.answers[q.id] && S.answers[q.id].answer) || {}; }

  function setAns(q, answer, immediate) {
    var s = S.answers[q.id] || (S.answers[q.id] = { answer: null, doubtful: false, version: 0 });
    s.answer = answer;
    s.dirty = true;
    renderNav();
    saveStatus("proses");
    clearTimeout(S.timers[q.id]);
    if (immediate) save(q);
    else S.timers[q.id] = setTimeout(function () { save(q); }, 700);
  }

  var SAVE_TEXT = {
    ok: ["cek", "Tersimpan"],
    proses: ["", "Menyimpan…"],
    lokal: ["putus", "Tersimpan di " + DEV],
    gagal: ["ingat", "Belum tersimpan"],
  };

  // saveStatus menulis keadaan simpan di kepala ujian. kind: "ok" sudah di
  // server, "proses", "lokal" aman di perangkat tetapi belum terkirim, atau
  // "gagal". detail: penjelasan yang tampil sebagai pita sampai simpan berhasil.
  function saveStatus(kind, detail) {
    S.save = kind;
    drawSave();
    if (detail) setPita("simpan", "merah", "ingat", detail, "");
    else if (kind === "ok") setPita("simpan");
  }

  function drawSave() {
    var el = document.getElementById("ex-save");
    if (!el) return;
    var t = SAVE_TEXT[S.save] || ["cek", "Tersimpan otomatis"];
    var key = S.save || "awal";
    if (el.dataset.k === key) return;
    el.dataset.k = key;
    el.innerHTML = (t[0] ? icon(t[0], 16, 2.6) : "") + "<span>" + esc(t[1]) + "</span>";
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
        // Soal yang masih diketik atau antrean yang tersisa belum "tersimpan".
        saveStatus(s.dirty ? "proses" : Object.keys(readQueue()).length ? "lokal" : "ok");
      } else if (res === "net" || res === "hold") {
        saveStatus("lokal");
      } else if (res === "final") {
        saveStatus("gagal", r.error || "Jawaban ditolak server.");
      } else if (res === "retry") {
        saveStatus("lokal", "Server belum menerima jawaban. Jawabanmu dikirim ulang otomatis.");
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
    stopAudio();
    renderQuestion();
    window.scrollTo(0, 0);
  }

  function toggleDoubt(btn) {
    var q = curPart().questions[S.idx];
    var s = S.answers[q.id] || (S.answers[q.id] = { answer: null, doubtful: false, version: 0 });
    s.doubtful = !s.doubtful;
    drawDoubt(btn, s.doubtful);
    renderNav();
    save(q, "/ragu");
  }

  function drawDoubt(btn, on) {
    btn.setAttribute("aria-pressed", on ? "true" : "false");
    btn.textContent = on ? "Ditandai ragu" : "Ragu-ragu";
  }

  function bindExam() {
    root.onclick = function (e) {
      var t = e.target.closest("[data-act],[data-go]");
      if (!t) return;
      if (t.hasAttribute("data-go")) { go(+t.getAttribute("data-go")); return; }
      var act = t.getAttribute("data-act");
      if (act === "logout") logout();
      else if (act === "prev") go(S.idx - 1);
      else if (act === "next") go(S.idx + 1);
      else if (act === "ragu") toggleDoubt(t);
      else if (act === "finish") finish();
      else if (act === "continue") cont(t);
      else if (act === "nav-open") openNav();
      else if (act === "font") openFont();
      else if (act === "pita-close") closePita(t.getAttribute("data-k"));
    };
  }

  function cont(btn) {
    S.moving = true;
    btn.disabled = true;
    btn.textContent = "Membuka…";
    api("POST", "/part?continue=1").then(function (r) {
      S.moving = false;
      tickTransition();
      if (!r.ok) {
        if (r.code === "TRANSITION_WAIT") { pollStatus(); }
        infoBox("Belum bisa lanjut", "<p>" + esc(r.error || "Bagian berikutnya belum bisa dibuka. Coba lagi.") + "</p>");
        return;
      }
      S.idx = 0;
      pollStatus();
    });
  }

  // Pita pesan di bawah kepala ujian. Setiap jenis pesan punya satu pita:
  // "pengawas", "keluar" (keluar layar), dan "simpan" (jawaban gagal terkirim).
  function setPita(key, warna, ikon, judul, teks) {
    S.pita = S.pita || {};
    var h = judul ? '<div class="pita' + (warna ? " pita-" + warna : "") + '">' + icon(ikon, 26) + "<div><b>" + esc(judul) + "</b>" + (teks ? "<p>" + esc(teks) + "</p>" : "") + "</div>" +
      '<button type="button" data-act="pita-close" data-k="' + key + '" class="tb-kotak" aria-label="Tutup pesan">' + icon("silang", 24) + "</button></div>" : "";
    if ((S.pita[key] || "") === h) return;
    S.pita[key] = h;
    drawPita();
  }

  function drawPita() {
    var el = document.getElementById("ex-banner");
    if (!el) return;
    var p = S.pita || {};
    el.innerHTML = (p.keluar || "") + (p.pengawas || "") + (p.simpan || "");
  }

  function closePita(key) {
    if (key === "pengawas" && S.broadcastAt) sessionStorage.setItem("nalar_bc", S.broadcastAt);
    setPita(key);
  }

  function showBroadcast(bc) {
    S.broadcastAt = bc.at;
    setPita("pengawas", "", "pesan", "Pesan pengawas, " + hhmm(bc.at), bc.message);
  }

  // Kumpulkan
  function listNumbers(idx) {
    var n = idx.map(function (i) { return i + 1; });
    if (n.length > 6) return n.length + " nomor masih kosong.";
    return "Nomor " + (n.length > 1 ? n.slice(0, -1).join(", ") + " dan " : "") + n[n.length - 1] + " masih kosong.";
  }

  // sendFinish mengumpulkan ujian. Saat ramai server memberi nomor antrean;
  // permintaannya dikirim lagi sendiri setelah gilirannya tiba. Bila
  // canceled mengembalikan true, berhenti dan hasilnya tetap QUEUED.
  function sendFinish(body, onWait, canceled) {
    return api("POST", "/selesai", body).then(function (r) {
      if (r.code !== "QUEUED") return r;
      if (onWait) onWait(r);
      return wait(Math.min(r.wait_ms, 10000) * (1 + Math.random() * 0.2)).then(function () {
        // Pengawas atau batas waktu sudah menutup ujian selama menunggu.
        return isFinished() || (canceled && canceled()) ? r : sendFinish(body, onWait, canceled);
      });
    });
  }
  function isFinished() { return S.status === "submitted" || S.status === "graded"; }

  // finish membuka lembar kumpulkan. Isinya konfirmasi, atau daftar syarat
  // selama ada yang belum terpenuhi: waktu minimal, wajib isi semua, dan
  // jawaban yang belum terkirim. tick() menggambarnya ulang tiap detik.
  function finish() {
    if (S.finishSheet || S.submitting) return;
    var last = isLastPart(), partNo = "Bagian " + (S.part + 1);
    var mode = "", drawn = "", error = "", queued = false;

    function state() {
      var c = countAnswers();
      c.queue = Object.keys(readQueue()).length;
      c.wait = submitWait();
      c.mustFill = S.allowVoid === false;
      c.ready = !c.queue && !c.wait && !(c.mustFill && c.empty.length);
      return c;
    }

    function head() {
      return '<header class="kp-kepala"><button type="button" data-v="0" class="kembali">' + icon("kiri", 28, 2.6) + 'Kembali ke soal</button><span class="waktu" role="timer" aria-label="Sisa waktu" data-timer>--:--</span></header>';
    }

    function confirmView(c) {
      return head() + '<h1 id="ex-kp">' + (last ? "Kumpulkan sekarang?" : "Selesaikan " + partNo + "?") + "</h1>" +
        "<p>" + (last ? "Setelah dikumpulkan, jawabanmu tidak bisa diubah." : "Setelah ini, soal " + partNo + " tidak bisa dibuka lagi.") + "</p>" +
        '<div class="kp-kisi sudut">' + numberGrid() + "</div>" +
        '<dl class="kp-hitung"><div><dt>terjawab</dt><dd>' + c.done + "</dd></div><div><dt>kosong</dt><dd>" + c.empty.length + '</dd></div><div class="is-ragu"><dt>ragu</dt><dd>' + c.doubt + "</dd></div></dl>" +
        (c.empty.length ? '<button type="button" data-go="' + c.empty[0] + '" class="kp-buka"><span>' + (c.empty.length === 1 ? "Isi nomor " + (c.empty[0] + 1) + " yang masih kosong" : "Isi " + c.empty.length + " nomor yang masih kosong") + "</span>" + icon("kanan", 24) + "</button>" : "") +
        '<div class="kp-kaki"><div data-role="kp-err" role="alert">' + (error ? alertBox(error) : "") + "</div>" +
        '<button type="button" data-act="submit" class="tb">' + (last ? "Kumpulkan jawaban" : "Selesaikan " + partNo) + "</button></div>";
    }

    function item(ok, ikon, title, text, extra) {
      return '<li class="' + (ok ? "is-ok" : "") + '"><span aria-hidden="true">' + icon(ok ? "cek" : ikon, 24, ok ? 3 : 2.2) + "</span><div><h2>" + title + '<span class="sr">' + (ok ? ", sudah" : ", belum") + "</span></h2><p>" + text + "</p>" + (extra || "") + "</div></li>";
    }

    function needView(c) {
      var label = last ? "Kumpulkan" : "Selesaikan " + partNo;
      return head() + '<h1 id="ex-kp">' + (last ? "Belum bisa dikumpulkan" : partNo + " belum bisa diselesaikan") + "</h1><p>Tombol " + label + " terbuka setelah semua syarat ini terpenuhi.</p>" +
        '<ul class="syarat">' +
        item(!c.queue, "putus", "Semua jawaban terkirim", c.queue ? c.queue + " jawaban masih di " + DEV + " ini dan terkirim sendiri saat tersambung." : "Tidak ada yang tertinggal di " + DEV + " ini.") +
        (c.mustFill ? item(!c.empty.length, "ingat", "Semua soal terjawab", c.empty.length ? listNumbers(c.empty) : "Tidak ada nomor yang kosong.",
          c.empty.length ? '<button type="button" data-go="' + c.empty[0] + '" class="tb tb-putih tb-kecil">Buka nomor ' + (c.empty[0] + 1) + "</button>" : "") : "") +
        (last && S.submitOpenAt ? item(!c.wait, "jam", "Lewat pukul " + hhmm(S.submitOpenAt), c.wait ? "Sekitar " + Math.max(1, Math.ceil(c.wait / 60000)) + " menit lagi." : "Waktu minimal sudah terpenuhi.") : "") +
        '</ul><div class="kp-kaki"><button type="button" data-act="next" class="tb"' + (c.ready ? "" : " disabled") + ">" + (c.ready ? "" : icon("kunci", 22)) + label + "</button></div>";
    }

    function draw(force) {
      var c = state();
      if (mode === "kumpul" && !force) return;
      var key = mode === "kumpul" ? "" : [c.queue, c.empty.join(), Math.ceil(c.wait / 60000), c.ready].join("|");
      if (!force && key === drawn) return;
      drawn = key;
      var box = sh.el.firstElementChild;
      var at = box.contains(document.activeElement) ? document.activeElement : null;
      var sel = at && (at.hasAttribute("data-v") ? "[data-v]" : at.hasAttribute("data-go") ? "[data-go]" : "");
      box.classList.toggle("kp-dua", mode === "kumpul");
      box.innerHTML = mode === "kumpul" ? confirmView(c) : needView(c);
      paintTimer(S.deadline ? (S.deadline - Date.now()) / 1000 : 0);
      var f = (sel && box.querySelector(sel)) || box.querySelector("[data-v]");
      if (at || force) f.focus({ preventScroll: true });
    }

    function show(m) {
      mode = m;
      draw(true);
      sh.el.firstElementChild.scrollTop = 0;
    }

    function fail(title, text) {
      S.submitting = false;
      if (S.finishSheet !== me) { infoBox(title, "<p>" + esc(text) + "</p>"); return; }
      error = text;
      show("kumpul");
      error = "";
    }

    function submit(btn) {
      if (S.submitting) return;
      S.submitting = true;
      btn.disabled = true;
      btn.textContent = "Mengirim jawaban…";
      flushAll().then(flushQueue).then(function () {
        if (Object.keys(readQueue()).length) {
          S.submitting = false;
          if (S.finishSheet === me) show("syarat");
          else infoBox("Jawaban belum terkirim", "<p>Ada jawaban yang belum sampai ke server. Tunggu sebentar, lalu kumpulkan lagi.</p>");
          return;
        }
        return (last ? sendFinish(undefined, function (q) {
          queued = true;
          btn.textContent = "Antre, " + waitText(q.wait_ms / 1000).toLowerCase();
        }, function () { return S.finishSheet !== me; }) : api("POST", "/part")).then(function (r) {
          if (r.code === "QUEUED") return;
          queued = false;
          if (last && isFinished()) { S.submitting = false; return; }
          if (r.ok) {
            S.submitting = false;
            if (last) { stopLoops(); showFinished(r); } else pollStatus();
            return;
          }
          if (r.code === "MIN_TIME") {
            // Jam perangkat berbeda dengan server: pakai waktu dari server.
            var t = r.submit_open_at ? Date.parse(r.submit_open_at) : NaN;
            if (!isNaN(t)) { S.submitOpenAt = t; updateSubmitLock(); }
            if (submitWait() > 0 && S.finishSheet === me) { S.submitting = false; show("syarat"); return; }
          }
          // Balasan yang hilang di jalan bisa berarti ujiannya sudah tertutup.
          if (r.code === "INVALID_STATE" || !r._status || r._status >= 500) pollStatus();
          fail(last ? "Ujian belum bisa dikumpulkan" : partNo + " belum bisa diselesaikan", r.error || "Jawaban belum terkumpul. Coba lagi.");
        });
      }).catch(function () { fail("Belum terkumpul", "Jawaban belum terkumpul. Coba lagi."); });
    }

    var me = { draw: draw };
    var sh = openSheet("", { title: "ex-kp", cls: "lapis-penuh", inner: "kp", onClose: function () {
      if (S.finishSheet === me) S.finishSheet = null;
      // Kembali ke soal selagi antre berarti batal mengumpulkan.
      if (queued) S.submitting = queued = false;
    } });
    S.finishSheet = me;
    var c = state();
    // Antrean yang baru sedetik biasanya masih di jalan; hanya saat koneksi
    // putus antrean menahan lembar konfirmasi.
    show(c.wait || (c.mustFill && c.empty.length) || (c.queue && S.offline) ? "syarat" : "kumpul");
    sh.el.addEventListener("click", function (e) {
      var t = e.target.closest("[data-v],[data-go],[data-act]");
      if (!t || t.disabled) return;
      if (t.hasAttribute("data-v")) sh.close();
      else if (t.hasAttribute("data-go")) { if (!S.submitting) { sh.close(); go(+t.getAttribute("data-go")); } }
      else if (t.getAttribute("data-act") === "next") show("kumpul");
      else if (t.getAttribute("data-act") === "submit") submit(t);
    });
  }

  // scoreSheet menggambar nilai sebagai kolom lembar jawaban: angka di atas,
  // bulatan 0 sampai 9 di bawahnya.
  function scoreSheet(text) {
    return '<div class="nl-kolom" data-n="' + text.length + '" role="img" aria-label="Nilai ' + esc(text) + '">' + text.split("").map(function (c) {
      if (c === ",") return '<div class="koma" aria-hidden="true"><b>,</b></div>';
      var h = "";
      for (var i = 0; i <= 9; i++) h += "<span" + (String(i) === c ? ' class="is-isi"' : "") + ">" + i + "</span>";
      return '<div aria-hidden="true"><b>' + c + "</b>" + h + "</div>";
    }).join("") + "</div>";
  }

  // ruler menggambar nilai dan batas lulus pada penggaris 0 sampai 100.
  function ruler(score, kkm) {
    function x(v) { return 6 + 3.14 * Math.max(0, Math.min(100, v)); }
    function anchor(px) { return px < 60 ? ["start", px < 14 ? 4 : px - 10] : px > 266 ? ["end", 322] : ["middle", px]; }
    var s = x(score), k = x(kkm), h = "";
    for (var i = 0; i <= 20; i++) {
      var big = i % 10 === 0, mid = i % 2 === 0, tx = (6 + 15.7 * i).toFixed(1);
      h += '<path d="M' + tx + " 62V" + (big ? 84 : mid ? 78 : 72) + '" stroke="var(--pensil)" stroke-width="' + (mid ? 3 : 1.5) + '"/>';
    }
    var a = anchor(s), b = anchor(k);
    return '<svg class="penggaris" role="img" aria-label="Nilaimu ' + fmtScore(score) + ", batas lulus " + fmtScore(kkm) + '" viewBox="0 0 326 134" width="326" height="134">' +
      '<rect x="6" y="52" width="314" height="10" fill="var(--garis)"/><rect x="6" y="52" width="' + (s - 6).toFixed(1) + '" height="10" fill="var(--merah)"/>' + h +
      '<path d="M' + s.toFixed(1) + ' 50l-9-14h18z" fill="var(--merah)"/><text x="' + a[1].toFixed(1) + '" y="28" text-anchor="' + a[0] + '" font-size="17" font-weight="700" fill="var(--merah)">Nilaimu ' + fmtScore(score) + "</text>" +
      '<path d="M' + k.toFixed(1) + ' 40V96" stroke="var(--pensil)" stroke-width="4"/><text x="' + b[1].toFixed(1) + '" y="116" text-anchor="' + b[0] + '" font-size="17" font-weight="700" fill="var(--pensil)">Batas lulus ' + fmtScore(kkm) + "</text></svg>";
  }

  // showFinished menampilkan layar setelah ujian dikumpulkan. Layarnya
  // tergantung nilai: ditampilkan, disembunyikan, masih dinilai, wajib
  // mengulang, atau kesempatan mengulang habis.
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
    var text = S.config.finish_text || r.finish_text || S.finishText || "Terima kasih sudah mengerjakan dengan jujur.";
    var sch = S.schedule || {};
    var at = hhmm(r.submitted_at || serverNow());
    var hasScore = r.show_result && r.score != null;
    var rt = r.retake || null;
    var state = rt ? rt.state : "";
    // Nilai belum dihitung (server ramai) atau uraian masih dinilai Koreksi AI:
    // tunggu paling lama 2 menit.
    var aiWait = r.grading === "ai_pending", gradeWait = aiWait || r.grading === "pending";
    if (!gradeWait) S.gradeWaitSince = 0;
    else if (!S.gradeWaitSince) S.gradeWaitSince = Date.now();
    var late = gradeWait && Date.now() - S.gradeWaitSince > 120000;
    var waiting = (rt && !state) || (gradeWait && r.show_result);
    var lost = pending ? alertBox(pending + " jawaban terakhir tidak sampai ke server sebelum ujian ditutup. Beri tahu pengawas.", "warn") : "";
    var name = sch.name ? '<p class="layar-atas">' + esc(sch.name) + "</p>" : "";
    var home = '<button type="button" data-act="home" class="tb">Kembali ke jadwal</button>';

    if (state === "can_retake") {
      // Di bawah batas lulus dan masih ada kesempatan: hanya bisa mengerjakan
      // ulang, tidak ada jalan kembali ke jadwal.
      paint('<main class="layar">' + name + '<h1 class="sedang">Nilaimu belum mencapai batas lulus</h1>' +
        (hasScore ? '<div class="nl-besar">' + digits(fmtScore(r.score), "is-merah") + "</div>" + ruler(r.score, rt.kkm) : '<p class="layar-teks">Batas lulus ' + fmtScore(rt.kkm) + ".</p>") + lost +
        '<p class="layar-teks">' + (rt.max_retakes ? "Kamu masih punya " + rt.tries_left + " kesempatan." : "Kamu boleh mengulang sampai lulus.") + " Soal dimulai lagi dari awal.</p>" +
        '<div class="layar-kaki"><button type="button" data-act="retake" class="tb">Kerjakan ulang</button></div></main>', { tepi: "merah" });
    } else if (state === "exhausted" || state === "stopped") {
      paint('<main class="layar">' + name + '<h1 class="sedang">' + (state === "stopped" ? "Pengawas menghentikan pengulangan" : "Kesempatan mengulang sudah habis") + "</h1>" +
        (rt.score != null ? '<div class="nl-besar">' + digits(fmtScore(rt.score)) + "</div>" : "") + lost +
        '<dl class="daftar-fakta">' + facts([["Nilai tertinggimu", rt.score != null ? fmtScore(rt.score) : ""], ["Batas lulus", fmtScore(rt.kkm)], ["Percobaan", triesText(rt.try_no || 1, rt.max_retakes)]]) + "</dl>" +
        '<p class="layar-teks">Tanyakan langkah berikutnya ke guru mata pelajaranmu. Jadwal lain sudah bisa dibuka lagi.</p>' +
        (S.config.finish_text ? '<p class="layar-teks">' + esc(text) + "</p>" : "") +
        '<div class="layar-kaki">' + home + "</div></main>", { tepi: "pensil" });
    } else if (waiting) {
      // Selama nilai ditunggu pada ujian dengan ulang otomatis belum ada
      // tombol, karena siswa mungkin masih harus mengulang.
      paint('<main class="layar">' + (late ? "" : '<div class="isi-jajar isi-besar" aria-hidden="true"><span></span><span></span><span></span><span></span><span></span></div>') +
        name + '<h1 class="sedang">' + (late ? "Nilaimu belum keluar" : aiWait ? "Uraianmu sedang dinilai" : "Jawabanmu sedang dinilai") + "</h1>" +
        '<p class="layar-teks" role="status">Jawabanmu sudah dikumpulkan. ' + (late ? "Lihat nilainya nanti di tab Hasil." : "Tunggu di sini, nilainya muncul sendiri di layar ini.") + "</p>" + lost +
        (late || !aiWait ? "" : '<p class="nl-kotak">Belum muncul setelah 2 menit? Tidak apa-apa. Lihat nanti di tab Hasil.</p>') +
        (rt && gradeWait && !late ? "" : '<div class="layar-kaki"><button type="button" data-act="back" class="tb">Lihat tab Hasil</button>' + home.replace('class="tb"', 'class="tb tb-putih"') + "</div>") + "</main>", { warna: "tipis", tepi: "pensil" });
    } else if (hasScore) {
      var best = rt && rt.score != null && rt.score !== r.score ? fmtScore(rt.score) : "";
      paint('<main class="layar layar-nilai"><h1>Ujian selesai</h1><p class="layar-teks">' + (state === "passed" ? "Nilaimu sudah mencapai batas lulus. " : "") + esc(text) + "</p>" + lost +
        '<h2 class="nl-judul">Nilaimu</h2><div class="nl">' + scoreSheet(fmtScore(r.score)) + '<dl class="nl-fakta">' +
        facts([["Ujian", sch.name], ["Dikumpulkan", at ? "Pukul " + at : ""], ["Batas lulus", rt ? fmtScore(rt.kkm) : ""], ["Percobaan", rt && rt.try_no > 1 ? triesText(rt.try_no, rt.max_retakes) : ""], ["Nilai tertinggi", best]]) + "</dl></div>" +
        '<div class="layar-kaki">' + home + "</div></main>", { tepi: "pensil" });
    } else {
      paint('<main class="layar"><span class="bulat-ikon bulat-besar" aria-hidden="true">' + icon("cek", 84, 3) + "</span>" +
        '<h1 class="besar">Jawaban sudah dikumpulkan</h1><p class="layar-teks">' + esc(text) + " " + (r.show_result ? "Nilainya muncul di tab Hasil setelah selesai dikoreksi." : "Nilainya akan diumumkan gurumu.") + "</p>" + lost +
        '<dl class="nl-fakta nl-fakta-putih">' + facts([["Ujian", sch.name], ["Dikumpulkan", at ? "Pukul " + at : ""]]) + "</dl>" +
        '<div class="layar-kaki">' + home.replace('class="tb"', 'class="tb tb-terang"') + "</div></main>", { warna: "tinta", tepi: "putih" });
    }
    root.firstElementChild.id = "ex-fin";
    S.schedule = null;
    // Nilai belum ada (dinilai worker setelah waktu habis, atau jawaban
    // uraian masih dinilai AI): periksa lagi sampai nilai bisa ditampilkan.
    // Penantian berhenti setelah 2 menit; siswa melihatnya nanti di daftar.
    if (waiting && !late) {
      // Jaraknya makin renggang karena satu angkatan bisa menunggu nilai bersamaan.
      var gap = gradeWait ? 3000 : 5000;
      var later = function () {
        S.finPoll = setTimeout(check, gap * (0.9 + Math.random() * 0.2));
        gap = Math.min(15000, gap * 1.5);
      };
      var check = function () {
        api("GET", "/status").then(function (st) {
          if (!document.getElementById("ex-fin")) return;
          if (st.ok && (st.status === "submitted" || st.status === "graded")) {
            // Belum ada kabar baru: layar tidak digambar ulang.
            var same = st.grading === r.grading && st.score === r.score && ((st.retake || {}).state || "") === state;
            if (!same || (gradeWait && Date.now() - S.gradeWaitSince > 120000)) {
              S.schedule = sch;
              showFinished(st);
              return;
            }
          }
          later();
        });
      };
      later();
    }
    focusTitle();
    root.onclick = function (e) {
      var t = e.target.closest("[data-act]");
      if (!t) return;
      var act = t.getAttribute("data-act");
      if (act === "back") showSchedules(null, "hasil");
      if (act === "home") showSchedules(null, "jadwal");
      if (act === "retake") askRetake(sch, t);
    };
  }

  // Ulang otomatis bila nilai di bawah batas lulus (KKM).
  function fmtScore(v) { return String(Math.round(Number(v) * 100) / 100).replace(".", ","); }

  // triesText: "2 dari 3", atau "ke-2" bila jumlah ulangnya tidak dibatasi.
  function triesText(n, maxRetakes) { return maxRetakes ? n + " dari " + (maxRetakes + 1) : "ke-" + n; }

  function askRetake(sch, btn) {
    var name = sch.name || "ujian ini";
    var dur = sch.duration_min ? "Waktu " + sch.duration_min + " menit dimulai lagi" : "Waktu dimulai lagi dari awal";
    confirmBox("Ulangi " + name + "?", "<p>" + esc(dur + " dan soal diacak ulang.") + "</p>", "Kerjakan ulang", "").then(function (ok) {
      if (!ok) return;
      if (btn) { btn.disabled = true; btn.textContent = "Memproses…"; }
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

  // Render soal
  function renderQuestion() {
    var part = curPart();
    var q = part.questions[S.idx];
    var p = q.payload || {};
    var s = S.answers[q.id];
    var end = S.idx >= part.questions.length - 1;
    document.getElementById("ex-no").textContent = S.idx + 1;
    document.getElementById("ex-hint").textContent = HINT[q.type] || HINT[2];
    drawDoubt(root.querySelector("[data-act=ragu]"), !!(s && s.doubtful));
    root.querySelector("[data-act=prev]").disabled = S.idx === 0;
    // Di soal terakhir, tombol "Berikutnya" berganti menjadi tombol kumpulkan.
    var next = root.querySelector("[data-role=next]");
    next.setAttribute("data-act", end ? "finish" : "next");
    next.removeAttribute("aria-disabled");
    next.innerHTML = end ? (isLastPart() ? "Kumpulkan" : "Selesai bagian") : "Berikutnya" + icon("kanan", 20, 2.6);
    root.querySelector(".kaki").classList.toggle("is-akhir", end);

    var box = document.getElementById("ex-q");
    var html = p.audio_id ? '<section class="panel rekam" data-role="audio" aria-label="Rekaman"></section>' : "";
    html += '<div class="soal-teks rte-view">' + (p.text || "") + "</div>";
    if (p.media_id) html += '<img src="' + media(p.media_id) + '" alt="Gambar soal" class="soal-gambar">';
    if (p.image_id && q.type !== 16) html += '<img src="' + media(p.image_id) + '" alt="Gambar soal" class="soal-gambar">';
    box.innerHTML = html + '<div class="jawab" data-role="answer"></div>';
    setTray("");
    var area = box.querySelector("[data-role=answer]");
    if (p.audio_id) bindAudio(q, box.querySelector("[data-role=audio]"));
    (RENDER[q.type] || RENDER[2])(q, area);
    math(box);
    applyFont();
    renderNav();
    updateSubmitLock();
  }

  // setTray mengisi baki pilihan di atas tombol pindah soal; "" menutupnya.
  function setTray(html) {
    var el = document.getElementById("ex-baki");
    el.onclick = null;
    el.innerHTML = html ? '<div class="baki">' + html + "</div>" : "";
    if (html) math(el);
    return el;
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

  function stopAudio() {
    Object.keys(S.audio || {}).forEach(function (id) { S.audio[id].pause(); });
  }

  // bindAudio memasang pemutar rekaman. Satu kali putar dihitung saat rekaman
  // mulai dari awal; jeda lalu lanjut tidak mengurangi jatah. Elemen audio
  // disimpan di S.audio supaya posisi jeda tidak hilang saat pindah soal.
  function bindAudio(q, box) {
    S.audio = S.audio || {};
    var au = S.audio[q.id];
    if (!au) {
      au = S.audio[q.id] = new Audio();
      au.preload = "none";
      au.src = media(q.payload.audio_id);
    }
    var max = q.payload.max_play || 0, failed = false, starting = false;
    var blocks = "";
    for (var i = 0; i < 24; i++) blocks += "<i></i>";
    box.innerHTML = '<div class="rekam-atas"><button type="button" data-role="play"></button><div><p class="rekam-judul" role="status"></p><p class="rekam-sisa"></p></div></div>' +
      '<div class="rekam-jalan" aria-hidden="true">' + blocks + "</div>";
    var btn = box.querySelector("button"), bars = box.querySelectorAll("i");

    function used() { return +(localStorage.getItem(playKey(q)) || 0); }
    function midway() { return au.currentTime > 0 && !au.ended; }
    function draw() {
      var left = max ? Math.max(0, max - used()) : 1;
      var run = !au.paused && !au.ended, mid = midway();
      var out = !run && !mid && left === 0;
      btn.disabled = out;
      var ic = run ? "jeda" : "putar";
      if (btn.dataset.k !== ic) { btn.dataset.k = ic; btn.innerHTML = icon(ic, 34, 3); }
      btn.setAttribute("aria-label", run ? "Jeda rekaman" : mid ? "Lanjutkan rekaman" : "Putar rekaman");
      var title = failed ? "Rekaman gagal diputar" : run ? "Sedang diputar" : mid ? "Dijeda" : out ? "Kesempatan putar habis" : "Putar rekaman";
      var t = box.querySelector(".rekam-judul");
      if (t.textContent !== title) t.textContent = title;
      box.querySelector(".rekam-sisa").textContent = failed ? "Tekan lagi. Kalau tetap gagal, panggil pengawas." : max ? "Sisa putar " + left + " dari " + max : "Boleh diputar berulang";
      var n = au.duration > 0 ? Math.round(au.currentTime / au.duration * bars.length) : 0;
      bars.forEach(function (b, k) { b.classList.toggle("is-lewat", k < n); });
    }
    btn.onclick = function () {
      if (!au.paused) { au.pause(); return; }
      if (starting) return;
      var resume = midway();
      if (!resume && max && used() >= max) return;
      if (!resume && au.currentTime) au.currentTime = 0;
      starting = true;
      au.play().then(function () {
        starting = false;
        failed = false;
        if (!resume) localStorage.setItem(playKey(q), used() + 1);
        draw();
      }, function () {
        starting = false;
        failed = au.paused && !!au.error;
        draw();
      });
    };
    au.onplay = au.onpause = au.onended = au.ontimeupdate = au.onloadedmetadata = draw;
    draw();
  }

  var RENDER = {};

  function optImage(id) { return id ? '<img src="' + media(id) + '" alt="Gambar pilihan">' : ""; }

  // optionList menggambar pilihan ganda. Input aslinya tetap ada di dalam
  // label, jadi keyboard dan pembaca layar bekerja seperti biasa. Hurufnya
  // mengikuti urutan tampil; value tetap kunci asli, karena opsi bisa diacak.
  function optionList(type, opts, isOn) {
    return '<div class="opsi' + (allImageOptions(opts) ? " opsi-gambar" : "") + '">' + opts.map(function (o, i) {
      var on = isOn(o.key);
      return '<label class="opt' + (type === "checkbox" ? " opt-kotak" : "") + (on ? " is-on" : "") + '"><input type="' + type + '" name="q" value="' + esc(o.key) + '"' + (on ? " checked" : "") + ' class="sr">' +
        '<span class="bulat">' + String.fromCharCode(65 + i) + '</span><span class="opt-teks rte-view">' + (o.text || "") + optImage(o.media_id) + "</span></label>";
    }).join("") + "</div>";
  }

  // Opsi yang semuanya berupa gambar (tanpa teks) tampil dua kolom.
  function allImageOptions(opts) {
    return opts.length > 0 && opts.every(function (o) {
      var t = String(o.text || "");
      var hasImg = !!o.media_id || /<img\b/i.test(t);
      return hasImg && !t.replace(/<img\b[^>]*>/gi, "").replace(/<[^>]+>/g, "").replace(/&nbsp;/g, "").trim();
    });
  }

  // syncOpts menandai pilihan yang tercentang tanpa render ulang, supaya
  // fokus keyboard tetap di pilihan yang sama.
  function syncOpts(area) {
    area.querySelectorAll(".opt").forEach(function (l) { l.classList.toggle("is-on", l.querySelector("input").checked); });
  }

  function renderChoice(q, area) {
    var a = getAns(q);
    area.innerHTML = optionList("radio", q.payload.options || [], function (k) { return a.choice === k; });
    area.onchange = function (e) {
      setAns(q, { choice: e.target.value }, true);
      syncOpts(area);
    };
  }
  RENDER[1] = RENDER[3] = renderChoice;

  RENDER[4] = function (q, area) {
    var sel = getAns(q).choices || [];
    area.innerHTML = optionList("checkbox", q.payload.options || [], function (k) { return sel.indexOf(k) >= 0; }) + '<p class="hitung" role="status"></p>';
    function count(n) { area.querySelector(".hitung").textContent = n ? n + " jawaban dipilih" : "Belum ada yang dipilih"; }
    count(sel.length);
    area.onchange = function () {
      var picked = Array.prototype.map.call(area.querySelectorAll("input:checked"), function (i) { return i.value; });
      setAns(q, { choices: picked }, true);
      syncOpts(area);
      count(picked.length);
    };
  };

  RENDER[2] = function (q, area) {
    var a = getAns(q);
    var imgs = (a.images || []).slice();
    area.innerHTML = '<div class="is"><label class="label" for="ex-uraian">Jawabanmu</label><textarea id="ex-uraian" class="lembar-tulis" dir="auto">' + esc(a.text || "") + "</textarea>" +
      (S.config.answer_upload
        ? '<p class="foto-judul" data-role="count"></p><div class="foto"><div class="foto-isi" data-role="thumbs"></div>' +
          '<label class="foto-tambah" data-role="add">' + icon("foto", 26) + '<span data-role="addtext">Tambah foto</span><input type="file" accept="image/png,image/jpeg,image/gif,image/webp" class="sr" data-role="file"></label></div>' +
          '<p data-role="uperr" class="foto-galat" role="alert"></p><p class="foto-catatan">Paling besar 5 MB per foto.</p>'
        : "") + "</div>";
    var ta = area.querySelector("textarea");
    function cur() { var o = { text: ta.value }; if (imgs.length) o.images = imgs.slice(); return o; }
    ta.oninput = function () { setAns(q, cur()); };
    var fi = area.querySelector("[data-role=file]");
    if (!fi) return;
    var err = area.querySelector("[data-role=uperr]"), addText = area.querySelector("[data-role=addtext]");
    function thumbs() {
      area.querySelector("[data-role=thumbs]").innerHTML = imgs.map(function (id, i) {
        return '<div class="foto-satu"><img src="' + media(id) + '" alt="Foto jawaban ' + (i + 1) + '" width="88" height="88">' +
          '<button type="button" data-rm="' + i + '" aria-label="Hapus foto ' + (i + 1) + '"><span>' + icon("silang", 16, 3) + "</span></button></div>";
      }).join("");
      area.querySelector("[data-role=count]").innerHTML = "<b>Foto jawaban</b> <span>" + imgs.length + " dari 5</span>";
      area.querySelector("[data-role=add]").hidden = imgs.length >= 5;
    }
    function busy(on) {
      fi.disabled = on;
      addText.textContent = on ? "Mengunggah…" : "Tambah foto";
      if (!on) fi.value = "";
    }
    thumbs();
    area.onclick = function (e) {
      var b = e.target.closest("[data-rm]");
      if (!b) return;
      imgs.splice(+b.getAttribute("data-rm"), 1);
      thumbs();
      setAns(q, cur(), true);
      fi.focus({ preventScroll: true });
    };
    // Membuka pemilih gambar (galeri/kamera di HP) bukan keluar halaman.
    fi.addEventListener("click", function () { S.picking = Date.now(); });
    fi.addEventListener("cancel", function () { S.picking = 0; });
    fi.onchange = function () {
      S.picking = 0;
      var f = fi.files && fi.files[0];
      err.textContent = "";
      if (!f) return;
      if (f.size > 5 * 1024 * 1024) { err.textContent = "Foto lebih dari 5 MB. Ambil ulang dengan ukuran lebih kecil."; fi.value = ""; return; }
      var fd = new FormData();
      fd.append("file", f);
      busy(true);
      fetch(API + "/upload", { method: "POST", credentials: "same-origin", body: fd }).then(function (r) {
        // Respons bukan JSON (misal ditolak proxy) tetap dilaporkan dengan kodenya,
        // bukan sebagai koneksi terputus.
        return r.json().catch(function () {
          return { ok: false, error: r.status === 413 ? "Foto terlalu besar untuk diunggah." : "Foto gagal diunggah (kode " + r.status + "). Coba lagi." };
        });
      }).then(function (r) {
        busy(false);
        if (!r.ok) { err.textContent = r.error || "Foto gagal diunggah. Coba lagi."; return; }
        imgs.push(r.id);
        thumbs();
        setAns(q, cur(), true);
      }, function () {
        busy(false);
        err.textContent = "Koneksi terputus, foto belum terunggah. Coba lagi setelah tersambung.";
      });
    };
  };

  RENDER[6] = function (q, area) {
    var n = Math.max(6, Math.min(14, Math.floor((area.clientWidth - 48) / 34)));
    area.innerHTML = '<div class="is"><label class="label" for="ex-isian">Jawabanmu</label><div class="kh" data-n="' + n + '" style="--n:' + n + '">' +
      '<input type="text" id="ex-isian" dir="auto" autocomplete="off" autocapitalize="none" autocorrect="off" spellcheck="false" value="' + esc(getAns(q).text || "") + '"></div></div>';
    var input = area.querySelector("input");
    bindCells(input);
    input.addEventListener("input", function () { setAns(q, { text: input.value }); });
  };

  // Baris digulir sampai terlihat di antara kepala dan baki pilihan.
  function reveal(row) {
    if (!row) return;
    var r = row.getBoundingClientRect();
    var top = root.querySelector(".kepala").getBoundingClientRect().bottom;
    var bottom = root.querySelector(".kaki").getBoundingClientRect().top;
    if (r.bottom > bottom) window.scrollBy(0, r.bottom - bottom + 4);
    else if (r.top < top) window.scrollBy(0, r.top - top - 4);
  }

  // pairBoard: daftar baris yang masing-masing diisi satu pilihan dari baki di
  // bawah layar. Dipakai menjodohkan dan label gambar.
  // o.rows: HTML tiap baris; o.names: nama baris untuk judul baki;
  // o.options: nilai pilihan; o.html(nilai): tampilannya; o.values: isi awal;
  // o.before: HTML di atas daftar; o.change(values) dipanggil saat berubah.
  function pairBoard(area, o) {
    var vals = o.rows.map(function (_, i) { return o.values[i] || ""; });
    area.classList.toggle("jawab-dua", !!o.before);
    area.innerHTML = (o.before || "") + '<div class="ps-daftar">' + o.rows.map(function (r, i) {
      return '<button type="button" class="ps" data-i="' + i + '">' + r + '<span class="ps-isi"></span></button>';
    }).join("") + "</div>";

    function firstEmpty(from) {
      for (var k = 0; k < vals.length; k++) {
        var i = (from + k) % vals.length;
        if (!vals[i]) return i;
      }
      return -1;
    }

    // Layar pendek: baki baru terbuka setelah baris ditekan, supaya teks soal
    // tidak tertutup.
    var act = window.innerHeight >= 700 ? firstEmpty(0) : -1;

    function drawRow(i) {
      var s = area.querySelector('.ps[data-i="' + i + '"] .ps-isi');
      s.className = "ps-isi rte-view" + (vals[i] ? " is-isi" : "");
      s.innerHTML = vals[i] ? o.html(vals[i]) : "Pilih";
      math(s);
      area.querySelectorAll('.tanda[data-i="' + i + '"]').forEach(function (t) { t.classList.toggle("is-isi", !!vals[i]); });
    }

    function drawActive() {
      area.querySelectorAll("[data-i]").forEach(function (b) {
        var on = +b.getAttribute("data-i") === act;
        b.classList.toggle("is-aktif", on);
        b.setAttribute("aria-expanded", on ? "true" : "false");
      });
      if (act < 0) { setTray(""); return; }
      setTray('<div class="baki-judul"><span>Pilih ' + esc(o.names[act]) + "</span>" + (vals[act] ? '<button type="button" data-clear class="tb-teks">Kosongkan</button>' : "") + "</div>" +
        '<div class="baki-isi">' + o.options.map(function (v, k) {
          var mine = vals[act] === v, used = !mine && vals.indexOf(v) >= 0;
          return '<button type="button" data-k="' + k + '" class="rte-view' + (mine ? " is-pilih" : used ? " is-dipakai" : "") + '" aria-pressed="' + mine + '">' + o.html(v) + (used ? '<span class="sr"> (sudah dipakai)</span>' : "") + "</button>";
        }).join("") + "</div>").onclick = function (e) {
        var b = e.target.closest("[data-k],[data-clear]");
        if (b) put(b.hasAttribute("data-clear") ? "" : o.options[+b.getAttribute("data-k")], b.getAttribute("data-k"));
      };
    }

    function put(v, k) {
      var i = act;
      vals[i] = v;
      drawRow(i);
      o.change(vals.slice());
      if (v) act = firstEmpty(i + 1);
      drawActive();
      show();
      var back = act >= 0 && k !== null ? document.querySelector('#ex-baki [data-k="' + k + '"]') : area.querySelector('.ps[data-i="' + i + '"]');
      if (back) back.focus({ preventScroll: true });
    }

    function show() { reveal(act >= 0 && area.querySelector('.ps[data-i="' + act + '"]')); }
    // Hanya fokus dari keyboard: menggulir saat mouse ditekan membuat kliknya meleset.
    area.addEventListener("focusin", function (e) { if (e.target.matches(":focus-visible")) reveal(e.target.closest(".ps")); });

    area.onclick = function (e) {
      var b = e.target.closest("[data-i]");
      if (!b) return;
      var i = +b.getAttribute("data-i");
      act = act === i ? -1 : i;
      drawActive();
      show();
    };
    vals.forEach(function (_, i) { drawRow(i); });
    drawActive();
  }

  function renderMatch(q, area) {
    var map = {}, lefts = [];
    (getAns(q).pairs || []).forEach(function (p) { map[p.left] = p.right; });
    // Server menolak sisi kiri yang muncul dua kali dalam satu jawaban.
    (q.payload.lefts || []).forEach(function (l) { if (lefts.indexOf(l) < 0) lefts.push(l); });
    pairBoard(area, {
      rows: lefts.map(function (l) { return '<span class="ps-kiri rte-view">' + rich(l) + "</span>"; }),
      names: lefts.map(function (l) { return "pasangan untuk " + short(l, "baris ini"); }),
      options: q.payload.rights || [],
      html: rich,
      values: lefts.map(function (l) { return map[l] || ""; }),
      change: function (vals) {
        var pairs = [];
        lefts.forEach(function (l, i) { if (vals[i]) pairs.push({ left: l, right: vals[i] }); });
        setAns(q, { pairs: pairs }, true);
      },
    });
  }
  RENDER[5] = RENDER[10] = renderMatch;

  // short memotong isi menjadi teks pendek untuk judul dan tombol; isi yang
  // hanya gambar atau rumus memakai kata pengganti.
  function short(s, other) {
    var t = plain(s);
    if (!t || t === "[media]" || /\$|\\\(|\\\[/.test(t)) return other;
    return t.length > 40 ? t.slice(0, 38).trim() + "…" : t;
  }

  RENDER[7] = function (q, area) {
    var a = getAns(q);
    var items = (a.order && a.order.length === (q.payload.items || []).length) ? a.order.slice() : (q.payload.items || []).slice();
    function draw(moved) {
      area.innerHTML = '<p class="pita-urut">Urutan pertama</p><ol class="ur-daftar">' + items.map(function (it, i) {
        var n = i + 1;
        return '<li class="ur' + (i === moved ? " is-pindah" : "") + '"><span class="bulat">' + n + '</span><span class="ur-teks rte-view">' + rich(it) + '</span><span class="ur-geser">' +
          '<button type="button" data-mv="' + i + ':-1" aria-label="Naikkan urutan ' + n + '"' + (i === 0 ? " disabled" : "") + ">" + icon("naik", 24, 2.6) + "</button>" +
          '<button type="button" data-mv="' + i + ':1" aria-label="Turunkan urutan ' + n + '"' + (i === items.length - 1 ? " disabled" : "") + ">" + icon("turun", 24, 2.6) + "</button></span></li>";
      }).join("") + '</ol><p class="pita-urut">Urutan terakhir</p>';
    }
    draw(-1);
    area.onclick = function (e) {
      var b = e.target.closest("[data-mv]");
      if (!b) return;
      var mv = b.getAttribute("data-mv").split(":");
      var i = +mv[0], j = i + +mv[1];
      var t = items[i]; items[i] = items[j]; items[j] = t;
      setAns(q, { order: items.slice() }, true);
      draw(j);
      math(area);
      // Fokus ikut item yang dipindah; bila tombol arah itu nonaktif, pakai arah sebaliknya.
      var nb = area.querySelector('[data-mv="' + j + ":" + mv[1] + '"]');
      if (!nb || nb.disabled) nb = area.querySelector('[data-mv="' + j + ":" + (-mv[1]) + '"]');
      if (nb) nb.focus({ preventScroll: true });
    };
  };

  RENDER[8] = function (q, area) {
    var st = q.payload.statements || [];
    var vals = getAns(q).booleans || [];
    function one(i, v, on, letter, word) {
      return '<label><input type="radio" class="sr" name="b' + i + '" value="' + v + '"' + (on ? " checked" : "") + '><span class="bulat" aria-hidden="true">' + letter + '</span><span class="sr">' + word + "</span></label>";
    }
    area.innerHTML = '<div class="bs-kepala" aria-hidden="true"><span>Benar</span><span>Salah</span></div><div class="pn-daftar">' + st.map(function (t, i) {
      return '<div class="pn pn-bs" role="radiogroup" aria-labelledby="pn-' + i + '"><div id="pn-' + i + '" class="pn-teks rte-view">' + rich(t) + '</div><div class="bs">' +
        one(i, "1", vals[i] === true, "B", "Benar") + one(i, "0", vals[i] === false, "S", "Salah") + "</div></div>";
    }).join("") + "</div>";
    area.onchange = function () {
      setAns(q, { booleans: st.map(function (_, i) {
        var c = area.querySelector('input[name="b' + i + '"]:checked');
        return c ? c.value === "1" : null;
      }) }, true);
    };
  };

  RENDER[9] = function (q, area) {
    var st = q.payload.statements || [];
    if (!st.length) { RENDER[2](q, area); return; }
    var prev = {};
    String(getAns(q).text || "").split("\n").forEach(function (line) {
      var m = /^(\d+)\.\s*(Setuju|Tidak setuju)/.exec(line);
      if (m) prev[+m[1] - 1] = m[2] === "Setuju" ? "1" : "0";
    });
    function one(i, v, word) {
      return '<label><input type="radio" class="sr" name="s' + i + '" value="' + v + '"' + (prev[i] === v ? " checked" : "") + '><span class="pil">' + word + "</span></label>";
    }
    area.innerHTML = '<div class="pn-daftar">' + st.map(function (t, i) {
      return '<div class="pn" role="radiogroup" aria-labelledby="pn-' + i + '"><div id="pn-' + i + '" class="pn-teks rte-view">' + rich(t) + '</div><div class="st">' + one(i, "1", "Setuju") + one(i, "0", "Tidak setuju") + "</div></div>";
    }).join("") + "</div>";
    area.onchange = function () {
      var lines = [];
      st.forEach(function (t, i) {
        var c = area.querySelector('input[name="s' + i + '"]:checked');
        if (c) lines.push((i + 1) + ". " + (c.value === "1" ? "Setuju" : "Tidak setuju") + " - " + plain(t));
      });
      setAns(q, { text: lines.join("\n") }, true);
    };
  };

  function matrix(q, area, kind) {
    var a = getAns(q);
    var cols = q.payload.columns || [], rows = q.payload.rows || [];
    var cells = (kind === "text" ? a.cells : a.checks) || [];
    // Kolom paling sempit selebar kata terpanjangnya, supaya kata tidak terpotong.
    function longest(list) { return list.map(plain).join(" ").split(/\s+/).reduce(function (m, w) { return Math.max(m, w.length); }, 0); }
    var colW = Math.max(kind === "text" ? 100 : 64, Math.min(160, 12 + longest(cols) * 9));
    var headW = Math.max(120, Math.min(180, 30 + longest(rows) * 11));
    var h = '<div class="mx-gulir"><table class="mx mx-' + (kind === "text" ? "teks" : "centang") + '" style="--baris:' + headW + "px;min-width:" + (headW + cols.length * colW) + 'px"><thead><tr><th scope="col"><span class="sr">Baris</span></th>' +
      cols.map(function (c) { return '<th scope="col">' + richView(c) + "</th>"; }).join("") + "</tr></thead><tbody>";
    rows.forEach(function (r, ri) {
      h += '<tr><th scope="row">' + richView(r) + "</th>";
      cols.forEach(function (c, ci) {
        var k = ri * cols.length + ci;
        var name = ' aria-label="' + esc(plain(r) + ", " + plain(c)) + '"';
        h += "<td>" + (kind === "text"
          ? '<input type="text" dir="auto" autocomplete="off" autocapitalize="none" spellcheck="false" data-k="' + k + '" value="' + esc(cells[k] || "") + '"' + name + ">"
          : '<label><input type="checkbox" class="sr" data-k="' + k + '"' + (cells[k] ? " checked" : "") + name + '><span class="bulat">' + icon("cek", 24, 3) + "</span></label>") + "</td>";
      });
      h += "</tr>";
    });
    area.innerHTML = h + '</tbody></table></div><p class="hitung" hidden>Geser tabel ke samping untuk melihat kolom lainnya.</p>';
    var wrap = area.firstElementChild, note = wrap.nextElementSibling;
    // Lebar kolom label mengikuti sisa ruang; dihitung lagi saat jendela berubah.
    function fit() {
      var w = wrap.clientWidth, rest = w - cols.length * colW, slide = rest < headW;
      wrap.firstElementChild.style.setProperty("--baris", Math.round(Math.max(headW, Math.min(w * 0.37, rest))) + "px");
      note.hidden = !slide;
      if (wrap.classList.toggle("mx-geser", slide)) {
        wrap.setAttribute("tabindex", "0");
        wrap.setAttribute("role", "region");
        wrap.setAttribute("aria-label", "Tabel jawaban, bisa digeser ke samping");
      } else ["tabindex", "role", "aria-label"].forEach(function (k) { wrap.removeAttribute(k); });
    }
    fit();
    if (window.ResizeObserver) new ResizeObserver(fit).observe(wrap);
    function collect() {
      return Array.prototype.map.call(area.querySelectorAll("[data-k]"), function (el) { return kind === "text" ? el.value : el.checked; });
    }
    if (kind === "text") area.oninput = function () { setAns(q, { cells: collect() }); };
    else area.onchange = function () { setAns(q, { checks: collect() }, true); };
  }
  RENDER[11] = function (q, area) { matrix(q, area, "text"); };
  RENDER[12] = function (q, area) { matrix(q, area, "check"); };

  RENDER[13] = function (q, area) {
    var items = q.payload.items || [], cats = q.payload.categories || [];
    var saved = getAns(q).groups || [];
    var groups = items.map(function (_, i) { return saved[i] || ""; });
    var order = items.map(function (_, i) { return i; });
    var rnd = seeded(S.tryNo > 1 ? q.id + "#" + S.tryNo : q.id);
    for (var i = order.length - 1; i > 0; i--) { var j = Math.floor(rnd() * (i + 1)); var t = order[i]; order[i] = order[j]; order[j] = t; }
    function free() { return order.filter(function (k) { return !groups[k]; }); }
    var act = free()[0];

    function draw() {
      var name = act === undefined ? "" : short(items[act], "pilihan ini");
      area.innerHTML = '<div class="kl-daftar">' + cats.map(function (c, ci) {
        var mine = order.filter(function (k) { return groups[k] === c; });
        return '<section class="kl"><h3 class="rte-view">' + rich(c) + "</h3>" +
          (mine.length ? '<div class="kl-isi">' + mine.map(function (k) { return '<button type="button" data-out="' + k + '"><span class="rte-view">' + rich(items[k]) + "</span>" + icon("silang", 18, 3) + '<span class="sr">Keluarkan</span></button>'; }).join("") + "</div>" : "") +
          (name ? '<button type="button" data-in="' + ci + '" class="kl-taruh">Taruh ' + esc(name) + " di sini</button>" : mine.length ? "" : '<p class="kt-kecil">Belum ada isinya</p>') + "</section>";
      }).join("") + "</div>";
      math(area);
      var left = free();
      setTray(left.length ? '<p class="baki-judul">Belum dikelompokkan: ' + left.length + '</p><div class="baki-isi baki-item">' + left.map(function (k) {
        return '<button type="button" data-k="' + k + '" class="rte-view' + (k === act ? " is-aktif" : "") + '" aria-pressed="' + (k === act) + '">' + rich(items[k]) + "</button>";
      }).join("") + "</div>" : "").onclick = function (e) {
        var b = e.target.closest("[data-k]");
        if (!b) return;
        act = +b.getAttribute("data-k");
        draw();
        focusOn('#ex-baki [data-k="' + act + '"]');
      };
    }
    function focusOn(sel) {
      var el = document.querySelector(sel);
      if (el) el.focus({ preventScroll: true });
    }
    draw();
    area.onclick = function (e) {
      var b = e.target.closest("[data-in],[data-out]");
      if (!b) return;
      if (b.hasAttribute("data-out")) {
        act = +b.getAttribute("data-out");
        groups[act] = "";
        draw();
        focusOn('#ex-baki [data-k="' + act + '"]');
      } else {
        var put = act, ci = b.getAttribute("data-in");
        groups[act] = cats[+ci];
        act = free()[0];
        draw();
        focusOn(act === undefined ? '#ex-q [data-out="' + put + '"]' : '#ex-q [data-in="' + ci + '"]');
      }
      setAns(q, { groups: groups.slice() }, true);
    };
  };

  RENDER[14] = function (q, area) {
    var n = q.payload.blank_count || 0;
    var vals = getAns(q).blanks || [];
    var text = q.payload.cloze_text || "";
    var used = {};
    function blank(k) {
      return '<span class="rp"><b aria-hidden="true">' + (k + 1) + '</b><input type="text" dir="auto" autocomplete="off" autocapitalize="none" spellcheck="false" data-k="' + k + '" value="' + esc(vals[k] || "") + '" aria-label="Rumpang ' + (k + 1) + '"></span>';
    }
    var html = esc(text).replace(/\{\{\s*(\d+)\s*\}\}|\[(\d+)\]/g, function (m, d1, d2) {
      var k = +(d1 || d2) - 1;
      if (k < 0 || k >= n || used[k]) return m;
      used[k] = true;
      return blank(k);
    });
    var rest = "";
    for (var k = 0; k < n; k++) if (!used[k]) rest += blank(k);
    area.innerHTML = (text ? '<div class="rp-teks">' + html + "</div>" : "") + (rest ? '<div class="rp-sisa">' + rest + "</div>" : "");
    area.oninput = function () {
      var out = [];
      for (var k = 0; k < n; k++) { var el = area.querySelector('[data-k="' + k + '"]'); out.push(el ? el.value : ""); }
      setAns(q, { blanks: out });
    };
  };

  RENDER[16] = function (q, area) {
    var pts = q.payload.points || [];
    pairBoard(area, {
      before: q.payload.image_id
        ? '<div class="lg-gambar"><img src="' + media(q.payload.image_id) + '" alt="Gambar dengan bagian bernomor">' + pts.map(function (p, i) {
          return '<button type="button" class="tanda" data-i="' + i + '" style="left:' + (+p.x) + "%;top:" + (+p.y) + '%" aria-label="Bagian ' + (i + 1) + '"><span>' + (i + 1) + "</span></button>";
        }).join("") + "</div>"
        : "",
      rows: pts.map(function (_, i) { return '<span class="ps-kiri ps-no"><span class="bulat" aria-hidden="true">' + (i + 1) + "</span>Bagian " + (i + 1) + "</span>"; }),
      names: pts.map(function (_, i) { return "nama untuk bagian " + (i + 1); }),
      options: q.payload.label_keys || [],
      html: esc,
      values: getAns(q).labels || [],
      change: function (vals) { setAns(q, { labels: vals }, true); },
    });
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
      setPita("keluar", "merah", "ingat", "Kamu sudah " + r.blur_count + " kali keluar dari layar ujian", "Pengawas bisa melihat catatan ini.");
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

  // Di iPhone dan iPad semua browser memakai WebKit, dan di sana fokus halaman
  // hanya mengikuti keyboard: hilang begitu keyboard ditutup, tetapi tidak
  // berubah saat panel notifikasi ditarik. Fokus tidak dipakai di perangkat
  // itu; yang dihitung hanya halaman tersembunyi dan keluar layar penuh.
  var IOS = !!(window.CSS && CSS.supports && CSS.supports("-webkit-touch-callout", "none"));

  document.addEventListener("visibilitychange", function () {
    if (document.visibilityState === "hidden") {
      // Fokus sudah hilang dan tercatat (mis. dari panel notifikasi lalu
      // membuka aplikasi lain): satu kejadian, dicatat sekali.
      if (S.away) { if (S.status === "in_progress" && S.tick) flushAll(); return; }
      S.away = true;
      onLeave("tersembunyi");
      return;
    }
    // Di iOS fokus belum tentu kembali sebelum layar diketuk.
    if (IOS) focusBack();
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
  // Layar ujian tidak memakai <select>, yang popup bawaannya bisa mengambil
  // fokus, jadi tidak ada jendela sah yang mengambil fokus.
  function focusLost() {
    if (IOS || S.away || S.status !== "in_progress" || !S.tick) return;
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
      ov.className = "tutup tutup-putih notranslate";
      ov.setAttribute("translate", "no");
      ov.innerHTML = '<div class="app" data-tepi="pensil"><div class="layar" role="alertdialog" aria-modal="true" aria-labelledby="ex-tr-t">' +
        '<h1 id="ex-tr-t">Matikan terjemahan browser</h1><p class="layar-teks">Terjemahan otomatis mengubah kata-kata di soal. Soal ditutup sampai terjemahan dimatikan, dan kejadian ini tercatat.</p>' +
        '<ol class="langkah-daftar"><li><span class="bulat" aria-hidden="true">1</span>Buka menu browser di pojok kanan atas.</li><li><span class="bulat" aria-hidden="true">2</span>Pilih Terjemahkan, lalu pilih bahasa Indonesia.</li><li><span class="bulat" aria-hidden="true">3</span>Kembali ke sini dan muat ulang soal.</li></ol>' +
        '<div class="layar-kaki"><p>Masih muncul? Panggil pengawas.</p><button type="button" class="tb">Muat ulang soal</button></div></div></div>';
      ov.querySelector("button").addEventListener("click", function () { location.reload(); });
      document.body.appendChild(ov);
      ov.querySelector("button").focus({ preventScroll: true });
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
      applyColor();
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
