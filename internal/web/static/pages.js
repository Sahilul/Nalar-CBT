// pages.js: perilaku halaman operasional admin (monitor, hasil, koreksi, dst).
// Hanya aktif bila halaman memiliki elemen [data-page].
(function () {
  "use strict";

  // Alamat dasar area admin (paths.Admin), dari <meta name="admin-base">.
  var ADM = (document.querySelector('meta[name="admin-base"]') || {}).content || "/dapur";

  // Halaman Token: hitung mundur ke pergantian token berikutnya; saat habis
  // (atau tiap 30 detik) token terbaru diambil dari server. Kalau token
  // berganti, nilai di layar diganti; kalau keadaannya berubah (dibuat atau
  // dicabut di perangkat lain), halaman dimuat ulang.
  (function tokenLive() {
    var box = document.querySelector("[data-token-live]");
    if (!box) return;
    var valEl = box.querySelector("[data-token-value]");
    var cdEl = box.querySelector("[data-token-countdown]");
    var nextEl = box.querySelector("[data-token-next-text]");
    var prevEl = box.querySelector("[data-token-prev]");
    var next = cdEl && cdEl.getAttribute("data-next") ? new Date(cdEl.getAttribute("data-next")) : null;
    var skew = 0, busy = false;
    function pad(n) { return (n < 10 ? "0" : "") + n; }
    function refresh() {
      if (busy) return;
      busy = true;
      fetch(box.getAttribute("data-src"), { credentials: "same-origin", headers: { Accept: "application/json" } })
        .then(function (r) { return r.ok ? r.json() : null; })
        .then(function (j) {
          busy = false;
          if (!j) return;
          skew = new Date(j.server_time).getTime() - Date.now();
          var had = box.getAttribute("data-active") || "";
          if (!!had !== !!j.active || (j.previous && !prevEl)) { location.reload(); return; }
          if (j.active !== had) {
            box.setAttribute("data-active", j.active);
            if (valEl) valEl.textContent = j.active;
          }
          // Baris "Token sebelumnya" ikut diperbarui setiap pergantian.
          if (prevEl) {
            prevEl.hidden = !j.previous;
            var pv = prevEl.querySelector(".font-mono");
            if (j.previous && pv && pv.textContent !== j.previous) {
              pv.textContent = j.previous;
              if (pv.nextSibling) pv.nextSibling.textContent = " masih diterima sampai pukul " + (j.grace_text || "-") + ".";
            }
          }
          next = j.next_at ? new Date(j.next_at) : null;
          if (nextEl && j.next_text) nextEl.textContent = j.next_text;
        })
        .catch(function () { busy = false; });
    }
    function tick() {
      if (cdEl && next) {
        var left = Math.max(0, Math.round((next.getTime() - (Date.now() + skew)) / 1000));
        cdEl.textContent = Math.floor(left / 60) + ":" + pad(left % 60);
        if (left === 0) refresh();
      }
    }
    tick();
    setInterval(tick, 1000);
    setInterval(refresh, 30000);
  })();

  var root = document.querySelector("[data-page]");
  if (!root) return;

  var kind = root.getAttribute("data-page");
  var csrf = root.getAttribute("data-csrf") || "";
  var perms = (root.getAttribute("data-perms") || "").split(",");
  function can(p) { return perms.indexOf(p) >= 0; }
  function $(sel, el) { return (el || root).querySelector(sel); }
  function $$(sel, el) { return Array.prototype.slice.call((el || root).querySelectorAll(sel)); }

  function esc(v) {
    return String(v == null ? "" : v).replace(/[&<>"']/g, function (c) {
      return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c];
    });
  }
  function fmtTime(v) {
    if (!v) return "-";
    var d = new Date(v);
    if (isNaN(d)) return "-";
    var p = function (n) { return (n < 10 ? "0" : "") + n; };
    return p(d.getDate()) + "/" + p(d.getMonth() + 1) + " " + p(d.getHours()) + ":" + p(d.getMinutes());
  }
  function fmtScore(v) { return v == null ? "-" : (Math.round(v * 100) / 100).toString(); }
  function fmtNum(v, n) { return v == null || isNaN(v) ? "-" : Number(v).toFixed(n == null ? 2 : n); }

  // Aksi per baris tabel: pola row-act yang sama dengan DataTable (lihat Acuan UI).
  // Path ikon disalin dari icons.go agar bentuknya sama dengan ikon di template.
  var ICON = {
    trash: '<path d="M4 7h16"/><path d="M10 11v6M14 11v6"/><path d="M6 7l1 13h10l1-13"/><path d="M9 7V4h6v3"/>',
    clock: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
    lock: '<rect x="4.5" y="10.5" width="15" height="10" rx="2"/><path d="M8 10.5V7a4 4 0 0 1 8 0v3.5"/>',
    filecheck: '<path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8l-5-5z"/><path d="M14 3v5h5"/><path d="M9 14l2 2 4-4"/>',
    eye: '<path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12z"/><circle cx="12" cy="12" r="3"/>',
    check: '<rect x="3" y="3" width="18" height="18" rx="3"/><path d="M8 12l3 3 5-6"/>',
    x: '<path d="M6 6l12 12M18 6 6 18"/>',
    play: '<circle cx="12" cy="12" r="9"/><path d="M10 8.5v7l5.5-3.5z"/>',
    pause: '<circle cx="12" cy="12" r="9"/><path d="M10 9v6M14 9v6"/>',
    send: '<path d="M21 3 10 14"/><path d="M21 3l-7 18-4-7-7-4z"/>',
    more: '<circle cx="5.5" cy="12" r="1.2"/><circle cx="12" cy="12" r="1.2"/><circle cx="18.5" cy="12" r="1.2"/>',
    rotate: '<path d="M4 12a8 8 0 1 0 2.4-5.7"/><path d="M4 4v4h4"/>',
    logout: '<path d="M15 4h3a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2h-3"/><path d="M10 16l-4-4 4-4"/><path d="M6 12h10"/>'
  };
  // rowAct(label, act, variant, icon, attrs): variant "" | "primary" | "edit" |
  // "state" | "copy" | "danger" (arti warna: Acuan UI, bagian Tabel).
  function rowAct(label, act, variant, icon, attrs) {
    var svg = icon && ICON[icon] ? '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' + ICON[icon] + "</svg>" : "";
    return '<button type="button" class="row-act' + (variant ? " row-act-" + variant : "") + '" data-act="' + act + '"' + (attrs || "") + ">" + svg + esc(label) + "</button>";
  }
  function rowActs(html) { return html ? '<div class="row-acts">' + html + "</div>" : ""; }

  var STATUS = {
    not_started: ["Belum mulai", "badge-off"],
    in_progress: ["Mengerjakan", "badge-info"],
    paused: ["Jeda", "badge-warn"],
    transition: ["Pindah bagian", "badge-info"],
    blocked: ["Terblokir", "badge-err"],
    submitted: ["Selesai", "badge-ok"],
    graded: ["Dinilai", "badge-ok"]
  };
  function statusBadge(s, blocked) {
    if (blocked && s !== "submitted" && s !== "graded") s = "blocked";
    var m = STATUS[s] || [s || "-", "badge-off"];
    return '<span class="badge ' + m[1] + '">' + esc(m[0]) + "</span>";
  }

  var TYPES = {
    1: "Pilihan ganda", 2: "Uraian", 3: "Listening", 4: "PG kompleks", 5: "Menjodohkan",
    6: "Isian singkat", 7: "Mengurutkan", 8: "Benar/Salah", 9: "Setuju/Tidak", 10: "Menjodohkan banyak",
    11: "Matriks teks", 12: "Matriks checkbox", 13: "Mengelompokkan", 14: "Isi rumpang", 16: "Label gambar"
  };

  // Notifikasi
  var okEl = $("[data-role=ok]"), errEl = $("[data-role=err]"), noteTimer;
  function note(msg, isErr) {
    clearTimeout(noteTimer);
    okEl.classList.add("hidden");
    errEl.classList.add("hidden");
    var el = isErr ? errEl : okEl;
    el.textContent = msg;
    el.classList.remove("hidden");
    noteTimer = setTimeout(function () { el.classList.add("hidden"); }, isErr ? 8000 : 4000);
  }

  // HTTP
  function request(method, url, body, isJSON) {
    var opt = { method: method, headers: { "X-CSRF-Token": csrf, Accept: "application/json" }, credentials: "same-origin" };
    if (body != null) {
      if (isJSON) {
        opt.headers["Content-Type"] = "application/json";
        opt.body = JSON.stringify(body);
      } else if (body instanceof FormData) {
        opt.body = body;
      } else {
        var fd = new URLSearchParams();
        Object.keys(body).forEach(function (k) { fd.append(k, body[k]); });
        opt.body = fd;
      }
    }
    return fetch(url, opt).then(function (r) {
      return r.json().catch(function () { return { ok: false, error: "Respons server tidak valid (" + r.status + ")" }; })
        .then(function (j) {
          if (!r.ok || j.ok === false) {
            var e = new Error(j.error || "Permintaan gagal (" + r.status + ")");
            e.status = r.status;
            e.code = j.code;
            throw e;
          }
          return j;
        });
    });
  }
  function get(url) { return request("GET", url); }
  function post(url, body, isJSON) { return request("POST", url, body, isJSON); }
  function fail(e) { note(e.message || String(e), true); }
  function ask(msg, danger) { return NalarUI.confirm(msg, { danger: !!danger, okText: danger ? "Ya, lanjutkan" : "Ya" }); }

  // Modal
  var modal = $("[data-role=modal]");
  function openModal(title, html) {
    $("[data-role=modal-title]", modal).textContent = title;
    $("[data-role=modal-body]", modal).innerHTML = html;
    modal.classList.remove("hidden");
    document.body.style.overflow = "hidden";
  }
  function closeModal() {
    modal.classList.add("hidden");
    document.body.style.overflow = "";
  }
  modal.addEventListener("click", function (e) {
    if (e.target === modal || e.target.closest("[data-act=modal-close]")) closeModal();
  });
  document.addEventListener("keydown", function (e) {
    if (e.key === "Escape" && !e.defaultPrevented && !modal.classList.contains("hidden")) closeModal();
  });

  // Footer tabel: info jumlah data (pola Desain UI).
  // barOf: footer paginasi ([data-pager-bar], lihat opsPagerBar) milik elemen el.
  function barOf(el) { return el && el.closest ? el.closest("[data-pager-bar]") : null; }
  function setInfo(text, el) {
    var b = barOf(el);
    var t = b ? b.querySelector("[data-role=info]") : $("[data-role=info]");
    if (t) t.textContent = text || "";
  }
  // rangeInfo: teks sama dengan pagerInfo di components.templ
  // ("Menampilkan 1 sampai 50 dari 120") untuk daftar berhalaman.
  function rangeInfo(page, perPage, shown, total) {
    if (!total) return "";
    var from = (page - 1) * perPage + 1;
    return "Menampilkan " + from + " sampai " + (from + shown - 1) + " dari " + total;
  }

  // Pager. Penggambar nomor halaman ada di ui.js (NalarUI.renderPager) agar sama
  // persis dengan tabel lain; lihat opsPagerBar/pagerBar di templ.
  function renderPager(el, page, total, perPage, onPage, onPer) {
    window.NalarUI.renderPager(el, page, total, perPage, onPage, onPer);
  }

  // localPage memotong daftar yang sudah dimuat utuh menjadi halaman, lalu
  // menggambar info + pager di footer yang sama. st = { page, per } disimpan
  // pemanggil agar halaman bertahan saat data diperbarui (mis. monitor live).
  function localPage(pagerEl, list, st, redraw) {
    var per = st.per || 25;
    var pages = Math.max(1, Math.ceil(list.length / per));
    if (!st.page || st.page < 1) st.page = 1;
    if (st.page > pages) st.page = pages;
    var start = (st.page - 1) * per, slice = list.slice(start, start + per);
    setInfo(rangeInfo(st.page, per, slice.length, list.length), pagerEl);
    renderPager(pagerEl, st.page, list.length, per,
      function (p) { st.page = p; redraw(); },
      function (v) { st.per = v === "all" ? 5000 : Number(v); st.page = 1; redraw(); });
    return slice;
  }

  // Simpan pilihan jadwal antar halaman agar operator tidak memilih ulang.
  var schedSel = $("[data-role=schedule]");
  // sfQS menyusun query filter peserta (jurusan/grup/ruang) dari select[data-sf].
  function sfQS() {
    return $$("[data-sf]").filter(function (el) { return el.value; }).map(function (el) {
      return "&" + el.getAttribute("data-sf") + "=" + encodeURIComponent(el.value);
    }).join("");
  }
  function onSF(cb) {
    $$("[data-sf]").forEach(function (el) { el.addEventListener("change", cb); });
  }

  // Sebab "perlu dicek" dari Koreksi AI (internal/ai: Flag*).
  var AI_FLAG = {
    perintah_ke_penilai: "jawaban berisi perintah ke penilai",
    tidak_terbaca: "jawaban tidak terbaca",
    di_luar_topik: "jawaban di luar topik",
    ragu: "AI ragu dengan nilainya"
  };
  function aiFlagText(code) { return AI_FLAG[code] || code; }

  function rememberSchedule(cb) {
    if (!schedSel) return;
    var saved = localStorage.getItem("nalar.schedule");
    if (saved && Array.prototype.some.call(schedSel.options, function (o) { return o.value === saved; })) {
      schedSel.value = saved;
      if (window.NalarUI) window.NalarUI.refresh(schedSel);
    }
    schedSel.addEventListener("change", function () {
      localStorage.setItem("nalar.schedule", schedSel.value);
      cb(schedSel.value);
    });
    if (schedSel.value) cb(schedSel.value);
  }

  function remaining(deadline) {
    if (!deadline) return "-";
    var s = Math.floor((new Date(deadline) - Date.now()) / 1000);
    if (s <= 0) return "Habis";
    var h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), d = s % 60;
    var p = function (n) { return (n < 10 ? "0" : "") + n; };
    return (h ? h + ":" : "") + p(m) + ":" + p(d);
  }

  // Halaman Monitor
  function pageMonitor() {
    var rowsEl = $("[data-role=rows]"), liveEl = $("[data-role=live]"), liveText = $("[data-role=live-text]");
    var qEl = $("[data-role=q]"), roomEl = $("[data-role=room]"), tabsEl = $("[data-role=tabs]");
    var bulkEl = $("[data-role=bulk]"), checkAll = $("[data-role=check-all]"), rowMenu = $("[data-role=row-menu]");
    var pausedEl = $("[data-role=paused]"), pauseBtn = $("[data-act=pause]"), resumeBtn = $("[data-act=resume]");
    var mPager = $("[data-role=pager]");
    var canReset = can("monitor.reset"), canFinish = can("monitor.finish"), canPick = canReset || canFinish;
    var COLS = canPick ? 9 : 8;
    var cardsEl = $("[data-role=sched-cards]"), canPause = can("jadwal.pause");
    var sessEl = $("[data-role=sess]"), openMenu = $("[data-role=open-menu]"), canOpen = can("jadwal.update");
    var snap = null, byId = {}, blurLimit = 3, sid = "", ws = null, retry = 0, pollTimer = null, reloadTimer = null;
    var schedList = [], schedById = {}, schedFilter = "";
    var tab = "all", sel = {}, prevStatus = {}, flashIds = {}, shownIds = [], lastAttn = -1;
    var mst = { page: 1, per: 25 };
    var RUNNING = { in_progress: 1, paused: 1, transition: 1, blocked: 1 };

    function isRunning(r) { return !!RUNNING[r.status]; }
    function isDone(r) { return r.status === "submitted" || r.status === "graded"; }
    function isBlocked(r) { return (r.blocked || r.status === "blocked") && !isDone(r); }
    function secsLeft(r) {
      if (!isRunning(r) || r.status === "paused" || !r.deadline_at) return null;
      return Math.floor((new Date(r.deadline_at) - Date.now()) / 1000);
    }
    function needsAttention(r) {
      if (isBlocked(r)) return true;
      if (r.retake_state === "can_retake") return true; // ulang otomatis: harus mengulang
      if (!isRunning(r)) return false;
      if (blurLimit > 0 && r.blur_count >= blurLimit) return true;
      var s = secsLeft(r);
      return s != null && s < 300;
    }
    function inTab(r, t) {
      if (t === "attention") return needsAttention(r);
      if (t === "running") return isRunning(r);
      if (t === "waiting") return r.status === "not_started";
      if (t === "done") return isDone(r);
      return true;
    }
    function statusKey(r) { return r.status + (r.blocked ? "!" : ""); }
    // Satu peserta bisa ada di lebih dari satu jadwal, jadi baris dikenali
    // dari pasangan jadwal|peserta.
    function rowKey(r) { return r.schedule_id + "|" + r.student_id; }
    function allMode() { return sid === "all"; }
    function schedName(id) { var x = schedById[id]; return x && x.name ? x.name : ""; }
    function clock(at) {
      var t = at ? new Date(at) : null, p2 = function (n) { return (n < 10 ? "0" : "") + n; };
      return t && !isNaN(t) ? p2(t.getHours()) + "." + p2(t.getMinutes()) : "";
    }

    function setLive(state) {
      liveEl.setAttribute("data-state", state);
      liveText.textContent = state === "on" ? "Langsung" : state === "retry" ? "Terputus, menyambung ulang..." : "Belum tersambung";
    }
    function emptyRow(msg) {
      rowsEl.innerHTML = '<tr><td colspan="' + COLS + '" class="mon-c-empty py-8 text-center text-slate-500">' + esc(msg) + "</td></tr>";
    }

    // Data
    function applySnap(s, extra) {
      var old = prevStatus;
      snap = s;
      byId = {};
      prevStatus = {};
      flashIds = {};
      (snap.rows || []).forEach(function (r) {
        var key = rowKey(r), k = statusKey(r);
        byId[key] = r;
        if (old[key] && old[key] !== k) flashIds[key] = true;
        prevStatus[key] = k;
      });
      Object.keys(sel).forEach(function (id) { if (!byId[id]) delete sel[id]; });
      if (extra) {
        if (extra.blur_limit != null) blurLimit = Number(extra.blur_limit) || 0;
        schedList = extra.schedules || [];
        schedById = {};
        schedList.forEach(function (x) { schedById[x.id] = x; });
        if (schedFilter && !schedById[schedFilter]) schedFilter = "";
        if (allMode()) {
          var opt = schedSel.querySelector('option[value="all"]');
          opt.textContent = "Semua jadwal berlangsung (" + schedList.length + ")";
          if (window.NalarUI) window.NalarUI.refresh(schedSel);
        }
        setPaused();
      }
      rowsEl.closest("table").classList.toggle("mon-one", !allMode());
      fillRooms();
      fillSess();
      renderOpenMenu();
      renderCards();
      renderChips();
      render();
    }
    function loadSnapshot() {
      if (!sid) return;
      var want = sid;
      return get(ADM + "/monitor/snapshot?schedule_id=" + encodeURIComponent(sid) + sfQS()).then(function (j) {
        if (want !== sid) return;
        applySnap(j.snapshot, j);
      }).catch(fail);
    }
    // Pesan "row" dari server: satu peserta berubah (mulai, keluar layar,
    // terblokir, pindah bagian, selesai). Baris ditambal di tempat; tabel
    // digambar ulang paling sering 4 kali per detik.
    var renderTimer = null;
    function renderSoon() {
      if (renderTimer) return;
      renderTimer = setTimeout(function () { renderTimer = null; renderCards(); render(); }, 250);
    }
    function applyRow(row) {
      if (!snap || !row) return;
      if (allMode()) {
        if (!schedById[row.schedule_id]) { scheduleReload(); return; } // jadwal baru berlangsung
      } else if (row.schedule_id !== sid) return;
      var key = rowKey(row), cur = byId[key];
      if (cur) Object.assign(cur, row);
      else {
        if (sfQS()) return; // belum tentu lolos filter jurusan/grup
        cur = row;
        snap.rows.push(row);
        byId[key] = row;
      }
      var k = statusKey(cur);
      if (prevStatus[key] && prevStatus[key] !== k) flashIds[key] = true;
      prevStatus[key] = k;
      renderSoon();
    }
    function scheduleReload() {
      clearTimeout(reloadTimer);
      reloadTimer = setTimeout(loadSnapshot, allMode() ? 800 : 300);
    }

    function fillRooms() {
      var names = {};
      (snap.rows || []).forEach(function (r) { if (r.room_name) names[r.room_name] = true; });
      var list = Object.keys(names).sort(function (a, b) { return a.localeCompare(b, "id", { numeric: true }); });
      var cur = roomEl.value;
      roomEl.innerHTML = '<option value="">Semua ruang</option>' + list.map(function (n) {
        return '<option value="' + esc(n) + '"' + (n === cur ? " selected" : "") + ">" + esc(n) + "</option>";
      }).join("");
      if (cur && !names[cur]) roomEl.value = "";
      var wrap = roomEl.closest(".dd") || roomEl;
      wrap.hidden = list.length < 2;
      rowsEl.closest("table").classList.toggle("mon-noroom", !list.length);
      if (window.NalarUI) window.NalarUI.refresh(roomEl);
    }

    // Render
    function baseRows() {
      var room = roomEl.value;
      return (snap.rows || []).filter(function (r) {
        return (!room || r.room_name === room) && (!schedFilter || r.schedule_id === schedFilter) && sessOk(r);
      });
    }
    // Saringan sesi. Bawaan "Sesi yang dibuka": pada jadwal yang sedang
    // membuka sesi, peserta sif lain yang belum mulai disembunyikan supaya
    // tab Belum mulai tidak penuh oleh sif berikutnya.
    function sessOk(r) {
      var v = sessEl ? sessEl.value : "";
      if (!v) return true;
      if (v !== "open") return r.session_name === v;
      var x = schedById[r.schedule_id];
      if (!x || !x.open_session_id) return true;
      return r.status !== "not_started" || r.session_id === x.open_session_id;
    }
    function fillSess() {
      if (!sessEl) return;
      var names = {};
      (snap.rows || []).forEach(function (r) { if (r.session_name) names[r.session_name] = true; });
      var list = Object.keys(names).sort(function (a, b) { return a.localeCompare(b, "id", { numeric: true }); });
      var cur = sessEl.value;
      sessEl.innerHTML = '<option value="open">Sesi yang dibuka</option><option value="">Semua sesi</option>' +
        list.map(function (n) { return '<option value="' + esc(n) + '">' + esc(n) + "</option>"; }).join("");
      sessEl.value = cur === "open" || cur === "" || names[cur] ? cur : "open";
      if (window.NalarUI) window.NalarUI.refresh(sessEl);
    }
    // Menu Lainnya: buka/tutup sesi. Satu jadwal: sesi event jadwal itu.
    // Semua jadwal: sesi bernama sama di semua jadwal hari ini.
    function renderOpenMenu() {
      if (!openMenu) return;
      var svg = function (k) { return '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' + ICON[k] + "</svg>"; };
      var h = "";
      if (allMode()) {
        // Sesi master sama untuk semua jadwal.
        var list = schedList.length ? schedList[0].sessions || [] : [];
        list.forEach(function (s) { h += '<button type="button" class="menu-item" data-open-today="' + esc(s.id) + '" data-name="' + esc(s.name) + '">' + svg("play") + "Buka " + esc(s.name) + " untuk jadwal hari ini</button>"; });
        if (list.length) h += '<button type="button" class="menu-item" data-open-today="">' + svg("pause") + "Tutup semua jadwal hari ini</button>";
      } else {
        var x = schedById[sid];
        if (x) {
          (x.sessions || []).forEach(function (s) {
            if (s.id !== x.open_session_id) h += '<button type="button" class="menu-item" data-open-sess="' + esc(s.id) + '">' + svg("play") + "Buka " + esc(s.name) + "</button>";
          });
          if (x.open_session_id) h += '<button type="button" class="menu-item" data-open-sess="">' + svg("pause") + "Tutup jadwal</button>";
        }
      }
      openMenu.innerHTML = h;
    }
    function openSession(id, sessID) {
      post(ADM + "/monitor/sesi", { schedule_id: id, session_id: sessID }).then(function () {
        var x = schedById[id] || {}, s = (x.sessions || []).filter(function (o) { return o.id === sessID; })[0];
        note(sessID ? (s ? s.name : "Sesi") + " dibuka di " + (x.name || "jadwal") + "." : (x.name || "Jadwal") + " ditutup.");
        loadSnapshot();
      }).catch(fail);
    }
    if (openMenu) openMenu.addEventListener("click", function (e) {
      var b = e.target.closest("[data-open-sess],[data-open-today]");
      if (!b) return;
      if (b.hasAttribute("data-open-sess")) { openSession(sid, b.getAttribute("data-open-sess")); return; }
      var sessID = b.getAttribute("data-open-today"), name = b.getAttribute("data-name");
      ask(sessID ? "Buka " + name + " di semua jadwal hari ini? Jadwal yang belum siap dilewati." : "Tutup semua jadwal hari ini? Peserta yang sedang mengerjakan tetap bisa melanjutkan.").then(function (y) {
        if (!y) return;
        post(ADM + "/monitor/sesi-hari-ini", { session_id: sessID }).then(function (j) {
          note(j.message || "Selesai.");
          loadSnapshot();
        }).catch(fail);
      });
    });
    if (sessEl) sessEl.addEventListener("change", function () { mst.page = 1; render(); });
    function rank(r) { return needsAttention(r) ? 0 : isRunning(r) ? 1 : r.status === "not_started" ? 2 : 3; }

    function renderTabs(base) {
      var n = { all: base.length, attention: 0, running: 0, waiting: 0, done: 0 };
      base.forEach(function (r) {
        if (needsAttention(r)) n.attention++;
        if (isRunning(r)) n.running++;
        else if (r.status === "not_started") n.waiting++;
        else if (isDone(r)) n.done++;
      });
      lastAttn = n.attention;
      Object.keys(n).forEach(function (k) {
        var c = $("[data-count=" + k + "]", tabsEl);
        if (c) c.textContent = n[k];
      });
      var at = $("[data-tab=attention]", tabsEl);
      if (n.attention > 0) at.setAttribute("data-alert", ""); else at.removeAttribute("data-alert");
    }

    function partText(r) {
      if (r.status === "not_started") return "-";
      var total = r.part_total || snap.part_total || 0, cur = Number(r.current_part) + 1;
      if (total && cur > total) cur = total;
      return total ? cur + "/" + total : String(cur);
    }
    function leftHTML(r) {
      if (r.status === "paused") return '<span class="font-semibold text-amber-700">Dijeda</span>';
      var s = secsLeft(r);
      if (s == null) return "-";
      return '<span class="font-mono' + (s < 300 ? " mon-late" : "") + '" data-deadline="' + esc(r.deadline_at) + '">' + remaining(r.deadline_at) + "</span>";
    }
    function blurHTML(r) {
      if (!r.blur_count) return '<span class="text-slate-400">0</span>';
      var hit = blurLimit > 0 && r.blur_count >= blurLimit;
      return '<span class="' + (hit ? "mon-warn" : "font-semibold text-slate-700") + '"' +
        (hit ? ' title="Mencapai batas ' + blurLimit + ' kali"' : "") + ">" + r.blur_count + "</span>";
    }
    function menuItems(r) {
      var items = [];
      if (isRunning(r) && r.attempt_id) {
        if (canReset) items.push(["extend", "Tambah waktu", "clock"]);
        if (canFinish) items.push(["finish", "Selesaikan", "filecheck"]);
      }
      if (canReset && r.attempt_id && r.retake_state === "can_retake") items.push(["stop-retake", "Hentikan ulang", "x"]);
      if (canReset && r.attempt_id && r.status !== "not_started") items.push(["reset", isDone(r) ? "Reset ujian (izinkan ulang)" : "Reset ujian", "rotate", true]);
      if (canReset) items.push(["reset-login", "Reset login", "logout"]);
      return items;
    }
    // retakeBadge: label ulang otomatis di kolom status.
    function retakeBadge(r) {
      if (r.ai_pending) return ' <span class="badge badge-info">Menunggu AI</span>';
      if (r.retake_state === "can_retake") return ' <span class="badge badge-warn">Harus diulang</span>';
      if (r.try_no > 1) return ' <span class="badge badge-info">Percobaan ' + r.try_no + "</span>";
      return "";
    }
    function rowHTML(r) {
      var id = rowKey(r), attn = needsAttention(r), sn = allMode() ? schedName(r.schedule_id) : "";
      var cls = (attn ? "mon-attn" : "") + (flashIds[id] ? " mon-flash" : "");
      var main = canReset && isBlocked(r) && r.attempt_id ? rowAct("Buka blokir", "unblock", "primary", "lock") : "";
      var more = menuItems(r).length ? rowAct("", "more", "", "more",
        ' aria-haspopup="menu" aria-label="Aksi lain untuk ' + esc(r.student_name) + '" title="Aksi lain"') : "";
      var meta = sn ? ['<span class="font-semibold text-slate-700">' + esc(sn) + "</span>", esc(r.exam_no)] : [esc(r.exam_no)];
      if (r.room_name) meta.push(esc(r.room_name));
      if (r.session_name) meta.push(esc(r.session_name));
      var place = [r.room_name, r.session_name].filter(Boolean).map(esc).join(" · ");
      if (r.status !== "not_started") meta.push("Bagian " + partText(r));
      if (r.blur_count) meta.push(blurHTML(r) + " keluar layar");
      var left = leftHTML(r);
      if (left !== "-") meta.push(left);
      return '<tr data-key="' + esc(id) + '"' + (cls.trim() ? ' class="' + cls.trim() + '"' : "") + ">" +
        (canPick ? '<td class="mon-check mon-c-chk"><input type="checkbox" class="chk" name="ids" value="' + esc(id) + '"' +
          (sel[id] ? " checked" : "") + ' aria-label="Pilih ' + esc(r.student_name) + '"/></td>' : "") +
        '<td class="mon-c-who"><span class="font-semibold text-slate-900">' + esc(r.student_name) + '</span><span class="mon-sub"><span class="nw">' + esc(r.exam_no) + "</span>" +
          '<span class="mon-sub-md">' + (sn ? ' · <span class="nw">' + esc(sn) + "</span>" : "") + (place ? ' · <span class="nw">' + place + "</span>" : "") +
          (r.status !== "not_started" ? ' · <span class="nw">Bagian ' + partText(r) + "</span>" : "") + "</span></span></td>" +
        '<td class="mon-c-meta">' + meta.join(" · ") + "</td>" +
        '<td class="mon-c-sched">' + esc(sn) + "</td>" +
        '<td class="mon-c-room">' + (place || '<span class="text-slate-400">-</span>') + "</td>" +
        '<td class="mon-c-stat">' + statusBadge(r.status, r.blocked) + retakeBadge(r) + "</td>" +
        '<td class="mon-c-part font-mono">' + partText(r) + "</td>" +
        '<td class="mon-c-blur">' + blurHTML(r) + "</td>" +
        '<td class="mon-c-left">' + left + "</td>" +
        '<td class="mon-c-act whitespace-nowrap text-right">' + rowActs(main + more) + "</td></tr>";
    }

    function render() {
      if (!snap) return;
      var base = baseRows();
      renderTabs(base);
      var q = qEl.value.trim().toLowerCase();
      var list = base.filter(function (r) {
        if (!inTab(r, tab)) return false;
        return !q || String(r.student_name).toLowerCase().indexOf(q) >= 0 || String(r.exam_no).toLowerCase().indexOf(q) >= 0;
      });
      list.sort(function (a, b) {
        var d = rank(a) - rank(b);
        if (d) return d;
        var sa = secsLeft(a), sb = secsLeft(b);
        if (sa != null && sb != null && sa !== sb) return sa - sb;
        return String(a.student_name).localeCompare(String(b.student_name), "id");
      });
      var shown = localPage(mPager, list, mst, render);
      shownIds = shown.map(rowKey);
      if (!list.length) {
        var msg = allMode() && !schedList.length ? "Tidak ada jadwal yang sedang berlangsung. Pilih jadwal tertentu di atas untuk melihat jadwal lain." :
          !(snap.rows || []).length ? (allMode() ? "Belum ada peserta di jadwal yang berlangsung." : "Belum ada peserta terdaftar di jadwal ini.") :
          q ? "Tidak ada peserta yang cocok dengan pencarian." : "Tidak ada peserta di tab ini.";
        emptyRow(msg);
      } else {
        rowsEl.innerHTML = shown.map(rowHTML).join("");
      }
      flashIds = {};
      updateBulk();
      // Menu baris yang sedang terbuka ikut digambar ulang di tombol barunya.
      if (menuFor) {
        var r = byId[menuFor], btn = rowsEl.querySelector('tr[data-key="' + menuFor + '"] [data-act=more]');
        if (r && btn) openRowMenu(btn, r, false); else closeRowMenu();
      }
    }

    // Pilih & aksi massal
    function selCount() { return Object.keys(sel).length; }
    function updateBulk() {
      var n = selCount();
      if (bulkEl) {
        bulkEl.hidden = n === 0;
        $("[data-role=bulk-n]", bulkEl).textContent = n;
      }
      if (checkAll) {
        var on = shownIds.filter(function (id) { return sel[id]; }).length;
        checkAll.checked = shownIds.length > 0 && on === shownIds.length;
        checkAll.indeterminate = on > 0 && on < shownIds.length;
      }
    }
    rowsEl.addEventListener("change", function (e) {
      var c = e.target;
      if (!c.matches || !c.matches("input[name=ids]")) return;
      if (c.checked) sel[c.value] = true; else delete sel[c.value];
      updateBulk();
    });
    if (checkAll) checkAll.addEventListener("change", function () {
      shownIds.forEach(function (id) { if (checkAll.checked) sel[id] = true; else delete sel[id]; });
      $$("input[name=ids]", rowsEl).forEach(function (c) { c.checked = checkAll.checked; });
      updateBulk();
    });

    function bulkReport(action, j, minutes) {
      var done = j.done || 0, skip = j.skipped || 0, failed = j.failed || 0;
      var head = {
        extend: "Waktu ditambah " + minutes + " menit untuk " + done + " peserta.",
        "reset-login": "Login direset untuk " + done + " peserta.",
        finish: "Ujian " + done + " peserta diselesaikan.",
        reset: "Ujian " + done + " peserta direset."
      }[action];
      var why = {
        extend: "tidak sedang mengerjakan",
        finish: "belum mulai atau sudah selesai",
        reset: "belum mulai",
        "reset-login": "tidak terdaftar di jadwalnya"
      }[action];
      var msg = head + (skip ? " " + skip + " dilewati karena " + why + "." : "") + (failed ? " " + failed + " gagal, coba lagi." : "");
      note(msg, done === 0 && (failed > 0 || skip > 0));
    }
    function runBulk(action, ids, extra) {
      var body = { targets: ids.map(function (k) { var p = k.split("|"); return { schedule_id: p[0], student_id: p[1] }; }) };
      if (extra) Object.keys(extra).forEach(function (k) { body[k] = extra[k]; });
      return post(ADM + "/monitor/bulk/" + action, body, true).then(function (j) {
        bulkReport(action, j, body.minutes);
        sel = {};
        loadSnapshot();
      }).catch(fail);
    }
    function askMinutes() {
      return NalarUI.prompt("Tambah waktu berapa menit? (1-240)", "5", { type: "number", okText: "Tambah" }).then(function (m) {
        if (m == null) return null;
        var n = parseInt(m, 10);
        if (!(n >= 1 && n <= 240)) { note("Menit harus 1-240.", true); return null; }
        return n;
      });
    }
    if (bulkEl) bulkEl.addEventListener("click", function (e) {
      var b = e.target.closest("[data-bulk],[data-act=bulk-clear]");
      if (!b || !sid) return;
      if (b.getAttribute("data-act") === "bulk-clear") { sel = {}; render(); return; }
      var action = b.getAttribute("data-bulk"), ids = Object.keys(sel), n = ids.length;
      if (!n) return;
      if (action === "extend") {
        askMinutes().then(function (m) { if (m) runBulk("extend", ids, { minutes: m }); });
      } else if (action === "reset-login") {
        runBulk("reset-login", ids);
      } else if (action === "finish") {
        ask("Selesaikan paksa ujian " + n + " peserta terpilih? Jawaban yang tersimpan langsung dinilai.", true).then(function (y) { if (y) runBulk("finish", ids); });
      } else if (action === "reset") {
        ask("Reset ujian " + n + " peserta terpilih? Semua jawaban mereka dihapus dan status kembali ke belum mulai.", true).then(function (y) { if (y) runBulk("reset", ids); });
      }
    });

    // Aksi per baris
    var menuFor = null, menuBtn = null;
    function closeRowMenu() {
      if (!rowMenu || rowMenu.hidden) return;
      rowMenu.hidden = true;
      menuFor = null;
      if (menuBtn) menuBtn.setAttribute("aria-expanded", "false");
    }
    function placeRowMenu() {
      if (!menuBtn || rowMenu.hidden) return;
      var b = menuBtn.getBoundingClientRect(), w = rowMenu.offsetWidth, h = rowMenu.offsetHeight;
      if (b.bottom < 0 || b.top > window.innerHeight) { closeRowMenu(); return; }
      var left = Math.max(8, Math.min(b.right - w, window.innerWidth - w - 8));
      var top = b.bottom + 6;
      if (top + h > window.innerHeight - 8) top = Math.max(8, b.top - h - 6);
      rowMenu.style.left = left + "px";
      rowMenu.style.top = top + "px";
    }
    function openRowMenu(btn, r, focus) {
      var items = menuItems(r);
      if (!items.length) { closeRowMenu(); return; }
      rowMenu.innerHTML = items.map(function (it) {
        return '<button type="button" role="menuitem" class="menu-item' + (it[3] ? " text-red-700" : "") + '" data-mact="' + it[0] + '">' +
          '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' +
          (ICON[it[2]] || "") + "</svg>" + esc(it[1]) + "</button>";
      }).join("");
      rowMenu.hidden = false;
      menuFor = rowKey(r);
      menuBtn = btn;
      btn.setAttribute("aria-expanded", "true");
      placeRowMenu();
      var first = rowMenu.querySelector(".menu-item");
      if (focus !== false && first) first.focus({ preventScroll: true });
    }
    document.addEventListener("click", function (e) {
      if (rowMenu && !rowMenu.hidden && !rowMenu.contains(e.target) && !(menuBtn && menuBtn.contains(e.target))) closeRowMenu();
    });
    // Fase capture: berjalan sebelum handler Escape modal, yang melihat
    // defaultPrevented dan tidak ikut menutup.
    document.addEventListener("keydown", function (e) {
      if (e.key === "Escape" && rowMenu && !rowMenu.hidden) {
        e.preventDefault();
        var b = menuBtn;
        closeRowMenu();
        if (b) b.focus();
      }
    }, true);
    window.addEventListener("resize", closeRowMenu);
    window.addEventListener("scroll", placeRowMenu, true);

    function rowAction(act, r) {
      var aid = r.attempt_id, name = r.student_name;
      if (act === "unblock") {
        post(ADM + "/monitor/unblock", { attempt_id: aid }).then(function () { note("Blokir " + name + " dibuka."); loadSnapshot(); }).catch(fail);
      } else if (act === "extend") {
        askMinutes().then(function (n) {
          if (!n) return;
          post(ADM + "/monitor/extend?minutes=" + n, { attempt_id: aid }).then(function () { note("Waktu " + name + " ditambah " + n + " menit."); loadSnapshot(); }).catch(fail);
        });
      } else if (act === "finish") {
        ask("Selesaikan paksa ujian " + name + "? Jawaban yang tersimpan langsung dinilai.", true).then(function (y) {
          if (y) post(ADM + "/monitor/force-finish", { attempt_id: aid }).then(function () { note("Ujian " + name + " diselesaikan."); loadSnapshot(); }).catch(fail);
        });
      } else if (act === "reset") {
        ask("Reset ujian " + name + "? Semua jawabannya dihapus dan status kembali ke belum mulai.", true).then(function (y) {
          if (y) post(ADM + "/monitor/reset", { attempt_id: aid }).then(function () { note("Ujian " + name + " direset."); loadSnapshot(); }).catch(fail);
        });
      } else if (act === "stop-retake") {
        ask("Hentikan ulang otomatis " + name + "? Nilainya tetap " + (r.score != null ? String(Math.round(r.score * 100) / 100).replace(".", ",") : "-") + " dan peserta bisa mengerjakan ujian lain.", true).then(function (y) {
          if (y) post(ADM + "/monitor/stop-retake", { attempt_id: aid }).then(function () { note("Ulang otomatis " + name + " dihentikan."); loadSnapshot(); }).catch(fail);
        });
      } else if (act === "reset-login") {
        ask("Reset login " + name + "? Peserta harus masuk ulang. Jawaban tidak hilang.").then(function (y) {
          if (y) post(ADM + "/monitor/reset-login", { student_id: r.student_id }).then(function () { note("Login " + name + " direset."); }).catch(fail);
        });
      }
    }
    rowsEl.addEventListener("click", function (e) {
      var b = e.target.closest("[data-act]");
      if (!b) return;
      var r = byId[b.closest("tr").getAttribute("data-key")];
      if (!r) return;
      var act = b.getAttribute("data-act");
      if (act === "more") {
        if (menuFor === rowKey(r)) { closeRowMenu(); return; }
        openRowMenu(b, r);
        return;
      }
      rowAction(act, r);
    });
    if (rowMenu) rowMenu.addEventListener("click", function (e) {
      var b = e.target.closest("[data-mact]");
      if (!b) return;
      var r = byId[menuFor];
      closeRowMenu();
      if (r) rowAction(b.getAttribute("data-mact"), r);
    });

    // Tab, cari, ruang, filter
    tabsEl.addEventListener("click", function (e) {
      var b = e.target.closest("[data-tab]");
      if (!b) return;
      tab = b.getAttribute("data-tab");
      $$("[data-tab]", tabsEl).forEach(function (t) { t.setAttribute("aria-selected", t === b ? "true" : "false"); });
      mst.page = 1;
      render();
    });
    qEl.addEventListener("input", function () { mst.page = 1; render(); });
    roomEl.addEventListener("change", function () { mst.page = 1; render(); });

    var chipsEl = $("[data-role=chips]"), fCount = $("[data-role=filter-count]");
    function chipX(key, name) {
      return '<button type="button" class="-mr-1 grid size-6 place-items-center rounded-full hover:bg-slate-100" data-chip-clear="' + esc(key) +
        '" aria-label="Hapus filter ' + esc(name) + '"><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true">' + ICON.x + "</svg></button>";
    }
    function renderChips() {
      var on = $$("[data-sf]").filter(function (el) { return el.value; });
      if (fCount) { fCount.textContent = on.length; fCount.classList.toggle("hidden", !on.length); }
      var sc = allMode() && schedFilter ? '<span class="chip">Jadwal: ' + esc(schedName(schedFilter)) + chipX("__sched", "Jadwal") + "</span>" : "";
      chipsEl.hidden = !on.length && !sc;
      chipsEl.innerHTML = sc + on.map(function (el) {
        var lab = $("label[for=" + el.id + "]"), name = lab ? lab.textContent : "";
        var text = el.options[el.selectedIndex] ? el.options[el.selectedIndex].text : el.value;
        return '<span class="chip">' + esc(name) + ": " + esc(text) +
          '<button type="button" class="-mr-1 grid size-6 place-items-center rounded-full hover:bg-slate-100" data-chip-clear="' + esc(el.getAttribute("data-sf")) +
          '" aria-label="Hapus filter ' + esc(name) + '"><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true">' + ICON.x + "</svg></button></span>";
      }).join("");
    }
    function clearSF(name) {
      $$("[data-sf]").forEach(function (el) {
        if (name && el.getAttribute("data-sf") !== name) return;
        el.value = "";
        if (window.NalarUI) window.NalarUI.refresh(el);
      });
      renderChips();
      mst.page = 1;
      loadSnapshot();
    }
    chipsEl.addEventListener("click", function (e) {
      var b = e.target.closest("[data-chip-clear]");
      if (!b) return;
      if (b.getAttribute("data-chip-clear") === "__sched") { pickSched(""); return; }
      clearSF(b.getAttribute("data-chip-clear"));
    });
    var fClear = $("[data-act=filter-clear]");
    if (fClear) fClear.addEventListener("click", function () {
      clearSF("");
      var d = fClear.closest("details");
      if (d) d.open = false;
    });
    onSF(function () { renderChips(); mst.page = 1; loadSnapshot(); });

    // Pita jeda: satu jadwal = jam jeda + tombol Lanjutkan; semua jadwal =
    // daftar jadwal yang dijeda (dilanjutkan dari kartunya).
    function setPaused() {
      var paused = schedList.filter(function (x) { return x.paused; }), txt = $("[data-role=paused-text]", pausedEl);
      pausedEl.classList.toggle("hidden", !paused.length);
      if (resumeBtn) resumeBtn.hidden = allMode();
      if (pauseBtn) { pauseBtn.hidden = allMode() || paused.length > 0; pauseBtn.disabled = !sid; }
      if (!paused.length) return;
      if (!allMode()) {
        var at = clock(paused[0].paused_at);
        txt.innerHTML = "<strong>Jadwal dijeda</strong>" + (at ? " sejak " + at : "") + ". Peserta melihat layar jeda dan waktunya berhenti.";
        return;
      }
      txt.innerHTML = "<strong>" + paused.length + " jadwal dijeda</strong>: " + paused.map(function (x) {
        var at = clock(x.paused_at);
        return esc(x.name) + (at ? " (sejak " + at + ")" : "");
      }).join(", ") + ". Lanjutkan dari kartu jadwalnya.";
    }
    function pauseSchedule(id, name, on) {
      var go = on ? ask("Jeda seluruh peserta yang sedang mengerjakan " + (name || "jadwal ini") + "? Waktu berhenti sampai dilanjutkan.", true) : Promise.resolve(true);
      go.then(function (y) {
        if (!y) return;
        post(ADM + "/monitor/" + (on ? "pause" : "resume"), { schedule_id: id }).then(function (j) {
          note((name || "Jadwal") + (on ? " dijeda (" : " dilanjutkan (") + j.attempts + " peserta).");
          loadSnapshot();
        }).catch(fail);
      });
    }
    if (pauseBtn) pauseBtn.addEventListener("click", function () { if (sid && !allMode()) pauseSchedule(sid, "", true); });
    if (resumeBtn) resumeBtn.addEventListener("click", function () { if (sid && !allMode()) pauseSchedule(sid, "", false); });

    // Kartu per jadwal (mode semua jadwal)
    function renderCards() {
      if (!allMode() || !schedList.length) { cardsEl.hidden = true; cardsEl.innerHTML = ""; return; }
      var st = {};
      schedList.forEach(function (x) { st[x.id] = { total: 0, run: 0, wait: 0, done: 0, attn: 0 }; });
      (snap.rows || []).forEach(function (r) {
        var c = st[r.schedule_id];
        if (!c) return;
        c.total++;
        if (isRunning(r)) c.run++; else if (r.status === "not_started") c.wait++; else if (isDone(r)) c.done++;
        if (needsAttention(r)) c.attn++;
      });
      cardsEl.hidden = false;
      cardsEl.innerHTML = schedList.map(function (x) {
        var c = st[x.id], on = schedFilter === x.id;
        var sub = [x.event_name, x.open_session ? x.open_session + " dibuka" : "Tertutup"].filter(Boolean).map(esc).join(" · ");
        var svgI = function (k) { return '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' + ICON[k] + "</svg>"; };
        var openItems = canOpen ? (x.sessions || []).filter(function (s) { return s.id !== x.open_session_id; }).map(function (s) {
          return '<button type="button" class="menu-item" data-card-act="open" data-sess="' + esc(s.id) + '">' + svgI("play") + "Buka " + esc(s.name) + "</button>";
        }).join("") + (x.open_session_id ? '<button type="button" class="menu-item" data-card-act="open" data-sess="">' + svgI("pause") + "Tutup jadwal</button>" : "") : "";
        var items = openItems + (canPause ? '<button type="button" class="menu-item" data-card-act="' + (x.paused ? "resume" : "pause") + '">' +
            '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' +
            (x.paused ? ICON.play : ICON.pause) + "</svg>" + (x.paused ? "Lanjutkan jadwal" : "Jeda jadwal") + "</button>" : "") +
          '<button type="button" class="menu-item" data-card-act="msg" data-modal-open="mon-msg"><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' + ICON.send + "</svg>Kirim pesan</button>" +
          '<button type="button" class="menu-item" data-card-act="only"><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' + ICON.eye + "</svg>Buka jadwal ini saja</button>";
        return '<div class="sched-card' + (on ? " is-on" : "") + '" data-sched="' + esc(x.id) + '">' +
          '<button type="button" class="sched-card-main" data-card-act="pick" aria-pressed="' + (on ? "true" : "false") + '">' +
            '<span class="sched-card-title">' + esc(x.name) + "</span>" +
            (sub ? '<span class="sched-card-sub">' + sub + "</span>" : "") +
            '<span class="sched-card-stats"><strong>' + c.run + "</strong>/" + c.total + " mengerjakan · " + c.wait + " belum · " + c.done + " selesai</span>" +
            ((c.attn || x.paused) ? '<span class="sched-card-flags">' +
              (c.attn ? '<span class="badge badge-err">' + c.attn + " perlu perhatian</span>" : "") +
              (x.paused ? '<span class="badge badge-warn">Dijeda</span>' : "") + "</span>" : "") +
          "</button>" +
          '<details class="menu sched-card-menu" data-menu><summary class="row-act" aria-label="Aksi ' + esc(x.name) + '" title="Aksi jadwal">' +
            '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' + ICON.more + "</svg></summary>" +
            '<div class="menu-panel">' + items + "</div></details>" +
        "</div>";
      }).join("");
    }
    function pickSched(id) {
      schedFilter = id;
      mst.page = 1;
      renderCards();
      renderChips();
      render();
    }
    cardsEl.addEventListener("click", function (e) {
      var b = e.target.closest("[data-card-act]");
      if (!b) return;
      var id = b.closest("[data-sched]").getAttribute("data-sched"), x = schedById[id] || {}, act = b.getAttribute("data-card-act");
      if (act === "pick") pickSched(schedFilter === id ? "" : id);
      else if (act === "pause" || act === "resume") pauseSchedule(id, x.name, act === "pause");
      else if (act === "msg") prepMsg(id);
      else if (act === "open") openSession(id, b.getAttribute("data-sess"));
      else if (act === "only") { schedSel.value = id; if (window.NalarUI) window.NalarUI.refresh(schedSel); schedSel.dispatchEvent(new Event("change")); }
    });


    // Menu Lainnya
    var allLogin = $("[data-act=reset-login-all]");
    if (allLogin) allLogin.addEventListener("click", function () {
      if (!sid || !snap) { note("Pilih jadwal dulu.", true); return; }
      var ids = (snap.rows || []).map(rowKey);
      if (!ids.length) { note("Belum ada peserta di jadwal ini.", true); return; }
      var where = allMode() ? "di " + schedList.length + " jadwal berlangsung" : "jadwal ini";
      ask("Reset login semua " + ids.length + " peserta " + where + "? Peserta yang sedang login harus masuk ulang. Jawaban tidak hilang.", true).then(function (y) {
        if (y) runBulk("reset-login", ids);
      });
    });

    // Kirim pesan
    var msgForm = $("form[data-role=broadcast]"), msgText = msgForm.message, msgLen = $("[data-role=msg-len]");
    var msgHist = $("[data-role=msg-history]"), msgStatus = $("[data-role=msg-status]");
    var msgTarget = $("[data-role=msg-target]"), msgTargetWrap = $("[data-role=msg-target-wrap]"), msgTo = "";
    function msgCount() { msgLen.textContent = msgText.value.length; }
    function loadMessages() {
      if (!msgTo) { msgHist.innerHTML = '<li class="py-2 text-slate-500">Pilih jadwal dulu.</li>'; return; }
      get(ADM + "/monitor/messages?schedule_id=" + encodeURIComponent(msgTo)).then(function (j) {
        var list = j.messages || [], many = msgTo === "all";
        msgHist.innerHTML = list.length ? list.map(function (m) {
          return '<li class="py-2.5"><div class="flex justify-between gap-3 text-xs text-slate-500"><span>' + esc(m.sent_by_name || "Admin") +
            (many && schedName(m.schedule_id) ? " · " + esc(schedName(m.schedule_id)) : "") +
            "</span><span>" + fmtTime(m.sent_at) + '</span></div><p class="mt-0.5 text-slate-900">' + esc(m.message) + "</p></li>";
        }).join("") : '<li class="py-2 text-slate-500">Belum ada pesan.</li>';
      }).catch(fail);
    }
    // prepMsg menyiapkan modal sebelum dibuka: tujuan bawaan = jadwal yang
    // dipilih, atau semua jadwal berlangsung.
    function prepMsg(target) {
      msgTo = target || sid;
      msgTargetWrap.hidden = !allMode();
      if (allMode()) {
        msgTarget.innerHTML = '<option value="all">Semua jadwal berlangsung (' + schedList.length + ")</option>" + schedList.map(function (x) {
          return '<option value="' + esc(x.id) + '">' + esc(x.name) + (x.event_name ? " · " + esc(x.event_name) : "") + "</option>";
        }).join("");
        msgTarget.value = msgTo;
        if (window.NalarUI) window.NalarUI.refresh(msgTarget);
      }
      var o = schedSel && schedSel.options[schedSel.selectedIndex];
      $("[data-role=msg-sched]").textContent = allMode() ? schedList.length + " jadwal sedang berlangsung" : (o ? o.text : "");
      msgStatus.textContent = "";
      loadMessages();
    }
    $("[data-act=msg-open]").addEventListener("click", function () { prepMsg(""); });
    msgTarget.addEventListener("change", function () { msgTo = msgTarget.value; msgStatus.textContent = ""; loadMessages(); });
    msgText.addEventListener("input", msgCount);
    $$("[data-quick]", msgForm).forEach(function (b) {
      b.addEventListener("click", function () { msgText.value = b.getAttribute("data-quick"); msgCount(); msgText.focus(); });
    });
    msgForm.addEventListener("submit", function (e) {
      e.preventDefault();
      if (!msgTo) { msgStatus.textContent = "Pilih jadwal dulu."; return; }
      var text = msgText.value.trim();
      if (!text) return;
      post(ADM + "/monitor/broadcast", { schedule_id: msgTo, message: text }).then(function (j) {
        msgText.value = "";
        msgCount();
        msgStatus.textContent = msgTo === "all" ? "Terkirim ke " + j.schedules + " jadwal." : "Terkirim ke peserta.";
        loadMessages();
      }).catch(function (err) { msgStatus.textContent = ""; fail(err); });
    });

    // Koneksi langsung (WebSocket)
    function connect() {
      if (ws) { ws.onclose = null; ws.close(); ws = null; }
      if (!sid) return;
      var proto = location.protocol === "https:" ? "wss://" : "ws://";
      try {
        ws = new WebSocket(proto + location.host + ADM + "/monitor/ws?schedule_id=" + encodeURIComponent(sid));
      } catch (e) { setLive("retry"); return; }
      ws.onopen = function () {
        setLive("on");
        // Setelah tersambung ulang, ambil ulang semua data supaya perubahan
        // selama terputus tidak terlewat.
        if (retry > 0) loadSnapshot();
        retry = 0;
      };
      ws.onmessage = function (ev) {
        var m;
        try { m = JSON.parse(ev.data); } catch (e) { return; }
        if (m.type === "row") { applyRow(m.data); return; }
        if (allMode()) {
          if (m.type === "attempt" || m.type === "refresh" || m.type === "snapshot") scheduleReload();
          return;
        }
        if (m.schedule_id && m.schedule_id !== sid) return;
        if (m.type === "snapshot" && !sfQS()) applySnap(m.data);
        else if (m.type === "snapshot" || m.type === "attempt" || m.type === "refresh") scheduleReload();
      };
      ws.onclose = function () {
        setLive("retry");
        ws = null;
        retry = Math.min(retry + 1, 6);
        setTimeout(function () { if (sid) connect(); }, 1000 * retry * 2);
      };
    }

    function select(v) {
      sid = v;
      mst.page = 1;
      snap = null;
      sel = {};
      prevStatus = {};
      schedFilter = "";
      schedList = [];
      clearInterval(pollTimer);
      setPaused();
      renderCards();
      if (!sid) {
        if (ws) { ws.onclose = null; ws.close(); ws = null; }
        setLive("off");
        emptyRow("Pilih jadwal untuk memantau.");
        $$("[data-count]", tabsEl).forEach(function (c) { c.textContent = "0"; });
        updateBulk();
        return;
      }
      emptyRow("Memuat...");
      loadSnapshot();
      connect();
      // Cadangan bila WebSocket terputus (cek tiap 20 detik), plus sinkron
      // penuh tiap 60 detik.
      var ticks = 0;
      pollTimer = setInterval(function () {
        ticks++;
        if (!ws || ws.readyState !== 1 || ticks % 3 === 0) loadSnapshot();
      }, 20000);
    }

    // Hitung mundur per detik; tabel digambar ulang bila jumlah "perlu
    // perhatian" berubah (mis. sisa waktu baru turun di bawah 5 menit).
    setInterval(function () {
      $$("[data-deadline]", rowsEl).forEach(function (el) {
        var d = el.getAttribute("data-deadline");
        el.textContent = remaining(d);
        el.classList.toggle("mon-late", (new Date(d) - Date.now()) < 300000);
      });
      if (snap) {
        var n = baseRows().filter(needsAttention).length;
        if (n !== lastAttn) render();
      }
    }, 1000);

    renderChips();
    // Monitor dibuka di "Semua jadwal berlangsung" kecuali ?jadwal=<id>.
    // Jadwal tunggal yang dipilih tetap diingat untuk halaman lain.
    var first = new URLSearchParams(location.search).get("jadwal") || "all";
    if (!Array.prototype.some.call(schedSel.options, function (o) { return o.value === first; })) first = "all";
    schedSel.value = first;
    if (window.NalarUI) window.NalarUI.refresh(schedSel);
    schedSel.addEventListener("change", function () {
      var v = schedSel.value;
      if (v && v !== "all") { try { localStorage.setItem("nalar.schedule", v); } catch (e) { /* abaikan */ } }
      select(v);
    });
    select(first);
  }

  // Tampilan jawaban (dipakai Hasil & Koreksi)
  function parse(v) {
    if (v == null) return null;
    if (typeof v === "string") { try { return JSON.parse(v); } catch (e) { return v; } }
    return v;
  }
  // stripHTML mengambil teks dari HTML soal. DOMParser tidak memuat gambar
  // atau menjalankan handler (innerHTML pada div lepas tetap menjalankan onerror).
  function stripHTML(h) {
    if (h == null || h === "") return "";
    var doc = new DOMParser().parseFromString(String(h), "text/html");
    return doc.body ? doc.body.textContent || "" : "";
  }
  function answerText(type, payload, ans) {
    ans = parse(ans) || {};
    payload = parse(payload) || {};
    var lbl = function (x) {
      if (x == null || x === "") return "-";
      var t = stripHTML(String(x)).replace(/\s+/g, " ").trim();
      return esc(t || (/<(img|audio|video)/i.test(String(x)) ? "[media]" : String(x)));
    };
    var list = function (a) { return (a || []).map(lbl).join(", "); };
    switch (Number(type)) {
      case 1: case 3: case 15: return ans.choice ? esc(ans.choice) : "-";
      case 4: return list(ans.choices) || "-";
      case 2: case 6: case 9: {
        var imgs = (ans.images || []).map(function (id) {
          var u = ADM + "/media/" + encodeURIComponent(id) + "/file";
          return '<a href="' + u + '" target="_blank" rel="noopener"><img src="' + u + '" alt="Lampiran jawaban" class="size-24 rounded-lg border border-slate-200 object-cover"></a>';
        }).join("");
        var txt = ans.text ? '<div class="whitespace-pre-wrap">' + esc(ans.text) + "</div>" : "";
        if (imgs) txt += '<div class="mt-2 flex flex-wrap gap-2">' + imgs + "</div>";
        return txt || "-";
      }
      case 5: case 10: return (ans.pairs || []).map(function (p) { return lbl(p.left) + " - " + lbl(p.right); }).join("<br>") || "-";
      case 7: return list(ans.order) || "-";
      case 8: return (ans.booleans || []).map(function (b) { return b === true ? "B" : b === false ? "S" : "-"; }).join(", ") || "-";
      case 11: return list(ans.cells) || "-";
      case 12: return (ans.checks || []).map(function (r) { return Array.isArray(r) ? r.map(esc).join("/") : esc(r); }).join("; ") || "-";
      case 13: return (ans.groups || []).map(function (g) { return Array.isArray(g) ? g.map(lbl).join(", ") : lbl(g); }).join(" | ") || "-";
      case 14: return list(ans.blanks) || "-";
      case 16: return list(ans.labels) || "-";
    }
    return esc(JSON.stringify(ans));
  }

  function keyAnswerText(type, payload, key) {
    var k = parse(key) || {};
    var t = Number(type);
    if (t === 2 || t === 9) return k.reference ? '<div class="whitespace-pre-wrap">' + esc(k.reference) + "</div>" : "-";
    if (t === 6) return (k.texts || []).map(esc).join(" / ") || "-";
    return answerText(type, payload, key);
  }

  // Halaman Hasil
  function pageHasil() {
    var rowsEl = $("[data-role=rows]"), exportEl = $("[data-role=export]"), pagerEl = $("[data-role=pager]");
    var qEl = $("[data-role=q]"), roomEl = $("[data-role=room]"), tabsEl = $("[data-role=tabs]");
    var sumEl = $("[data-role=summary]"), chipsEl = $("[data-role=chips]"), fCount = $("[data-role=filter-count]");
    var sid = "", page = 1, per = "50", state = "", qTimer = null, rooms = null;
    var loadSeq = 0; // respons lama yang datang terlambat diabaikan
    var STATE = {
      done: null,
      pending: ["Menunggu koreksi", "badge-warn"],
      absent: ["Belum ikut", "badge-off"]
    };

    function stateBadge(r) {
      if (r.state === "pending" && r.ai_pending) return '<span class="badge badge-info">Menunggu AI</span>';
      var m = STATE[r.state];
      return m ? '<span class="badge ' + m[1] + '">' + m[0] + "</span>" : statusBadge(r.status);
    }
    function fmtAvg(v) { return v == null ? "-" : String(Math.round(v * 100) / 100).replace(".", ","); }
    function koreksiURL(r) { return ADM + "/koreksi?jadwal=" + encodeURIComponent(sid) + "&peserta=" + encodeURIComponent(r.student_id); }

    function renderSummary(s) {
      var tiles = [
        ["Peserta", s.registered, ""],
        ["Selesai dinilai", s.finished, s.registered ? Math.round(s.finished / s.registered * 100) + "% dari peserta" : ""],
        ["Rata-rata", fmtAvg(s.average), ""],
        ["Tertinggi", fmtAvg(s.highest), ""],
        ["Terendah", fmtAvg(s.lowest), ""]
      ];
      var html = tiles.map(function (t) {
        return '<div class="stat"><span class="stat-label">' + t[0] + '</span><span class="stat-value">' + esc(t[1]) + "</span>" +
          (t[2] ? '<span class="stat-note">' + esc(t[2]) + "</span>" : "") + "</div>";
      }).join("");
      if (s.pending) {
        html += '<div class="stat"><span class="stat-label">Menunggu koreksi</span><span class="stat-value text-amber-700">' + s.pending + "</span>" +
          '<a class="link text-xs" href="' + ADM + "/koreksi?jadwal=" + encodeURIComponent(sid) + '">Koreksi sekarang</a></div>';
      }
      sumEl.innerHTML = html;
      sumEl.hidden = false;
    }
    function fillRooms(list) {
      var key = list.join("|");
      if (rooms && key === rooms.join("|")) return;
      rooms = list;
      var cur = roomEl.value;
      roomEl.innerHTML = '<option value="">Semua ruang</option>' + list.map(function (n) {
        return '<option value="' + esc(n) + '"' + (n === cur ? " selected" : "") + ">" + esc(n) + "</option>";
      }).join("");
      (roomEl.closest(".dd") || roomEl).hidden = list.length < 2;
      rowsEl.closest("table").classList.toggle("res-noroom", !list.length);
      if (window.NalarUI) window.NalarUI.refresh(roomEl);
    }

    function rowHTML(r) {
      var acts = "";
      if (r.state === "pending" && can("koreksi.view")) {
        acts += '<a class="row-act row-act-primary" href="' + koreksiURL(r) + '"><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' + ICON.check + "</svg>Koreksi</a>";
      }
      if (r.attempt_id && r.state !== "absent" && can("hasil.detail")) {
        acts += rowAct("Detail", "detail", r.state === "pending" ? "" : "primary", "eye", ' data-id="' + esc(r.attempt_id) + '"');
      }
      var sub = [];
      if (r.major_name) sub.push(esc(r.major_name));
      if (r.room_name) sub.push(esc(r.room_name));
      if (r.submitted_at) sub.push(fmtTime(r.submitted_at));
      if (r.blur_count) sub.push("keluar layar " + r.blur_count + "×");
      if (r.try_no > 1) sub.push("percobaan " + r.try_no);
      return "<tr>" +
        '<td class="res-c-who"><span class="font-semibold text-slate-900">' + esc(r.student_name) + '</span><span class="mon-sub"><span class="nw">' + esc(r.exam_no) + "</span>" +
          (sub.length ? '<span class="res-sub-md"> · ' + sub.map(function (x) { return '<span class="nw">' + x + "</span>"; }).join(" · ") + "</span>" : "") + "</span></td>" +
        '<td class="res-c-major">' + (r.major_name ? esc(r.major_name) : '<span class="text-slate-400">-</span>') + "</td>" +
        '<td class="res-c-room">' + (r.room_name ? esc(r.room_name) : '<span class="text-slate-400">-</span>') + "</td>" +
        "<td>" + stateBadge(r) + "</td>" +
        '<td class="res-c-blur">' + (r.state === "absent" ? '<span class="text-slate-400">-</span>' : r.blur_count) + "</td>" +
        '<td class="res-c-time">' + fmtTime(r.submitted_at) + "</td>" +
        '<td class="res-c-try text-right font-mono">' + (r.try_no > 1 ? r.try_no : '<span class="text-slate-400">-</span>') + "</td>" +
        '<td class="text-right font-mono text-base font-extrabold">' + (r.score == null ? '<span class="text-slate-400">-</span>' : fmtScore(r.score)) + "</td>" +
        '<td class="text-right">' + rowActs(acts) + "</td></tr>";
    }

    function load() {
      if (!sid) return;
      setExport();
      rowsEl.innerHTML = '<tr><td colspan="9" class="py-8 text-center text-slate-500">Memuat...</td></tr>';
      var qv = qEl.value.trim();
      var url = ADM + "/hasil/list?schedule_id=" + encodeURIComponent(sid) + "&page=" + page + "&per=" + per + sfQS() +
        (state ? "&state=" + state : "") + (qv ? "&q=" + encodeURIComponent(qv) : "") + (roomEl.value ? "&room=" + encodeURIComponent(roomEl.value) : "");
      var my = ++loadSeq;
      get(url).then(function (j) {
        if (my !== loadSeq) return;
        var list = j.results || [], c = j.counts || {};
        renderSummary(j.summary || {});
        fillRooms(j.rooms || []);
        Object.keys(c).forEach(function (k) { var el = $("[data-count=" + k + "]", tabsEl); if (el) el.textContent = c[k]; });
        $("[data-tab=running]", tabsEl).hidden = !c.running && state !== "running";
        setInfo(rangeInfo(j.page || page, j.per_page || 50, list.length, j.total || 0, "peserta"));
        rowsEl.innerHTML = list.length ? list.map(rowHTML).join("") :
          '<tr><td colspan="9" class="py-8 text-center text-slate-500">' + (qv ? "Tidak ada peserta yang cocok dengan pencarian." :
            state === "pending" ? "Tidak ada yang menunggu koreksi." : state === "absent" ? "Semua peserta sudah ikut." : "Belum ada peserta di sini.") + "</td></tr>";
        renderPager(pagerEl, j.page || page, j.total || 0, j.per_page || 50, function (p) { page = p; load(); },
          function (v) { per = v; page = 1; load(); });
      }).catch(function (e) { if (my === loadSeq) fail(e); });
    }

    // Detail
    var detail = null, items = {}, dFilter = "all";
    function verdict(qid) {
      var v = items[qid];
      if (v == null) return "";
      if (v < 0) return '<span class="badge badge-warn">Menunggu koreksi</span>';
      if (v >= 1) return '<span class="badge badge-ok">Benar</span>';
      if (v > 0) return '<span class="badge badge-info">Sebagian ' + Math.round(v * 100) + "%</span>";
      return '<span class="badge badge-err">Salah</span>';
    }
    function drawDetail() {
      var list = (detail.answers || []).filter(function (a) {
        var v = items[a.question_id];
        if (dFilter === "wrong") return v != null && v >= 0 && v < 1;
        if (dFilter === "doubt") return a.is_doubtful;
        return true;
      });
      $("[data-role=d-list]", modal).innerHTML = list.length ? list.map(function (a) {
        var p = parse(a.payload) || {};
        return '<div class="rounded-xl border border-slate-200 p-3"><div class="mb-1 flex flex-wrap items-center gap-2 text-xs text-slate-500">' +
          '<span class="font-bold text-slate-700">No ' + a.sequence + "</span><span>Bagian " + (a.part_index + 1) + "</span><span>" + esc(TYPES[a.question_type] || "Tipe " + a.question_type) + "</span>" +
          (a.is_doubtful ? '<span class="badge badge-warn">Ragu</span>' : "") + '<span class="ml-auto">' + verdict(a.question_id) + "</span></div>" +
          '<div class="mb-2 text-sm text-slate-700">' + esc(stripHTML(p.text).slice(0, 240)) + "</div>" +
          '<div class="grid gap-2 text-sm sm:grid-cols-2"><div><span class="text-xs text-slate-500">Jawaban</span><div class="font-semibold">' + answerText(a.question_type, a.payload, a.answer) +
          '</div></div><div><span class="text-xs text-slate-500">Kunci</span><div>' + keyAnswerText(a.question_type, a.payload, a.answer_key) + "</div></div></div></div>";
      }).join("") : '<p class="text-slate-500">' + (dFilter === "all" ? "Belum ada jawaban." : "Tidak ada jawaban di saringan ini.") + "</p>";
      $$("[data-dfilter]", modal).forEach(function (b) { b.setAttribute("aria-pressed", b.getAttribute("data-dfilter") === dFilter ? "true" : "false"); });
    }
    // triesHTML: riwayat percobaan ulang otomatis di detail jawaban.
    function triesHTML(tries) {
      if (!tries.length) return "";
      return '<div class="mb-4 overflow-x-auto rounded-lg border border-slate-200"><table class="min-w-full text-left text-sm">' +
        '<caption class="px-3 pt-2 text-left text-xs font-bold text-slate-500">Riwayat percobaan. Jawaban di bawah adalah percobaan terakhir.</caption>' +
        '<thead><tr class="text-xs text-slate-500"><th class="px-3 py-2">Percobaan</th><th class="px-3 py-2">Mulai</th><th class="px-3 py-2">Selesai</th>' +
        '<th class="px-3 py-2 text-right">Keluar layar</th><th class="px-3 py-2 text-right">Nilai</th></tr></thead><tbody class="divide-y divide-slate-100">' +
        tries.map(function (t) {
          return '<tr><td class="px-3 py-2 font-mono">' + t.try_no + '</td><td class="px-3 py-2">' + fmtTime(t.started_at) + '</td><td class="px-3 py-2">' + fmtTime(t.submitted_at) +
            '</td><td class="px-3 py-2 text-right">' + (t.blur_count || 0) + '</td><td class="px-3 py-2 text-right font-mono font-bold">' + (t.score == null ? '<span class="text-slate-400">-</span>' : fmtScore(t.score)) + "</td></tr>";
        }).join("") + "</tbody></table></div>";
    }
    rowsEl.addEventListener("click", function (e) {
      var b = e.target.closest("[data-act=detail]");
      if (!b) return;
      var aid = b.getAttribute("data-id");
      openModal("Detail jawaban", '<p class="text-slate-500">Memuat...</p>');
      get(ADM + "/hasil/detail?attempt_id=" + encodeURIComponent(aid)).then(function (j) {
        detail = j.detail || {};
        items = j.items || {};
        dFilter = "all";
        var pu = ADM + "/hasil/cetak?attempt_id=" + encodeURIComponent(aid);
        var parts = j.parts || [];
        var tries = j.tries || [];
        var svg = function (n) { return '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' + n + "</svg>"; };
        var head = '<div class="mb-4 flex flex-wrap items-start gap-4">' +
          '<div class="min-w-0 flex-1"><div class="font-semibold text-slate-900">' + esc(detail.student_name) + '</div><div class="font-mono text-xs text-slate-500">' + esc(detail.exam_no) + "</div>" +
          '<div class="mt-1">' + statusBadge(detail.status, detail.blocked) + "</div></div>" +
          '<div class="text-right"><div class="text-xs font-bold text-slate-500">' + (tries.length ? "Nilai akhir (tertinggi)" : "Nilai") + '</div><div class="text-2xl font-extrabold">' + fmtScore(detail.score) + "</div>" +
          (parts.length > 1 ? '<div class="text-xs text-slate-500">' + parts.map(function (v, i) { return "Bagian " + (i + 1) + ": " + fmtAvg(v); }).join(" · ") + "</div>" : "") + "</div></div>" +
          triesHTML(tries) +
          '<div class="mb-3 flex flex-wrap items-center justify-between gap-2">' +
          '<div class="btn-group" role="group" aria-label="Saring jawaban">' +
            '<button type="button" class="btn btn-secondary btn-sm" data-dfilter="all">Semua</button>' +
            '<button type="button" class="btn btn-secondary btn-sm" data-dfilter="wrong">Salah saja</button>' +
            '<button type="button" class="btn btn-secondary btn-sm" data-dfilter="doubt">Ragu</button></div>' +
          '<details class="menu" data-menu><summary class="btn btn-secondary btn-sm">' + svg('<path d="M6 9V3h12v6"/><rect x="3" y="9" width="18" height="8" rx="2"/><path d="M6 14h12v7H6z"/>') +
            'Cetak<svg class="menu-caret size-4" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M9 6l6 6-6 6"/></svg></summary>' +
            '<div class="menu-panel"><a class="menu-item" target="_blank" href="' + pu + '">Tanpa kunci jawaban</a>' +
            '<a class="menu-item" target="_blank" href="' + pu + '&kunci=1">Dengan kunci jawaban</a></div></details></div>';
        $("[data-role=modal-body]", modal).innerHTML = head + '<div class="space-y-2" data-role="d-list"></div>';
        drawDetail();
      }).catch(function (err) { closeModal(); fail(err); });
    });
    modal.addEventListener("click", function (e) {
      var b = e.target.closest("[data-dfilter]");
      if (!b || !detail) return;
      dFilter = b.getAttribute("data-dfilter");
      drawDetail();
    });

    // Saringan
    tabsEl.addEventListener("click", function (e) {
      var t = e.target.closest("[data-tab]");
      if (!t) return;
      state = t.getAttribute("data-tab");
      $$("[data-tab]", tabsEl).forEach(function (x) { x.setAttribute("aria-selected", x === t ? "true" : "false"); });
      page = 1;
      load();
    });
    qEl.addEventListener("input", function () {
      clearTimeout(qTimer);
      qTimer = setTimeout(function () { page = 1; load(); }, 300);
    });
    roomEl.addEventListener("change", function () { page = 1; load(); });
    function renderChips() {
      var on = $$("[data-sf]").filter(function (el) { return el.value; });
      if (fCount) { fCount.textContent = on.length; fCount.classList.toggle("hidden", !on.length); }
      chipsEl.hidden = !on.length;
      chipsEl.innerHTML = on.map(function (el) {
        var lab = $("label[for=" + el.id + "]"), name = lab ? lab.textContent : "";
        var text = el.options[el.selectedIndex] ? el.options[el.selectedIndex].text : el.value;
        return '<span class="chip">' + esc(name) + ": " + esc(text) +
          '<button type="button" class="-mr-1 grid size-6 place-items-center rounded-full hover:bg-slate-100" data-chip-clear="' + esc(el.getAttribute("data-sf")) +
          '" aria-label="Hapus filter ' + esc(name) + '"><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true">' + ICON.x + "</svg></button></span>";
      }).join("");
    }
    // Export mengikuti isi tabel: saringan, tab status, pencarian, dan ruang.
    function setExport() {
      var qv = qEl.value.trim();
      exportEl.href = ADM + "/hasil/export?schedule_id=" + encodeURIComponent(sid) + sfQS() +
        (state ? "&state=" + encodeURIComponent(state) : "") + (qv ? "&q=" + encodeURIComponent(qv) : "") +
        (roomEl.value ? "&room=" + encodeURIComponent(roomEl.value) : "");
    }
    function clearSF(name) {
      $$("[data-sf]").forEach(function (el) {
        if (name && el.getAttribute("data-sf") !== name) return;
        el.value = "";
        if (window.NalarUI) window.NalarUI.refresh(el);
      });
      renderChips(); setExport(); page = 1; load();
    }
    chipsEl.addEventListener("click", function (e) {
      var b = e.target.closest("[data-chip-clear]");
      if (b) clearSF(b.getAttribute("data-chip-clear"));
    });
    var fClear = $("[data-act=filter-clear]");
    if (fClear) fClear.addEventListener("click", function () { clearSF(""); var d = fClear.closest("details"); if (d) d.open = false; });
    onSF(function () { renderChips(); setExport(); page = 1; load(); });

    rememberSchedule(function (v) {
      sid = v;
      page = 1;
      exportEl.hidden = !v;
      setExport();
      if (v) load();
    });
    renderChips();
  }

  // Halaman Koreksi
  function pageKoreksi() {
    var schedEl = $("[data-role=ksched]"), studentEl = $("[data-role=kstudent]");
    var pickerEl = $("[data-role=picker]"), qnumsEl = $("[data-role=qnums]"), qheadEl = $("[data-role=qhead]");
    var listEl = $("[data-role=list]"), itemsEl = $("[data-role=items]"), emptyEl = $("[data-role=empty]");
    var tabsEl = $("[data-role=ktabs]"), pagerEl = $("[data-role=pager]"), progEl = $("[data-role=progress]");
    var editable = can("koreksi.save");
    var params = new URLSearchParams(location.search);
    var sid = "", mode = params.get("peserta") ? "student" : "question", qid = params.get("soal") || "", stid = params.get("peserta") || "";
    var state = "pending", page = 1, per = "25", view = null, scheds = [];
    var loadSeq = 0; // respons lama yang datang terlambat diabaikan
    var aiMenu = $("[data-role=ai-menu]"), aiJobsEl = $("[data-role=ai-jobs]"), haltWrap = $("[data-role=ai-halt-wrap]");
    var aiTimer = 0, aiOpen = 0, aiSeq = 0;

    // keyBlocks menampilkan jawaban rujukan dan pedoman penilaian; keduanya
    // dipakai guru dan Koreksi AI.
    function keyBlocks(raw) {
      var k = parse(raw) || {}, ref = k.reference || k.text || "", out = "";
      var label = function (t) { return '<p class="mb-1 text-xs font-bold uppercase tracking-wide text-slate-500">' + t + "</p>"; };
      if (ref) out += label("Jawaban rujukan") + '<p class="kq-key">' + esc(ref) + "</p>";
      if (k.rubric) out += '<div class="' + (ref ? "mt-3" : "") + '">' + label("Pedoman penilaian") + '<p class="kq-key">' + esc(k.rubric) + "</p></div>";
      return out || label("Kunci / rubrik") + '<p class="kq-key">Belum ada kunci atau rubrik.</p>';
    }
    function qLabel(q) { return "No " + q.sequence + (scheds.multiBank ? " · " + q.bank_code : ""); }
    function fmtVal(v) { return v == null ? "" : String(Math.round(v * 100) / 100).replace(".", ","); }

    // Jadwal
    function schedLabel(x) {
      var left = x.total - x.done;
      return x.name + (x.event_name ? " · " + x.event_name : "") + " · " + (left ? left + " belum dikoreksi" : "selesai dikoreksi");
    }
    function loadSchedules(keep) {
      return get(ADM + "/koreksi/schedules").then(function (j) {
        scheds = j.schedules || [];
        if (!scheds.length) {
          schedEl.innerHTML = '<option value="">Tidak ada jadwal</option>';
          if (window.NalarUI) window.NalarUI.refresh(schedEl);
          showEmpty("Belum ada jawaban uraian yang perlu dikoreksi. Jawaban muncul di sini setelah peserta mengumpulkan ujian.");
          return;
        }
        var want = keep || params.get("jadwal") || (function () { try { return localStorage.getItem("nalar.koreksi"); } catch (e) { return ""; } })();
        if (!scheds.some(function (x) { return x.id === want; })) want = scheds[0].id;
        schedEl.innerHTML = scheds.map(function (x) {
          return '<option value="' + esc(x.id) + '"' + (x.id === want ? " selected" : "") + ">" + esc(schedLabel(x)) + "</option>";
        }).join("");
        if (window.NalarUI) window.NalarUI.refresh(schedEl);
        if (!keep) pickSchedule(want);
      }).catch(fail);
    }
    function pickSchedule(id) {
      sid = id;
      try { localStorage.setItem("nalar.koreksi", id); } catch (e) { /* abaikan */ }
      page = 1;
      aiOpen = 0;
      load();
      loadAI();
    }

    // Koreksi AI: banner antrean berhenti, menu, dan jumlah yang masih dinilai.
    // Selama masih ada yang dinilai, keadaan diperiksa tiap 5 detik dan daftar
    // dimuat ulang begitu jumlahnya berkurang (kecuali guru sedang mengetik).
    function loadAI() {
      clearTimeout(aiTimer);
      if (!sid) return;
      var my = ++aiSeq;
      get(ADM + "/koreksi/ai?schedule_id=" + encodeURIComponent(sid)).then(function (j) {
        if (my !== aiSeq) return;
        var h = j.halt, jb = j.jobs || {}, open = jb.open || 0, parts = [];
        haltWrap.hidden = !h;
        if (h) {
          $("[data-role=ai-halt-reason]", haltWrap).textContent = h.reason;
          $("[data-role=ai-halt-at]", haltWrap).textContent = j.halt_at || "";
        }
        if (aiMenu) aiMenu.hidden = !j.enabled;
        if (open) parts.push(h ? open + " jawaban menunggu antrean AI berjalan lagi." : "AI sedang menilai " + open + " jawaban.");
        if (jb.failed) parts.push(jb.failed + " jawaban gagal dinilai AI.");
        aiJobsEl.textContent = parts.join(" ");
        aiJobsEl.hidden = !parts.length;
        if (aiOpen && open < aiOpen) refreshQuiet();
        aiOpen = open;
        if (open && !h) aiTimer = setTimeout(loadAI, 5000);
      }).catch(function () { /* keadaan AI tidak wajib; koreksi tetap bisa dipakai */ });
    }
    function refreshQuiet() {
      var a = document.activeElement;
      if (a && itemsEl.contains(a) && a.matches("input,textarea")) return;
      load();
      loadSchedules(sid);
    }
    if (aiMenu) {
      aiMenu.addEventListener("click", function (e) {
        var b = e.target.closest("[data-act=ai-queue]");
        if (!b || !sid) return;
        aiMenu.removeAttribute("open");
        var m = b.getAttribute("data-ai-mode");
        post(ADM + "/koreksi/ai", { schedule_id: sid, mode: m }).then(function (j) {
          var msg = j.queued ? j.queued + " jawaban masuk antrean AI." : m === "ulangi" ? "Tidak ada jawaban yang gagal dinilai AI." : "Tidak ada jawaban baru untuk dinilai AI.";
          if (j.teacher) msg += " " + j.teacher + " jawaban tetap dikoreksi guru karena soalnya tanpa jawaban rujukan dan pedoman, atau berisi gambar.";
          note(msg);
          aiOpen = 0;
          load();
          loadAI();
        }).catch(fail);
      });
    }
    document.addEventListener("click", function (e) {
      var b = e.target.closest("[data-act=ai-resume]");
      if (!b) return;
      b.disabled = true;
      post(ADM + "/ai/resume", {}).then(function () {
        note("Antrean Koreksi AI berjalan lagi.");
        loadAI();
      }).catch(fail).then(function () { b.disabled = false; });
    });
    schedEl.addEventListener("change", function () { qid = ""; stid = ""; pickSchedule(schedEl.value); });

    function showEmpty(msg) {
      emptyEl.hidden = false;
      emptyEl.textContent = msg;
      listEl.hidden = true;
      pickerEl.hidden = true;
      progEl.hidden = true;
    }

    // Muat
    function load(focusNext) {
      if (!sid) return;
      var qs = "schedule_id=" + encodeURIComponent(sid) + "&state=" + state + "&page=" + page + "&per=" + per;
      if (mode === "question" && qid) qs += "&question_id=" + encodeURIComponent(qid);
      if (mode === "student" && stid) qs += "&student_id=" + encodeURIComponent(stid);
      var my = ++loadSeq;
      return get(ADM + "/koreksi/answers?" + qs).then(function (j) {
        if (my !== loadSeq) return;
        view = j.view;
        // Pilihan soal/peserta bawaan: yang pertama masih punya sisa koreksi.
        if (mode === "question" && !qid && view.questions.length) {
          var q0 = view.questions.filter(function (q) { return q.done < q.total; })[0] || view.questions[0];
          qid = q0.id;
          return load(focusNext);
        }
        if (mode === "student" && !stid && view.students.length) {
          var s0 = view.students.filter(function (x) { return x.done < x.total; })[0] || view.students[0];
          stid = s0.id;
          return load(focusNext);
        }
        render(j);
        if (focusNext) focusFirstPending();
      }).catch(function (e) { if (my === loadSeq) fail(e); });
    }

    // Gambar
    function render(j) {
      emptyEl.hidden = true;
      if (!view.total) { showEmpty("Jadwal ini belum punya jawaban uraian dari peserta yang sudah mengumpulkan."); return; }
      progEl.hidden = false;
      pickerEl.hidden = false;
      listEl.hidden = false;
      var banks = {};
      view.questions.forEach(function (q) { banks[q.bank_code] = 1; });
      scheds.multiBank = Object.keys(banks).length > 1;
      renderProgress();
      $$("[data-mode]").forEach(function (b) { b.setAttribute("aria-pressed", b.getAttribute("data-mode") === mode ? "true" : "false"); });
      $("[data-role=pick-question]").hidden = mode !== "question";
      $("[data-role=pick-student]").hidden = mode !== "student";
      if (mode === "question") {
        qnumsEl.innerHTML = view.questions.map(function (q) {
          var left = q.total - q.done, on = q.id === qid;
          return '<button type="button" class="chip' + (left ? "" : " chip-done") + '" data-q="' + esc(q.id) + '" aria-pressed="' + (on ? "true" : "false") + '"' +
            ' title="' + (left ? left + " belum dikoreksi" : "Semua sudah dikoreksi") + '">' + esc(qLabel(q)) +
            (left ? ' <span class="tab-count">' + left + "</span>" : ' <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 12.5l4.5 4.5L19 7.5"/></svg>') +
            "</button>";
        }).join("");
        var q = qById(qid);
        qheadEl.hidden = !q;
        if (q) qheadEl.innerHTML = questionHead(q);
      } else {
        studentEl.innerHTML = view.students.map(function (x) {
          var left = x.total - x.done;
          return '<option value="' + esc(x.id) + '"' + (x.id === stid ? " selected" : "") + ">" + esc(x.name + " · " + x.exam_no + " · " + (left ? left + " belum" : "selesai")) + "</option>";
        }).join("");
        if (window.NalarUI) window.NalarUI.refresh(studentEl);
        qheadEl.hidden = true;
      }
      $("[data-kcount=pending]", tabsEl).textContent = view.pending_count;
      $("[data-kcount=done]", tabsEl).textContent = view.done_count;
      $("[data-kcount=all]", tabsEl).textContent = view.pending_count + view.done_count;
      renderAITabs();
      $$("[data-state]", tabsEl).forEach(function (t) { t.setAttribute("aria-selected", t.getAttribute("data-state") === state ? "true" : "false"); });
      if (!view.items.length) {
        itemsEl.innerHTML = '<p class="p-8 text-center text-slate-500">' + esc(({
          pending: "Semua jawaban di sini sudah dikoreksi.", done: "Belum ada yang dikoreksi.",
          ai: "Belum ada nilai dari AI.", check: "Tidak ada nilai AI yang perlu dicek.", ai_failed: "Tidak ada jawaban yang gagal dinilai AI."
        })[state] || "Tidak ada jawaban.") + "</p>";
      } else {
        itemsEl.innerHTML = view.items.map(itemHTML).join("");
      }
      setInfo(rangeInfo(j.page || page, j.per_page || 25, view.items.length, view.item_total, "jawaban"));
      renderPager(pagerEl, j.page || page, view.item_total, j.per_page || 25, function (p) { page = p; load(); },
        function (v) { per = v; page = 1; load(); });
    }
    // Tab saringan AI hanya tampil bila ada isinya (atau sedang dipilih).
    function renderAITabs() {
      [["ai", view.ai_count], ["check", view.check_count], ["ai_failed", view.ai_failed_count]].forEach(function (x) {
        $("[data-kcount=" + x[0] + "]", tabsEl).textContent = x[1] || 0;
        $('[data-state="' + x[0] + '"]', tabsEl).hidden = !x[1] && state !== x[0];
      });
    }
    function qById(id) { return view.questions.filter(function (q) { return q.id === id; })[0]; }
    function questionHead(q) {
      var p = parse(q.payload) || {};
      return '<div><p class="mb-1 text-xs font-bold uppercase tracking-wide text-slate-500">' + esc(qLabel(q)) + " · " + esc(TYPES[q.question_type] || "") + "</p>" +
        '<p class="kq-text">' + esc(stripHTML(p.text)) + "</p></div>" +
        "<div>" + keyBlocks(q.answer_key) + "</div>";
    }
    function renderProgress() {
      var pct = view.total ? Math.round(view.done / view.total * 100) : 0;
      $("[data-role=prog-done]").textContent = view.done;
      $("[data-role=prog-total]").textContent = view.total;
      $("[data-role=prog-pct]").textContent = pct + "%";
      var m = $("[data-role=meter]");
      m.setAttribute("aria-valuenow", pct);
      m.classList.toggle("is-full", pct === 100);
      m.firstElementChild.style.width = pct + "%";
    }
    function itemHTML(it) {
      var q = qById(it.question_id) || {}, done = it.score != null;
      var head = mode === "question"
        ? '<span class="font-semibold text-slate-900">' + esc(it.student_name) + '</span><span class="font-mono text-xs text-slate-500">' + esc(it.exam_no) + "</span>"
        : '<span class="font-semibold text-slate-900">' + esc(qLabel(q)) + '</span><span class="text-xs text-slate-500">' + esc(TYPES[q.question_type] || "") + "</span>";
      var qblock = mode === "student" ? '<div class="kq mt-2 border-0 pt-0">' + questionHead(q) + "</div>" : "";
      var byAI = done && it.source === "ai", failed = !done && it.ai_status === "failed", stamp;
      if (byAI) stamp = '<span class="badge badge-info">AI ' + fmtVal(it.score) + "</span>" + (it.ai_flag ? '<span class="badge badge-warn">Perlu dicek</span>' : "");
      else if (done) stamp = '<span class="badge badge-ok">Dinilai ' + fmtVal(it.score) + (it.reviewer_name ? " · " + esc(it.reviewer_name) : "") + "</span>";
      else if (it.ai_status === "queued" || it.ai_status === "running") stamp = '<span class="badge badge-info">Menunggu AI</span>';
      else if (failed) stamp = '<span class="badge badge-err">Gagal AI</span>';
      else stamp = '<span class="badge badge-warn">Belum dikoreksi</span>';
      // Alasan AI hanya untuk guru dan admin; tetap tampil sebagai rujukan
      // setelah guru mengubah nilainya.
      var aiBlock = "";
      if (it.ai_score != null) {
        aiBlock = '<div class="kitem-ai"><p><strong>' + (byAI ? "Alasan AI" : "Nilai AI " + fmtVal(it.ai_score)) + ":</strong> " + esc(it.ai_note || "-") + "</p>" +
          (it.ai_flag ? '<p class="mt-1 text-amber-800"><strong>' + (byAI ? "Perlu dicek" : "Ditandai AI") + ":</strong> " + esc(aiFlagText(it.ai_flag)) + "</p>" : "") + "</div>";
      } else if (failed && it.ai_error) {
        aiBlock = '<div class="kitem-ai kitem-ai-err"><strong>Gagal dinilai AI:</strong> ' + esc(it.ai_error) + "</div>";
      }
      var note = byAI ? "" : it.note || ""; // alasan AI sudah tampil di kitem-ai
      var form = editable ? '<form class="kform" data-attempt="' + esc(it.attempt_id) + '" data-question="' + esc(it.question_id) + '" data-submitted="' + esc(it.submitted_at || "") + '">' +
          '<label class="sr-only" for="ks-' + esc(it.attempt_id + it.question_id) + '">Nilai untuk ' + esc(it.student_name) + "</label>" +
          '<input id="ks-' + esc(it.attempt_id + it.question_id) + '" name="score" type="number" step="any" min="0" max="100" inputmode="decimal" class="field field-sm kscore" value="' + (done ? esc(it.score) : "") + '" required>' +
          '<span class="text-sm text-slate-500">/ 100</span>' +
          '<span class="inline-flex gap-1">' + [0, 50, 100].map(function (n) { return '<button type="button" class="chip" data-quick="' + n + '">' + n + "</button>"; }).join("") + "</span>" +
          '<button type="button" class="link" data-act="note" aria-expanded="' + (note ? "true" : "false") + '">Catatan</button>' +
          '<button type="submit" class="btn btn-primary btn-sm">Simpan</button>' +
          '<span class="text-xs text-slate-500" data-role="saved" aria-live="polite"></span>' +
          '<input name="note" class="field field-sm w-full" maxlength="500" placeholder="Catatan untuk nilai ini (opsional)" aria-label="Catatan" value="' + esc(note) + '"' + (note ? "" : " hidden") + ">" +
        "</form>" : "";
      return '<div class="kitem' + (done ? " is-done" : "") + '" data-key="' + esc(it.attempt_id + "|" + it.question_id) + '"' +
        (byAI ? ' data-src="ai"' : "") + (byAI && it.ai_flag ? " data-flag" : "") + (failed ? " data-failed" : "") + ">" +
        '<div class="flex flex-wrap items-center gap-x-2 gap-y-1">' + head + '<span class="ml-auto flex flex-wrap gap-1.5" data-role="stamps">' + stamp + "</span></div>" + qblock +
        '<div class="kitem-ans">' + (answerText(it.question_type, q.payload, it.answer) || '<span class="text-slate-400">Tidak dijawab</span>') + "</div>" + aiBlock + form + "</div>";
    }

    // Simpan
    function focusFirstPending(after) {
      var forms = $$("form.kform", itemsEl), start = after ? forms.indexOf(after) + 1 : 0;
      for (var i = start; i < forms.length; i++) {
        if (!forms[i].closest(".kitem").classList.contains("is-done")) { forms[i].score.focus(); forms[i].score.select(); return true; }
      }
      return false;
    }
    function save(f) {
      var v = parseFloat(String(f.score.value).replace(",", "."));
      if (!(v >= 0 && v <= 100)) { note("Nilai harus 0 sampai 100.", true); f.score.focus(); return; }
      var item = f.closest(".kitem"), wasDone = item.classList.contains("is-done");
      post(ADM + "/koreksi/save", {
        attempt_id: f.getAttribute("data-attempt"), question_id: f.getAttribute("data-question"),
        submitted_at: f.getAttribute("data-submitted"), score: v, note: f.note.value, agreed: "true"
      }).then(function (j) {
        var r = j.review || {};
        item.classList.add("is-done");
        $("[data-role=stamps]", item).innerHTML = '<span class="badge badge-ok">' + esc("Dinilai " + fmtVal(v) + (r.reviewer_name ? " · " + r.reviewer_name : "")) + "</span>";
        $("[data-role=saved]", f).textContent = "Tersimpan";
        if (item.hasAttribute("data-src")) {
          view.ai_count--;
          if (item.hasAttribute("data-flag")) view.check_count--;
          item.removeAttribute("data-src");
          item.removeAttribute("data-flag");
          renderAITabs();
        }
        if (item.hasAttribute("data-failed")) {
          view.ai_failed_count--;
          item.removeAttribute("data-failed");
          renderAITabs();
        }
        if (!wasDone) {
          view.done++;
          view.pending_count--;
          view.done_count++;
          var qq = qById(f.getAttribute("data-question"));
          if (qq) qq.done++;
          renderProgress();
          $("[data-kcount=pending]", tabsEl).textContent = view.pending_count;
          $("[data-kcount=done]", tabsEl).textContent = view.done_count;
          var chip = qq && $('[data-q="' + qq.id + '"] .tab-count', qnumsEl);
          if (chip) chip.textContent = qq.total - qq.done;
          var cur = scheds.filter(function (x) { return x.id === sid; })[0];
          if (cur) { cur.done++; var o = schedEl.querySelector('option[value="' + sid + '"]'); if (o) { o.textContent = schedLabel(cur); if (window.NalarUI) window.NalarUI.refresh(schedEl); } }
        }
        if (!focusFirstPending(f)) note("Semua jawaban di halaman ini sudah dikoreksi.");
      }).catch(fail);
    }
    itemsEl.addEventListener("submit", function (e) { e.preventDefault(); save(e.target); });
    itemsEl.addEventListener("click", function (e) {
      var b = e.target.closest("[data-quick],[data-act=note]");
      if (!b) return;
      var f = b.closest("form");
      if (b.hasAttribute("data-quick")) { f.score.value = b.getAttribute("data-quick"); save(f); return; }
      var open = f.note.hidden;
      f.note.hidden = !open;
      b.setAttribute("aria-expanded", open ? "true" : "false");
      if (open) f.note.focus();
    });

    // Pilihan
    $$("[data-mode]").forEach(function (b) {
      b.addEventListener("click", function () {
        if (mode === b.getAttribute("data-mode")) return;
        mode = b.getAttribute("data-mode");
        page = 1;
        load();
      });
    });
    qnumsEl.addEventListener("click", function (e) {
      var b = e.target.closest("[data-q]");
      if (!b) return;
      qid = b.getAttribute("data-q");
      page = 1;
      load(true);
    });
    studentEl.addEventListener("change", function () { stid = studentEl.value; page = 1; load(true); });
    $("[data-act=next-student]").addEventListener("click", function () {
      var list = view.students, i = list.map(function (x) { return x.id; }).indexOf(stid);
      for (var n = 1; n <= list.length; n++) {
        var x = list[(i + n) % list.length];
        if (x.done < x.total) { stid = x.id; page = 1; load(true); return; }
      }
      note("Semua peserta sudah dikoreksi.");
    });
    tabsEl.addEventListener("click", function (e) {
      var t = e.target.closest("[data-state]");
      if (!t) return;
      state = t.getAttribute("data-state");
      page = 1;
      load();
    });

    loadSchedules();
  }

  // Halaman Summary
  function pageSummary() {
    var bankEl = $("[data-role=bank]"), genEl = $("[data-act=generate]"), exportEl = $("[data-role=export]");
    var statsEl = $("[data-role=stats]"), rowsEl = $("[data-role=rows]"), metaEl = $("[data-role=meta]"), tabsEl = $("[data-role=tabs]");
    var sPager = $("[data-role=pager]"), sst = { page: 1, per: 25 };
    var bid = "", banks = [], items = [], tab = "all";
    var loadSeq = 0; // respons bank lama yang datang terlambat diabaikan

    function num(v, d) { return v == null ? "-" : Number(v).toFixed(d == null ? 2 : d).replace(".", ","); }
    function pCat(p) { return p < 0.3 ? ["Sukar", "badge-err"] : p <= 0.7 ? ["Sedang", "badge-ok"] : ["Mudah", "badge-info"]; }
    function dCat(d) { return d >= 0.4 ? ["Baik", "text-emerald-700"] : d >= 0.2 ? ["Cukup", "text-slate-700"] : ["Jelek", "text-red-700"]; }
    function rCat(r) { return r >= 0.7 ? "baik" : r >= 0.5 ? "cukup" : "rendah"; }
    function needsRevision(it) { return it.p_value < 0.3 || it.p_value > 0.9 || it.discrimination < 0.2; }
    function inTab(it) {
      if (tab === "revise") return needsRevision(it);
      if (tab === "hard") return it.p_value < 0.3;
      if (tab === "easy") return it.p_value > 0.7;
      return true;
    }

    function bankLabel(b) {
      return b.code + " · " + b.name + " (" + b.question_count + " soal) · " + (b.result_count ? b.result_count + " hasil" : "belum ada hasil");
    }
    get(ADM + "/summary/banks").then(function (j) {
      banks = j.banks || [];
      var want = new URLSearchParams(location.search).get("bank") || (function () { try { return localStorage.getItem("nalar.analisis"); } catch (e) { return ""; } })();
      bankEl.innerHTML = '<option value="">Pilih bank soal...</option>' + banks.map(function (b) {
        return '<option value="' + esc(b.id) + '"' + (b.id === want ? " selected" : "") + ">" + esc(bankLabel(b)) + "</option>";
      }).join("");
      if (window.NalarUI) window.NalarUI.refresh(bankEl);
      if (want && banks.some(function (b) { return b.id === want; })) pick(want);
    }).catch(fail);

    function pick(id) {
      bid = id;
      try { localStorage.setItem("nalar.analisis", id); } catch (e) { /* abaikan */ }
      if (genEl) genEl.disabled = !bid;
      sst.page = 1;
      load();
    }

    function load() {
      setInfo("");
      statsEl.hidden = true;
      metaEl.hidden = true;
      exportEl.hidden = true;
      if (!bid) {
        items = [];
        draw();
        rowsEl.innerHTML = '<tr><td colspan="6" class="py-8 text-center text-slate-500">Pilih bank soal.</td></tr>';
        return;
      }
      rowsEl.innerHTML = '<tr><td colspan="6" class="py-8 text-center text-slate-500">Memuat...</td></tr>';
      var q = encodeURIComponent(bid), my = ++loadSeq;
      var failMine = function (e) { if (my === loadSeq) fail(e); };
      get(ADM + "/summary/bank?bank_id=" + q).then(function (j) {
        if (my !== loadSeq) return;
        var s = j.statistic, scheds = j.schedules || [], fresh = j.new_results || 0;
        if (genEl) genEl.textContent = s ? "Hitung ulang" : "Hitung analisis";
        var lines = [];
        if (s) {
          lines.push("Dihitung " + fmtTime(s.generated_at) + " dari " + s.sample_size + " peserta" +
            (fresh ? ' · <strong class="text-amber-700">' + fresh + " hasil baru sejak itu, hitung ulang untuk memperbarui</strong>" : ""));
        } else {
          lines.push(fresh ? "Belum dihitung. Ada " + fresh + " hasil ujian yang bisa dianalisis; klik Hitung analisis." :
            "Belum ada hasil ujian yang memakai bank ini.");
        }
        if (scheds.length) {
          lines.push('<span class="text-slate-500">Sumber: ' + scheds.map(function (x) {
            return esc(x.name) + (x.event_name ? " · " + esc(x.event_name) : "") + " (" + x.graded + ")";
          }).join(", ") + "</span>");
        }
        metaEl.innerHTML = lines.map(function (l) { return "<p>" + l + "</p>"; }).join("");
        metaEl.hidden = false;
        if (s) {
          exportEl.hidden = false;
          exportEl.href = ADM + "/summary/export?bank_id=" + q;
          statsEl.dataset.stat = JSON.stringify(s);
          renderStats(s);
        }
      }).catch(failMine);
      get(ADM + "/summary/items?bank_id=" + q).then(function (j) {
        if (my !== loadSeq) return;
        items = j.items || [];
        sst.page = 1;
        draw();
        var s = statsEl.dataset.stat ? JSON.parse(statsEl.dataset.stat) : null;
        if (s) renderStats(s);
      }).catch(failMine);
    }

    function renderStats(s) {
      var hard = items.filter(function (it) { return it.p_value < 0.3; }).length;
      var easy = items.filter(function (it) { return it.p_value > 0.7; }).length;
      var tiles = [
        ["Rata-rata", num(s.mean), "terendah " + num(s.min_score) + " · tertinggi " + num(s.max_score)],
        ["Simpangan baku", num(s.std_dev), ""],
        s.reliability_method
          ? ["Reliabilitas (" + esc(s.reliability_method) + ")", num(s.reliability), rCat(s.reliability)]
          : ["Reliabilitas", "-", "Hitung ulang analisis"],
        ["Sebaran soal", items.length ? hard + " · " + (items.length - hard - easy) + " · " + easy : "-", "sukar · sedang · mudah"]
      ];
      statsEl.innerHTML = tiles.map(function (t) {
        return '<div class="stat"><span class="stat-label">' + t[0] + '</span><span class="stat-value">' + t[1] + "</span>" +
          (t[2] ? '<span class="stat-note">' + esc(t[2]) + "</span>" : "") + "</div>";
      }).join("");
      statsEl.hidden = false;
    }

    function distHTML(it) {
      var keys = Object.keys(it.distractors || {});
      if (!keys.length) return '<span class="text-slate-400">-</span>';
      var k = parse(it.answer_key) || {}, correct = k.choice || "";
      var letters = keys.every(function (x) { return /^[A-Z]$/.test(x); });
      keys.sort();
      if (!letters) {
        keys.sort(function (a, b) { return it.distractors[b] - it.distractors[a]; });
        return '<div class="text-xs text-slate-600">' + keys.slice(0, 3).map(function (x) {
          var label;
          try { JSON.parse(x); label = answerText(it.question_type, it.payload, x).replace(/<br>/g, "; ").replace(/<[^>]+>/g, ""); } catch (e) { label = esc(x); }
          return "<div>" + label + ": <b>" + it.distractors[x] + "</b></div>";
        }).join("") + "</div>";
      }
      var n = Math.max(1, it.sample_size);
      return '<div class="dist">' + keys.map(function (x) {
        var c = it.distractors[x], pct = Math.round(c / n * 100);
        return '<span class="' + (x === correct ? "dist-key" : "") + '"' + (x === correct ? ' title="Kunci"' : "") + ">" + esc(x) + "</span>" +
          '<span class="dist-bar"><span style="width:' + pct + '%"></span></span><span>' + c + "</span>";
      }).join("") + "</div>";
    }

    function draw() {
      var n = { all: items.length, revise: 0, hard: 0, easy: 0 };
      items.forEach(function (it) {
        if (needsRevision(it)) n.revise++;
        if (it.p_value < 0.3) n.hard++;
        if (it.p_value > 0.7) n.easy++;
      });
      Object.keys(n).forEach(function (k) { $("[data-count=" + k + "]", tabsEl).textContent = n[k]; });
      var rv = $("[data-tab=revise]", tabsEl);
      if (n.revise) rv.setAttribute("data-alert", ""); else rv.removeAttribute("data-alert");
      var list = items.filter(inTab);
      var shown = localPage(sPager, list, sst, draw);
      if (!bid) return;
      if (!items.length) {
        rowsEl.innerHTML = '<tr><td colspan="6" class="py-8 text-center text-slate-500">Belum ada data analisis. Klik Hitung analisis setelah ada hasil ujian.</td></tr>';
        return;
      }
      if (!list.length) {
        rowsEl.innerHTML = '<tr><td colspan="6" class="py-8 text-center text-slate-500">Tidak ada soal di tab ini.</td></tr>';
        return;
      }
      rowsEl.innerHTML = shown.map(function (it) {
        var p = parse(it.payload) || {}, pc = pCat(it.p_value), dc = dCat(it.discrimination);
        var link = ADM + "/banksoal/" + encodeURIComponent(bid) + "/soal?n=" + it.sequence;
        return "<tr" + (needsRevision(it) ? ' class="mon-attn"' : "") + '><td class="font-mono font-bold">' + it.sequence + "</td>" +
          '<td class="ana-c-text"><div class="ana-text text-slate-800">' + esc(stripHTML(p.text) || "-") + '</div><div class="text-xs text-slate-500">' +
            esc(TYPES[it.question_type] || "") + " · " + it.correct_count + "/" + it.sample_size + " benar</div></td>" +
          '<td class="text-right whitespace-nowrap"><span class="font-mono">' + num(it.p_value) + '</span> <span class="badge ' + pc[1] + '">' + pc[0] + "</span></td>" +
          '<td class="text-right whitespace-nowrap"><span class="font-mono">' + num(it.discrimination) + '</span> <span class="text-xs font-bold ' + dc[1] + '">' + dc[0] + "</span></td>" +
          '<td class="ana-c-dist">' + distHTML(it) + "</td>" +
          '<td class="text-right"><a class="row-act row-act-edit" href="' + link + '"><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 20h4L18.5 9.5a2.1 2.1 0 0 0-3-3L5 17v3z"/></svg>Buka soal</a></td></tr>';
      }).join("");
    }

    tabsEl.addEventListener("click", function (e) {
      var t = e.target.closest("[data-tab]");
      if (!t) return;
      tab = t.getAttribute("data-tab");
      $$("[data-tab]", tabsEl).forEach(function (x) { x.setAttribute("aria-selected", x === t ? "true" : "false"); });
      sst.page = 1;
      draw();
    });
    bankEl.addEventListener("change", function () { statsEl.dataset.stat = ""; pick(bankEl.value); });
    if (genEl) genEl.addEventListener("click", function () {
      if (!bid) return;
      genEl.disabled = true;
      var label = genEl.textContent;
      genEl.textContent = "Menghitung...";
      post(ADM + "/summary/generate", { bank_id: bid }).then(function () {
        note("Analisis selesai dihitung.");
        statsEl.dataset.stat = "";
        load();
        get(ADM + "/summary/banks").then(function (j) { banks = j.banks || banks; });
      }).catch(fail).then(function () {
        genEl.disabled = false;
        if (genEl.textContent === "Menghitung...") genEl.textContent = label;
      });
    });
  }

  // Halaman Ledger
  function pageLedger() {
    var evEl = $("[data-role=event]"), unduhEl = $("[data-role=unduh]"), exportEl = $("[data-role=export]"), printEl = $("[data-role=print]");
    var tableEl = $("[data-role=table]"), lPager = $("[data-role=pager]"), lst = { page: 1, per: 25 };
    var cols = [], rows = [], avgs = [], sortBy = "exam_no";

    function score(v) { return v == null ? "" : String(Math.round(v * 100) / 100).replace(".", ","); }
    function cellHTML(c) {
      if (c.state === "scored") return score(c.score);
      if (c.state === "pending") return '<span class="badge badge-warn" title="Sudah dikumpulkan, menunggu koreksi">Menunggu</span>';
      if (c.state === "running") return '<span class="badge badge-info">Mengerjakan</span>';
      return '<span class="text-slate-400" title="Belum ikut">-</span>';
    }
    function sorted() {
      var list = rows.slice();
      if (sortBy === "rank") list.sort(function (a, b) { return (a.rank || 1e9) - (b.rank || 1e9) || String(a.exam_no).localeCompare(String(b.exam_no)); });
      return list;
    }
    function drawLedger() {
      var list = sorted(), shown = localPage(lPager, list, lst, drawLedger);
      if (!rows.length) { tableEl.innerHTML = '<p class="p-8 text-center text-slate-500">Belum ada nilai pada kegiatan ini.</p>'; return; }
      var sortBtn = function (key, label) {
        return '<button type="button" class="inline-flex items-center gap-1 font-bold uppercase" data-sort="' + key + '" aria-pressed="' + (sortBy === key ? "true" : "false") + '">' + label +
          (sortBy === key ? ' <span aria-hidden="true">↓</span>' : "") + "</button>";
      };
      var head = '<tr><th class="text-left">' + sortBtn("exam_no", "Peserta") + '</th><th class="text-left led-c-major">Jurusan</th>' +
        cols.map(function (c) { return '<th class="text-right" title="' + esc(c.subject_name || "") + '">' + esc(c.schedule_name) + "</th>"; }).join("") +
        '<th class="text-right">Total</th><th class="text-right">Rata-rata</th><th class="text-right">' + sortBtn("rank", "Peringkat") + "</th></tr>";
      var body = shown.map(function (r) {
        return '<tr><td><span class="font-semibold text-slate-900">' + esc(r.student_name) + '</span><span class="mon-sub">' + esc(r.exam_no) + "</span></td>" +
          '<td class="led-c-major">' + (r.major_name ? esc(r.major_name) : '<span class="text-slate-400">-</span>') + "</td>" +
          (r.cells || []).map(function (c) { return '<td class="text-right font-mono">' + cellHTML(c) + "</td>"; }).join("") +
          '<td class="text-right font-mono font-bold">' + (r.average == null ? '<span class="text-slate-400">-</span>' : score(r.total)) + '</td><td class="text-right font-mono">' + (r.average == null ? '<span class="text-slate-400">-</span>' : score(r.average)) +
          '</td><td class="text-right font-mono font-bold">' + (r.rank || '<span class="text-slate-400">-</span>') + "</td></tr>";
      }).join("");
      var foot = '<tr class="led-avg"><td colspan="2" class="font-bold">Rata-rata kelas</td>' +
        avgs.map(function (v) { return '<td class="text-right font-mono font-bold">' + (v == null ? "-" : score(v)) + "</td>"; }).join("") + "<td></td><td></td><td></td></tr>";
      tableEl.innerHTML = '<table class="led-table min-w-full divide-y divide-slate-100 text-left"><thead>' + head + '</thead><tbody class="divide-y divide-slate-100">' + body +
        "</tbody><tfoot>" + foot + "</tfoot></table>";
    }
    tableEl.addEventListener("click", function (e) {
      var b = e.target.closest("[data-sort]");
      if (!b) return;
      sortBy = b.getAttribute("data-sort");
      lst.page = 1;
      drawLedger();
    });
    function loadLedger() {
      var id = evEl.value;
      unduhEl.hidden = !id;
      rows = []; cols = []; avgs = []; lst.page = 1;
      localPage(lPager, rows, lst, drawLedger);
      if (!id) { tableEl.innerHTML = '<p class="p-8 text-center text-slate-500">Pilih kegiatan.</p>'; return; }
      exportEl.href = ADM + "/ledger/export?event_id=" + encodeURIComponent(id) + sfQS();
      printEl.href = ADM + "/ledger/cetak?event_id=" + encodeURIComponent(id) + sfQS();
      tableEl.innerHTML = '<p class="p-8 text-center text-slate-500">Memuat...</p>';
      get(ADM + "/ledger/event?event_id=" + encodeURIComponent(id) + sfQS()).then(function (j) {
        var l = j.ledger || {};
        cols = l.columns || [];
        rows = l.rows || [];
        avgs = l.class_average || [];
        drawLedger();
      }).catch(fail);
    }
    evEl.addEventListener("change", loadLedger);
    onSF(loadLedger);
  }


  // Halaman Setting
  function pageSetting() {
    var loaded = {};
    function showTab(name) {
      $$("[data-tab]").forEach(function (b) { b.classList.toggle("pg-on", b.getAttribute("data-tab") === name); });
      $$("[data-pane]").forEach(function (p) { p.classList.toggle("hidden", p.getAttribute("data-pane") !== name); });
      if (!loaded[name]) {
        loaded[name] = true;
        ({ umum: loadSettings, shortcut: loadShortcuts, device: loadDevices, backup: loadPurge, ai: loadAIUsage })[name]();
      }
      history.replaceState(null, "", "#" + name);
    }
    $("[data-role=tabs]").addEventListener("click", function (e) {
      var b = e.target.closest("[data-tab]");
      if (b) showTab(b.getAttribute("data-tab"));
    });

    // Umum
    var GROUPS = { identitas: "Identitas sekolah", tampilan: "Tampilan ujian", keamanan: "Keamanan" };
    var formEl = $("form[data-role=settings]");
    var editable = formEl.getAttribute("data-editable") === "true";
    function loadSettings() {
      get(ADM + "/setting/data").then(function (j) {
        var items = j.settings || [], order = [], byGroup = {};
        items.forEach(function (it) {
          if (!byGroup[it.group]) { byGroup[it.group] = []; order.push(it.group); }
          byGroup[it.group].push(it);
        });
        var dis = editable ? "" : " disabled";
        formEl.innerHTML = order.map(function (g) {
          return '<div class="card p-5"><h2 class="mb-4 font-bold">' + esc(GROUPS[g] || g) + '</h2><div class="grid gap-4 sm:grid-cols-2">' +
            byGroup[g].map(function (it) {
              var id = "set-" + it.key.replace(/\W/g, "-"), v = it.value == null ? it.default : it.value, input;
              if (it.kind === "bool") {
                input = '<label class="flex items-center gap-2 pt-1"><input type="hidden" name="' + esc(it.key) + '" value="false"><input id="' + id +
                  '" type="checkbox" class="chk" name="' + esc(it.key) + '" value="true"' + (v === "true" ? " checked" : "") + dis + '><span class="text-sm">Aktif</span></label>';
              } else if (it.kind === "color") {
                input = '<input id="' + id + '" type="color" class="h-10 w-20 cursor-pointer rounded-lg border border-slate-300" name="' + esc(it.key) + '" value="' + esc(v || "#2563eb") + '"' + dis + ">";
              } else if (it.kind === "json") {
                input = '<textarea id="' + id + '" class="field w-full font-mono text-xs" rows="3" name="' + esc(it.key) + '"' + dis + ">" + esc(v) + "</textarea>";
              } else if (it.key === "school.logo") {
                input = '<div class="flex items-center gap-3"><span class="flex size-16 shrink-0 items-center justify-center overflow-hidden rounded-xl border border-slate-200 bg-slate-50">' +
                  (v ? '<img src="' + esc(v) + '" alt="Logo" class="max-h-full max-w-full object-contain">' : '<span class="text-xs text-slate-400">Kosong</span>') + "</span>" +
                  '<div class="min-w-0 flex-1"><input id="' + id + '" class="field w-full" type="text" name="' + esc(it.key) + '" value="' + esc(v) + '"' + dis + ">" +
                  (editable ? '<label class="btn btn-secondary btn-sm mt-2 cursor-pointer">Unggah gambar<input type="file" class="hidden" accept="image/png,image/jpeg,image/gif,image/webp" data-upload-url="' + ADM + '/setting/logo" data-csrf="' +
                    esc(csrf) + '"></label>' : "") + "</div></div>";
              } else if (it.key === "exam.theme") {
                input = '<select id="' + id + '" class="field w-full" name="' + esc(it.key) + '"' + dis + ">" + ["terang", "gelap"].map(function (o) {
                  return '<option value="' + o + '"' + (v === o ? " selected" : "") + ">" + (o === "terang" ? "Terang" : "Gelap") + "</option>";
                }).join("") + "</select>";
              } else if (/text$|header$|address$/.test(it.key)) {
                input = '<textarea id="' + id + '" class="field w-full" rows="2" name="' + esc(it.key) + '"' + dis + ">" + esc(v) + "</textarea>";
              } else {
                input = '<input id="' + id + '" class="field w-full" type="' + (it.kind === "number" ? "number" : "text") + '" name="' + esc(it.key) + '" value="' + esc(v) + '"' + dis + ">";
              }
              return '<div><label class="label" for="' + id + '">' + esc(it.label) + "</label>" + input +
                (it.help ? '<p class="mt-1 text-xs text-slate-500">' + esc(it.help) + "</p>" : "") + "</div>";
            }).join("") + "</div></div>";
        }).join("") + (editable ? '<div class="flex justify-end"><button type="submit" class="btn btn-primary">Simpan setting</button></div>' : "");
      }).catch(fail);
    }
    formEl.addEventListener("submit", function (e) {
      e.preventDefault();
      var body = {};
      // Checkbox tercentang menimpa input hidden "false" dengan nama sama.
      new FormData(formEl).forEach(function (v, k) { body[k] = v; });
      post(ADM + "/setting/save", body).then(function (j) { note("Setting tersimpan (" + j.saved + ")."); }).catch(fail);
    });

    // Shortcut
    var ROLES = { admin: "Admin", operator: "Operator", guru: "Pengampu" };
    function loadShortcuts() {
      var tb = $("[data-role=shortcuts]");
      if (!tb) return;
      get(ADM + "/setting/shortcuts").then(function (j) {
        scList = j.shortcuts || [];
        drawShortcuts();
      }).catch(fail);
    }
    var scList = [], scSt = { page: 1, per: 25 };
    function drawShortcuts() {
      var tb = $("[data-role=shortcuts]");
      var list = localPage(tb.closest(".card").querySelector("[data-role=pager]"), scList, scSt, drawShortcuts);
      {
        tb.innerHTML = list.length ? list.map(function (s) {
          return "<tr><td>" + esc(ROLES[s.role_code] || s.role_code) + '</td><td class="font-semibold">' + esc(s.label) + '</td><td class="font-mono text-xs">' + esc(s.href) +
            "</td><td>" + esc(s.icon) + '</td><td class="whitespace-nowrap text-right">' + rowActs(rowAct("Hapus", "del-shortcut", "danger", "trash", ' data-id="' + esc(s.id) + '"')) + "</td></tr>";
        }).join("") : '<tr><td colspan="5" class="py-6 text-center text-slate-500">Belum ada shortcut.</td></tr>';
      }
    }
    var scForm = $("form[data-role=shortcut-form]");
    if (scForm) {
      scForm.addEventListener("submit", function (e) {
        e.preventDefault();
        var body = {};
        new FormData(scForm).forEach(function (v, k) { body[k] = v; });
        post(ADM + "/setting/shortcuts", body).then(function () {
          note("Shortcut ditambahkan.");
          scForm.label.value = "";
          scForm.href.value = "";
          loadShortcuts();
        }).catch(fail);
      });
      $("[data-role=shortcuts]").addEventListener("click", function (e) {
        var b = e.target.closest("[data-act=del-shortcut]");
        if (!b) return;
        ask("Hapus shortcut ini?", true).then(function (y) {
          if (y) post(ADM + "/setting/shortcuts/delete", { id: b.getAttribute("data-id") }).then(function () { note("Shortcut dihapus."); loadShortcuts(); }).catch(fail);
        });
      });
    }

    // Device
    function loadDevices() {
      var tb = $("[data-role=devices]");
      if (!tb) return;
      get(ADM + "/devices").then(function (j) {
        dvList = j.devices || [];
        drawDevices();
      }).catch(fail);
    }
    var dvList = [], dvSt = { page: 1, per: 25 };
    function drawDevices() {
      var tb = $("[data-role=devices]");
      var list = localPage(tb.closest(".card").querySelector("[data-role=pager]"), dvList, dvSt, drawDevices);
      {
        tb.innerHTML = list.length ? list.map(function (d) {
          return '<tr><td><div class="font-semibold">' + esc(d.student_name) + '</div><div class="font-mono text-xs text-slate-500">' + esc(d.exam_no) + "</div></td><td>" +
            esc(d.name || "-") + '<div class="text-xs text-slate-500">' + esc(d.os || "") + "</div></td><td class=\"font-mono text-xs\">" + esc(d.ip || "-") + "</td><td>" + fmtTime(d.last_seen_at) +
            "</td><td>" + (d.verified ? '<span class="badge badge-ok">Terverifikasi</span>' : '<span class="badge badge-warn">Belum</span>') +
            '</td><td class="whitespace-nowrap text-right">' + rowActs(
              rowAct(d.verified ? "Batalkan" : "Verifikasi", "verify", d.verified ? "state" : "primary", d.verified ? "x" : "check", ' data-id="' + esc(d.id) + '" data-v="' + (!d.verified) + '"') +
              rowAct("Hapus", "del-device", "danger", "trash", ' data-id="' + esc(d.id) + '"')) + "</td></tr>";
        }).join("") : '<tr><td colspan="6" class="py-6 text-center text-slate-500">Belum ada perangkat tercatat. Perangkat muncul setelah peserta login dari aplikasi ujian.</td></tr>';
      }
    }
    var devTb = $("[data-role=devices]");
    if (devTb) devTb.addEventListener("click", function (e) {
      var b = e.target.closest("[data-act]");
      if (!b) return;
      var id = b.getAttribute("data-id");
      if (b.getAttribute("data-act") === "verify") {
        post(ADM + "/devices/verify", { id: id, verified: b.getAttribute("data-v") }).then(function () { note("Status perangkat diperbarui."); loadDevices(); }).catch(fail);
      } else {
        ask("Hapus perangkat ini?", true).then(function (y) {
          if (y) post(ADM + "/devices/delete", { id: id }).then(function () { note("Perangkat dihapus."); loadDevices(); }).catch(fail);
        });
      }
    });

    // Backup & purge
    var PURGE = { attempts: "Pengerjaan", answers: "Jawaban", events: "Log kejadian", reviews: "Koreksi", devices: "Perangkat", item_statistics: "Statistik butir", bank_statistics: "Statistik bank" };
    function loadPurge() {
      var el = $("[data-role=purge-counts]");
      if (!el) return;
      get(ADM + "/purge").then(function (j) {
        var c = j.counts || {};
        $("[data-role=purge-text]").textContent = j.confirm_text;
        el.innerHTML = '<ul class="grid grid-cols-2 gap-1">' + Object.keys(c).map(function (k) {
          return '<li class="flex justify-between rounded-lg bg-slate-50 px-2 py-1"><span>' + esc(PURGE[k] || k) + '</span><b>' + c[k] + "</b></li>";
        }).join("") + "</ul>";
      }).catch(fail);
    }
    var rsForm = $("form[data-role=restore]");
    if (rsForm) rsForm.addEventListener("submit", function (e) {
      e.preventDefault();
      ask("Restore akan menimpa data yang ada. Lanjutkan?", true).then(function (y) {
        if (y) post(ADM + "/backup/system/restore", new FormData(rsForm)).then(function () { note("Restore berhasil."); rsForm.reset(); }).catch(fail);
      });
    });
    var pgForm = $("form[data-role=purge]");
    if (pgForm) pgForm.addEventListener("submit", function (e) {
      e.preventDefault();
      ask("Data transaksi akan dihapus permanen. Lanjutkan?", true).then(function (y) {
        if (!y) return;
        post(ADM + "/purge", { confirm: pgForm.confirm.value }, true).then(function () {
          note("Data transaksi dihapus.");
          pgForm.reset();
          loadPurge();
        }).catch(fail);
      });
    });

    // Koreksi AI (pane dirender server; kunci API tidak pernah dikirim ke sini)
    var aiForm = $("form[data-role=ai-form]");
    function loadAIUsage() {
      if (!aiForm) return;
      get(ADM + "/ai/usage").then(function (j) { drawAIUsage(j.usage); }).catch(fail);
    }
    function fmtNum(n) { return Number(n || 0).toLocaleString("id-ID"); }
    function fmtVal(v) { return v == null ? "" : String(Math.round(v * 100) / 100).replace(".", ","); }
    function drawAIUsage(u) {
      var vals = [u.graded, u.failed, u.input_tokens, u.output_tokens, u.open];
      $$(".stat-value", $("[data-role=ai-usage]")).forEach(function (el, i) { el.textContent = fmtNum(vals[i]); });
    }
    function aiTestText(t) {
      var secs = (t.duration_ms / 1000).toFixed(1).replace(".", ",");
      return "nilai " + fmtVal(t.score) + ", " + secs + " detik, " + fmtNum(t.input_tokens) + " token masuk, " + fmtNum(t.output_tokens) + " token keluar";
    }
    if (aiForm) {
      var fmtEl = $("[data-role=ai-format]", aiForm), urlEl = aiForm.base_url, modelEl = aiForm.model;
      var aiErrEl = $("[data-role=ai-err]", aiForm);
      var defURL = fmtEl.getAttribute("data-default-url"), defModel = fmtEl.getAttribute("data-default-model");
      var syncAIHints = function () {
        var anth = fmtEl.value === "anthropic";
        urlEl.placeholder = anth ? defURL : "http://192.168.1.10:11434/v1";
        modelEl.placeholder = anth ? defModel : "Nama model di penyedia";
        $("[data-role=ai-url-hint]", aiForm).textContent = anth
          ? "Kosongkan untuk alamat resmi Anthropic."
          : "Alamat yang berakhiran /v1. Untuk model lokal (Ollama, vLLM, LM Studio) pakai alamat server di jaringan sekolah.";
        $("[data-role=ai-model-hint]", aiForm).textContent = anth ? "Kosongkan untuk " + defModel + "." : "Tulis persis seperti di penyedia.";
        $("[data-role=ai-url-warn]", aiForm).hidden = urlEl.value.trim().toLowerCase().indexOf("http://") !== 0;
      };
      fmtEl.addEventListener("change", function () {
        // Alamat resmi Anthropic tidak cocok untuk format OpenAI.
        if (fmtEl.value === "openai" && urlEl.value.trim() === defURL) { urlEl.value = ""; modelEl.value = ""; }
        syncAIHints();
      });
      urlEl.addEventListener("input", syncAIHints);
      syncAIHints();

      var aiBody = function (extra) {
        var fd = new FormData(aiForm);
        if (extra) new FormData(extra).forEach(function (v, k) { fd.append(k, v); });
        return fd;
      };
      var busy = function (btn, on, text) {
        btn.disabled = on;
        if (on) { btn._text = btn.textContent; btn.textContent = text; } else if (btn._text) btn.textContent = btn._text;
      };
      aiForm.addEventListener("submit", function (e) {
        e.preventDefault();
        var btn = $("[data-role=ai-save]", aiForm);
        aiErrEl.hidden = true;
        busy(btn, true, aiForm.enabled.checked ? "Menguji..." : "Menyimpan...");
        post(ADM + "/ai/save", aiBody()).then(function (j) {
          var st = j.settings || {};
          urlEl.value = st.base_url || "";
          modelEl.value = st.model || "";
          NalarUI.secretReset($("[data-secret]", aiForm), st.has_key);
          $("[data-role=ai-halt-wrap]").hidden = !st.halt;
          syncAIHints();
          note(j.test ? "Koreksi AI tersimpan. Hasil uji: " + aiTestText(j.test) + "." : "Koreksi AI tersimpan.");
        }).catch(function (err) {
          aiErrEl.textContent = err.message;
          aiErrEl.hidden = false;
          aiErrEl.scrollIntoView({ block: "nearest" });
        }).then(function () { busy(btn, false); });
      });

      var tForm = $("form[data-role=ai-test-form]"), tOut = $("[data-role=ai-test-out]"), tErr = $("[data-role=ai-test-err]");
      tForm.addEventListener("submit", function (e) {
        e.preventDefault();
        var btn = tForm.querySelector("button[type=submit]");
        tErr.hidden = true;
        tOut.hidden = true;
        busy(btn, true, "Menguji...");
        post(ADM + "/ai/test", aiBody(tForm)).then(function (j) {
          var t = j.test || {};
          tOut.innerHTML = '<div class="flex flex-wrap items-center gap-2"><span class="badge badge-info">AI ' + esc(fmtVal(t.score)) + "</span>" +
            (t.flag ? '<span class="badge badge-warn">Perlu dicek</span>' : "") +
            '<span class="text-xs text-slate-500">' + esc(t.model || "") + "</span></div>" +
            '<p class="mt-2 text-sm text-slate-700">' + esc(t.reason || "") + "</p>" +
            (t.flag ? '<p class="mt-1 text-sm text-amber-700">Perlu dicek: ' + esc(aiFlagText(t.flag)) + "</p>" : "") +
            '<p class="mt-2 text-xs text-slate-500">' + esc(aiTestText(t)) + "</p>";
          tOut.hidden = false;
        }).catch(function (err) {
          tErr.textContent = err.message;
          tErr.hidden = false;
        }).then(function () { busy(btn, false); });
      });

      document.addEventListener("click", function (e) {
        var b = e.target.closest("[data-act=ai-resume]");
        if (!b) return;
        b.disabled = true;
        post(ADM + "/ai/resume", {}).then(function () {
          $("[data-role=ai-halt-wrap]").hidden = true;
          note("Antrean Koreksi AI berjalan lagi.");
          loadAIUsage();
        }).catch(fail).then(function () { b.disabled = false; });
      });
    }

    var initial = location.hash.replace("#", "");
    showTab(initial && $("[data-tab=\"" + initial + "\"]") ? initial : "umum");
  }

  var pages = {
    monitor: pageMonitor,
    hasil: pageHasil,
    koreksi: pageKoreksi,
    summary: pageSummary,
    ledger: pageLedger,
    setting: pageSetting
  };
  if (pages[kind]) pages[kind]();
})();
