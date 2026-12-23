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
    var valEls = box.querySelectorAll("[data-token-value]");
    var cdEls = box.querySelectorAll("[data-token-countdown]"), cdEl = cdEls[0];
    var nextEl = box.querySelector("[data-token-next-text]");
    var prevEl = box.querySelector("[data-token-prev]");
    var next = cdEl && cdEl.getAttribute("data-next") ? new Date(cdEl.getAttribute("data-next")) : null;
    var skew = 0, busy = false;
    function pad(n) { return (n < 10 ? "0" : "") + n; }
    // Sama dengan letterBoxes di components.templ: teks utuh untuk pembaca
    // layar, lalu satu huruf per kotak.
    function setBoxes(el, text) {
      el.querySelector(".sr-only").textContent = text;
      var bx = el.querySelector(".boxes");
      bx.textContent = "";
      text.split("").forEach(function (c) { var s = document.createElement("span"); s.textContent = c; bx.appendChild(s); });
    }
    // Layar proyektor: token memenuhi layar, ditutup lewat tombol atau Esc.
    var proj = box.querySelector("[data-proj]"), projBtn = document.querySelector("[data-proj-open]");
    function closeProj() {
      if (!proj || proj.hidden) return;
      proj.hidden = true;
      document.body.style.overflow = "";
      if (document.fullscreenElement) document.exitFullscreen();
      projBtn.focus();
    }
    if (proj && projBtn) {
      projBtn.addEventListener("click", function () {
        proj.hidden = false;
        document.body.style.overflow = "hidden";
        if (proj.requestFullscreen) proj.requestFullscreen().catch(function () { /* tetap tampil memenuhi jendela */ });
        proj.querySelector("[data-proj-close]").focus();
      });
      proj.querySelector("[data-proj-close]").addEventListener("click", closeProj);
      document.addEventListener("fullscreenchange", function () { if (!document.fullscreenElement) closeProj(); });
      document.addEventListener("keydown", function (e) { if (e.key === "Escape") closeProj(); });
    }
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
            valEls.forEach(function (el) { setBoxes(el, j.active); });
          }
          // Baris "Token sebelumnya" ikut diperbarui setiap pergantian.
          if (prevEl) {
            prevEl.hidden = !j.previous;
            if (j.previous) {
              prevEl.querySelector("[data-token-prev-value]").textContent = j.previous;
              prevEl.querySelector("[data-token-prev-until]").textContent = j.grace_text || "-";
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
        cdEls.forEach(function (el) { el.textContent = pad(Math.floor(left / 60)) + "." + pad(left % 60); });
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
  var BULAN = ["Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"];
  function fmtTime(v) {
    if (!v) return "-";
    var d = new Date(v);
    if (isNaN(d)) return "-";
    var p = function (n) { return (n < 10 ? "0" : "") + n; };
    return d.getDate() + " " + BULAN[d.getMonth()] + ", " + p(d.getHours()) + "." + p(d.getMinutes());
  }
  function fmtScore(v) { return v == null ? "-" : (Math.round(v * 100) / 100).toString().replace(".", ","); }
  function fmtNum(v, n) { return v == null || isNaN(v) ? "-" : Number(v).toFixed(n == null ? 2 : n); }

  // Aksi per baris tabel: pola row-act yang sama dengan DataTable (lihat Acuan UI).
  // Path ikon disalin dari icons.go agar bentuknya sama dengan ikon di template.
  var ICON = {
    trash: '<path d="M4 7h16"/><path d="M10 11v6M14 11v6"/><path d="M6 7l1 13h10l1-13"/><path d="M9 7V4h6v3"/>',
    spark: '<path d="M12 3v5M12 16v5M3 12h5M16 12h5M6 6l3 3M15 15l3 3M18 6l-3 3M9 15l-3 3"/>',
    clock: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
    lock: '<rect x="4.5" y="10.5" width="15" height="10" rx="2"/><path d="M8 10.5V7a4 4 0 0 1 8 0v3.5"/>',
    unlock: '<rect x="4.5" y="10.5" width="15" height="10" rx="2"/><path d="M8 10.5V7a4 4 0 0 1 7.6-1.7"/>',
    filecheck: '<path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8l-5-5z"/><path d="M14 3v5h5"/><path d="M9 14l2 2 4-4"/>',
    eye: '<path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12z"/><circle cx="12" cy="12" r="3"/>',
    check: '<rect x="3" y="3" width="18" height="18" rx="3"/><path d="M8 12l3 3 5-6"/>',
    x: '<path d="M6 6l12 12M18 6 6 18"/>',
    play: '<circle cx="12" cy="12" r="9"/><path d="M10 8.5v7l5.5-3.5z"/>',
    pause: '<circle cx="12" cy="12" r="9"/><path d="M10 9v6M14 9v6"/>',
    message: '<path d="M4 4.5h16v12h-9l-4 4v-4H4z"/>',
    more: '<circle cx="5.5" cy="12" r="1.2"/><circle cx="12" cy="12" r="1.2"/><circle cx="18.5" cy="12" r="1.2"/>',
    rotate: '<path d="M4 12a8 8 0 1 0 2.4-5.7"/><path d="M4 4v4h4"/>',
    logout: '<path d="M15 4h3a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2h-3"/><path d="M10 16l-4-4 4-4"/><path d="M6 12h10"/>',
    chevron: '<path d="M9 6l6 6-6 6"/>',
    bolt: '<path d="M13 3 5 13h6l-1 8 8-10h-6l1-8z"/>',
    printer: '<path d="M7 9V3h10v6"/><rect x="3" y="9" width="18" height="8" rx="2"/><path d="M7 14h10v7H7z"/>',
    download: '<path d="M12 4v12M7 11l5 5 5-5"/><path d="M4 16v3a1 1 0 0 0 1 1h14a1 1 0 0 0 1-1v-3"/>',
    pen: '<path d="M4 20h4L19 9l-4-4L4 16v4z"/><path d="M13.5 6.5l4 4"/>',
    award: '<circle cx="12" cy="9" r="6"/><path d="M8.5 14 7 22l5-3 5 3-1.5-8"/>'
  };
  function svg(name, cls) {
    return '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="square" aria-hidden="true"' + (cls ? ' class="' + cls + '"' : "") + ">" + (ICON[name] || "") + "</svg>";
  }
  // rowAct(label, act, variant, icon, attrs): variant "" | "primary" |
  // "danger" (Acuan UI, bagian Tabel).
  function rowAct(label, act, variant, icon, attrs) {
    return '<button type="button" class="row-act' + (variant ? " row-act-" + variant : "") + (label ? "" : " row-act-ic") + '" data-act="' + act + '"' + (attrs || "") + ">" + (icon ? svg(icon) : "") + esc(label) + "</button>";
  }
  function rowActs(html) { return html ? '<div class="row-acts">' + html + "</div>" : ""; }

  // Status peserta: bulatan yang sama dengan pita kursi, lalu teksnya.
  var STATUS = {
    not_started: ["Belum mulai", "st-off"],
    in_progress: ["Mengerjakan", "st-run"],
    paused: ["Dijeda", "st-pause"],
    transition: ["Pindah bagian", "st-run"],
    blocked: ["Terblokir", "st-err"],
    submitted: ["Selesai", "st-done"],
    graded: ["Dinilai", "st-done"]
  };
  function statusBadge(s, blocked) {
    if (blocked && s !== "submitted" && s !== "graded") s = "blocked";
    var m = STATUS[s] || [s || "-", "st-off"];
    return '<span class="st ' + m[1] + '">' + esc(m[0]) + "</span>";
  }

  var TYPES = {
    1: "Pilihan ganda", 2: "Uraian", 3: "Listening", 4: "PG kompleks", 5: "Menjodohkan",
    6: "Isian singkat", 7: "Mengurutkan", 8: "Benar/Salah", 9: "Setuju/Tidak", 10: "Menjodohkan banyak",
    11: "Matriks teks", 12: "Matriks centang", 13: "Mengelompokkan", 14: "Isi rumpang", 16: "Label gambar"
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
    return fetch(url, opt).catch(function () {
      throw new Error("Server tidak menjawab. Periksa kabel atau Wi-Fi perangkat ini, lalu coba lagi.");
    }).then(function (r) {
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
  // loadErr(judul, galat, ulang, sebelum) menampilkan panel "gagal memuat" di
  // atas elemen sebelum; loadErr() menghapusnya. Isi lama tidak ditimpa.
  var errPanel = null;
  function loadErr(title, e, retry, before) {
    if (errPanel) { errPanel.remove(); errPanel = null; }
    if (!title) return;
    errPanel = document.createElement("div");
    errPanel.className = "load-err";
    errPanel.setAttribute("role", "alert");
    errPanel.innerHTML = '<div><h2 class="sec-title">' + esc(title) + "</h2><p>" + esc(e.message || String(e)) +
      '</p><button type="button" class="btn btn-primary">' + svg("rotate", "size-5") + "<span>Coba lagi</span></button></div>";
    $("button", errPanel).addEventListener("click", function () { loadErr(); retry(); });
    before.parentNode.insertBefore(errPanel, before);
  }
  // loadRows adalah kerangka baris selama tabel dimuat.
  function loadRows(cols) {
    var td = "", tr = "";
    for (var i = 0; i < cols; i++) td += '<td><span class="sk"></span></td>';
    for (var j = 0; j < 6; j++) tr += '<tr class="sk-row">' + (j ? "" : td.replace("<span", '<span class="sr-only">Memuat...</span><span')) + (j ? td : "") + "</tr>";
    return tr;
  }
  function ask(msg, danger, okText) { return NalarUI.confirm(msg, { danger: !!danger, okText: okText }); }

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
    return (h ? h + "." : "") + p(m) + "." + p(d);
  }

  // Halaman Monitor
  function pageMonitor() {
    var rowsEl = $("[data-role=rows]"), liveEl = $("[data-role=live]"), liveText = $("[data-role=live-text]");
    var qEl = $("[data-role=q]"), roomEl = $("[data-role=room]"), tabsEl = $("[data-role=tabs]");
    var bulkEl = $("[data-role=bulk]"), checkAll = $("[data-role=check-all]"), rowMenu = $("[data-role=row-menu]");
    var pausedEl = $("[data-role=paused]");
    var mPager = $("[data-role=pager]");
    var canReset = can("monitor.reset"), canFinish = can("monitor.finish"), canPick = canReset || canFinish;
    var COLS = canPick ? 7 : 6;
    var cardsEl = $("[data-role=sched-cards]"), canPause = can("jadwal.pause");
    var sessEl = $("[data-role=sess]"), openMenu = $("[data-role=open-menu]"), openWrap = $("[data-role=open-wrap]"), canOpen = can("jadwal.update");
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
      rowsEl.innerHTML = '<tr><td colspan="' + COLS + '" class="mon-c-empty py-8! text-center text-slate-600">' + esc(msg) + "</td></tr>";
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
          opt.textContent = "Semua berlangsung (" + schedList.length + ")";
          if (window.NalarUI) window.NalarUI.refresh(schedSel);
        }
        setPaused();
      }
      fillRooms();
      fillSess();
      renderOpenMenu();
      renderCards();
      render();
    }
    function loadSnapshot() {
      if (!sid) return;
      var want = sid;
      return get(ADM + "/monitor/snapshot?schedule_id=" + encodeURIComponent(sid) + sfQS()).then(function (j) {
        if (want !== sid) return;
        loadErr();
        applySnap(j.snapshot, j);
      }).catch(function (e) {
        if (want !== sid) return;
        if (snap) { fail(e); return; }
        rowsEl.innerHTML = "";
        loadErr("Daftar peserta tidak bisa dimuat", e, loadSnapshot, rowsEl.closest(".overflow-x-auto"));
      });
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
      roomEl.innerHTML = '<option value="">Semua</option>' + list.map(function (n) {
        return '<option value="' + esc(n) + '"' + (n === cur ? " selected" : "") + ">" + esc(n) + "</option>";
      }).join("");
      if (cur && !names[cur]) roomEl.value = "";
      roomEl.closest(".flt").hidden = list.length < 2;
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
      sessEl.innerHTML = '<option value="open">Dibuka</option><option value="">Semua</option>' +
        list.map(function (n) { return '<option value="' + esc(n) + '">' + esc(n) + "</option>"; }).join("");
      sessEl.value = cur === "open" || cur === "" || names[cur] ? cur : "open";
      if (window.NalarUI) window.NalarUI.refresh(sessEl);
    }
    // Menu "Buka sesi hari ini": sesi master sama untuk semua jadwal. Sesi satu
    // jadwal dibuka dari kartunya.
    function renderOpenMenu() {
      if (!openMenu) return;
      var list = allMode() && schedList.length ? schedList[0].sessions || [] : [];
      openWrap.hidden = !list.length;
      openMenu.innerHTML = list.map(function (s) {
        return '<button type="button" class="menu-item" data-open-today="' + esc(s.id) + '" data-name="' + esc(s.name) + '">' + svg("play") + "Buka " + esc(s.name) + " di semua jadwal</button>";
      }).join("") + '<button type="button" class="menu-item" data-open-today="">' + svg("lock") + "Tutup semua jadwal hari ini</button>";
    }
    function openSession(id, sessID) {
      post(ADM + "/monitor/sesi", { schedule_id: id, session_id: sessID }).then(function () {
        var x = schedById[id] || {}, s = (x.sessions || []).filter(function (o) { return o.id === sessID; })[0];
        note(sessID ? (s ? s.name : "Sesi") + " dibuka di " + (x.name || "jadwal") + "." : (x.name || "Jadwal") + " ditutup.");
        loadSnapshot();
      }).catch(fail);
    }
    if (openMenu) openMenu.addEventListener("click", function (e) {
      var b = e.target.closest("[data-open-today]");
      if (!b) return;
      var sessID = b.getAttribute("data-open-today"), name = b.getAttribute("data-name");
      ask(sessID ? "Buka " + name + " di semua jadwal hari ini? Jadwal yang belum siap dilewati." : "Tutup semua jadwal hari ini? Peserta yang sedang mengerjakan tetap bisa melanjutkan.").then(function (y) {
        if (!y) return;
        post(ADM + "/monitor/sesi-hari-ini", { session_id: sessID }).then(function (j) {
          note(j.message || "Selesai.");
          loadSnapshot();
        }).catch(fail);
      });
    });
    if (sessEl) sessEl.addEventListener("change", function () { mst.page = 1; renderCards(); render(); });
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

    // reason: alasan singkat di bawah status, supaya pengawas tahu apa yang
    // harus dilakukan.
    function reason(r) {
      var out = [];
      if (isBlocked(r)) out.push("Terlalu sering keluar layar");
      else if (r.retake_state === "can_retake") out.push("Nilai " + fmtScore(r.score) + ", di bawah KKM");
      else if (isRunning(r)) {
        var s = secsLeft(r);
        if (blurLimit > 0 && r.blur_count >= blurLimit) out.push("Mencapai batas keluar layar");
        else if (blurLimit > 1 && r.blur_count === blurLimit - 1) out.push("Sekali lagi keluar, terblokir");
        if (s != null && s < 300) out.push("Kurang dari 5 menit");
      }
      if (r.ai_pending) out.push("Menunggu koreksi AI");
      if (r.try_no > 1) out.push("Percobaan " + r.try_no);
      var total = r.part_total || snap.part_total || 0;
      if (total > 1 && isRunning(r)) out.push("Bagian " + Math.min(Number(r.current_part) + 1, total) + " dari " + total);
      return out.join(", ");
    }
    function statusHTML(r) {
      if (r.retake_state === "can_retake") return '<span class="st st-redo">Harus mengulang</span>';
      return statusBadge(r.status, r.blocked);
    }
    function leftHTML(r) {
      if (r.status === "paused") return '<span class="text-slate-600">Dijeda</span>';
      var s = secsLeft(r);
      if (s == null) return '<span class="mon-idle">Tidak berjalan</span>';
      return '<span class="font-mono text-lg' + (s < 300 ? " mon-late" : "") + '" data-deadline="' + esc(r.deadline_at) + '">' + remaining(r.deadline_at) + "</span>";
    }
    function blurHTML(r) {
      var hit = r.blur_count > 0 && blurLimit > 0 && r.blur_count >= blurLimit - 1;
      return '<span class="' + (hit ? "mon-warn" : "") + '">' + (r.blur_count || 0) + " kali</span>";
    }
    function menuItems(r) {
      var items = [];
      if (isRunning(r) && r.attempt_id) {
        if (canReset) items.push(["extend", "Tambah waktu", "clock"]);
        if (canFinish) items.push(["finish", "Selesaikan", "filecheck"]);
      }
      if (canReset && r.attempt_id && r.retake_state === "can_retake") items.push(["stop-retake", "Hentikan ulang", "x"]);
      if (canReset) items.push(["reset-login", "Reset login", "logout"]);
      if (canReset && r.attempt_id && r.status !== "not_started") items.push(["reset", isDone(r) ? "Reset ujian (izinkan ulang)" : "Reset ujian", "rotate", true]);
      return items;
    }
    // Tombol utama baris: yang paling mungkin dibutuhkan pada status itu.
    function mainAct(r) {
      if (!canReset || !r.attempt_id) return "";
      if (isBlocked(r)) return rowAct("Buka blokir", "unblock", "fill");
      if (r.retake_state === "can_retake") return rowAct("Hentikan ulang", "stop-retake");
      if (isRunning(r)) return rowAct("Tambah waktu", "extend");
      return "";
    }
    function rowHTML(r) {
      var id = rowKey(r), attn = needsAttention(r), why = reason(r);
      var cls = (attn ? "mon-attn" : "") + (flashIds[id] ? " mon-flash" : "");
      var more = menuItems(r).length ? rowAct("", "more", "", "more",
        ' aria-haspopup="menu" aria-label="Aksi lain untuk ' + esc(r.student_name) + '" title="Aksi lain"') : "";
      var sub = [];
      if (allMode()) sub.push(schedName(r.schedule_id));
      if (r.session_name && (!allMode() || !sessEl.value)) sub.push(r.session_name);
      sub = esc(sub.filter(Boolean).join(", "));
      return '<tr data-key="' + esc(id) + '"' + (cls.trim() ? ' class="' + cls.trim() + '"' : "") + ">" +
        (canPick ? '<td class="mon-check mon-c-chk"><input type="checkbox" class="chk" name="ids" value="' + esc(id) + '"' +
          (sel[id] ? " checked" : "") + ' aria-label="Pilih ' + esc(r.student_name) + '"/></td>' : "") +
        '<td class="mon-c-who"><strong>' + esc(r.student_name) + '</strong><span class="mon-sub"><span class="font-mono">' + esc(r.exam_no) + "</span>" +
          (r.room_name ? '<span class="mon-m">, ' + esc(r.room_name) + "</span>" : "") + "</span></td>" +
        '<td class="mon-c-room">' + (esc(r.room_name) || '<span class="text-slate-600">Tanpa ruang</span>') + (sub ? '<span class="mon-sub">' + sub + "</span>" : "") + "</td>" +
        '<td class="mon-c-stat">' + statusHTML(r) + (why ? '<span class="mon-why">' + esc(why) + "</span>" : "") +
          (r.blur_count ? '<span class="mon-why mon-m">Keluar layar ' + r.blur_count + " kali</span>" : "") + "</td>" +
        '<td class="mon-c-blur whitespace-nowrap">' + blurHTML(r) + "</td>" +
        '<td class="mon-c-left whitespace-nowrap">' + leftHTML(r) + "</td>" +
        '<td class="mon-c-act whitespace-nowrap text-right">' + rowActs(mainAct(r) + more) + "</td></tr>";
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
        var msg = allMode() && !schedList.length ? "Tidak ada jadwal yang sedang berlangsung. Buka sesi jadwalnya, atau pilih jadwal lain di saringan." :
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
        return '<button type="button" role="menuitem" class="menu-item' + (it[3] ? " text-red-600" : "") + '" data-mact="' + it[0] + '">' +
          svg(it[2]) + esc(it[1]) + "</button>";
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
        ask("Selesaikan ujian " + name + "? Jawaban yang tersimpan langsung dinilai.", true, "Ya, selesaikan").then(function (y) {
          if (y) post(ADM + "/monitor/force-finish", { attempt_id: aid }).then(function () { note("Ujian " + name + " diselesaikan."); loadSnapshot(); }).catch(fail);
        });
      } else if (act === "reset") {
        ask("Reset ujian " + name + "? Semua jawaban " + name + " di " + (schedName(r.schedule_id) || "jadwal ini") + " dihapus dan tidak bisa dikembalikan. Ujian mulai lagi dari soal pertama.\n\nHanya ingin membuka akun di HP lain? Pakai Reset login, jawabannya tidak dihapus.", true, "Hapus jawaban dan reset").then(function (y) {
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

    onSF(function () { mst.page = 1; loadSnapshot(); });

    // Pita jeda: jadwal yang sedang dijeda; dilanjutkan dari kartunya.
    function setPaused() {
      var paused = schedList.filter(function (x) { return x.paused; });
      pausedEl.classList.toggle("hidden", !paused.length);
      if (!paused.length) return;
      $("[data-role=paused-text]", pausedEl).innerHTML = "<strong>" + paused.map(function (x) {
        var at = clock(x.paused_at);
        return esc(x.name) + " dijeda" + (at ? " sejak " + at : "");
      }).join(", ") + ".</strong> Peserta melihat layar jeda dan waktunya berhenti.";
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
    // Kartu per jadwal: satu bulatan per peserta. Di mode semua jadwal, judul
    // kartu menyaring tabel ke jadwal itu.
    var DOTS_MAX = 120;
    function dotClass(r) {
      return needsAttention(r) ? "dot-attn" : isRunning(r) ? "dot-run" : isDone(r) ? "dot-done" : "";
    }
    function keyItem(cls, n, text) {
      return '<span><span class="dot ' + cls + '" aria-hidden="true"></span><strong>' + n + "</strong> " + text + "</span>";
    }
    function renderCards() {
      if (!schedList.length) { cardsEl.hidden = true; cardsEl.innerHTML = ""; return; }
      // Menu kartu yang sedang terbuka tidak digambar ulang supaya tidak tertutup.
      if (cardsEl.querySelector("details[open]")) return;
      var st = {};
      schedList.forEach(function (x) { st[x.id] = { rows: [], run: 0, wait: 0, done: 0, attn: 0 }; });
      (snap.rows || []).forEach(function (r) {
        var c = st[r.schedule_id];
        if (!c || !sessOk(r)) return;
        c.rows.push(r);
        if (needsAttention(r)) c.attn++;
        else if (isRunning(r)) c.run++;
        else if (isDone(r)) c.done++;
        else c.wait++;
      });
      cardsEl.hidden = false;
      // Jadwal yang sudah ada kegiatannya di depan; yang belum dimulai siapa
      // pun cukup satu baris supaya tabel tidak terdorong jauh ke bawah.
      function idle(x) { var c = st[x.id]; return !c.run && !c.done && !c.attn; }
      cardsEl.innerHTML = schedList.slice().sort(function (a, b) { return idle(a) - idle(b); }).map(function (x) {
        var c = st[x.id], on = schedFilter === x.id || !allMode(), still = idle(x);
        var sub = [x.event_name, x.open_session || "Tertutup", still ? c.wait + " belum mulai" : ""].filter(Boolean).map(esc).join(", ");
        var head = '<span class="sched-card-title">' + esc(x.name) + "</span>" + (sub ? '<span class="sched-card-sub">' + sub + "</span>" : "");
        var items = canOpen ? (x.sessions || []).filter(function (s) { return s.id !== x.open_session_id; }).map(function (s) {
          return '<button type="button" class="menu-item" data-card-act="open" data-sess="' + esc(s.id) + '">' + svg("play") + "Buka " + esc(s.name) + "</button>";
        }).join("") + (x.open_session_id ? '<button type="button" class="menu-item" data-card-act="open" data-sess="">' + svg("lock") + "Tutup " + esc(x.open_session || "sesi") + "</button>" : "") : "";
        var acts = (canPause ? '<button type="button" class="row-act" data-card-act="' + (x.paused ? "resume" : "pause") + '">' + svg(x.paused ? "play" : "pause") + (x.paused ? "Lanjutkan" : "Jeda") + "</button>" : "") +
          (items ? '<details class="menu" data-menu><summary class="row-act">' + (x.open_session_id ? "Ganti sesi" : "Buka sesi") + svg("chevron", "menu-caret") + '</summary><div class="menu-panel">' + items + "</div></details>" : "");
        return '<section class="sched-card' + (on ? " is-on" : "") + '" data-sched="' + esc(x.id) + '">' +
          '<div class="sched-card-head">' +
            (allMode() ? '<button type="button" class="sched-card-main" data-card-act="pick" aria-pressed="' + (schedFilter === x.id) + '" title="Saring tabel ke jadwal ini">' + head + "</button>" : '<div class="sched-card-main">' + head + "</div>") +
            (acts ? '<div class="sched-card-acts">' + acts + "</div>" : "") +
          "</div>" +
          (!still && c.rows.length <= DOTS_MAX ? '<div class="dots" aria-hidden="true">' + c.rows.map(function (r) { return '<span class="dot ' + dotClass(r) + '"></span>'; }).join("") + "</div>" : "") +
          (still ? "" : '<p class="dots-key">' + keyItem("dot-run", c.run, "mengerjakan") + keyItem("", c.wait, "belum mulai") + keyItem("dot-done", c.done, "selesai") +
            (c.attn ? keyItem("dot-attn", c.attn, "perlu perhatian") : "") + "</p>") +
        "</section>";
      }).join("");
    }
    function pickSched(id) {
      schedFilter = id;
      mst.page = 1;
      renderCards();
      render();
    }
    cardsEl.addEventListener("click", function (e) {
      var b = e.target.closest("[data-card-act]");
      if (!b) return;
      var id = b.closest("[data-sched]").getAttribute("data-sched"), x = schedById[id] || {}, act = b.getAttribute("data-card-act");
      if (act === "pick") pickSched(schedFilter === id ? "" : id);
      else if (act === "pause" || act === "resume") pauseSchedule(id, x.name, act === "pause");
      else if (act === "open") openSession(id, b.getAttribute("data-sess"));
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
    var msgTarget = $("[data-role=msg-target]"), msgTo = "";
    function msgCount() { msgLen.textContent = msgText.value.length; }
    function loadMessages() {
      if (!msgTo) { msgHist.innerHTML = '<li class="py-1 text-slate-600">Pilih jadwal dulu.</li>'; return; }
      get(ADM + "/monitor/messages?schedule_id=" + encodeURIComponent(msgTo)).then(function (j) {
        var list = j.messages || [], many = msgTo === "all";
        msgHist.innerHTML = list.length ? list.map(function (m) {
          var to = many ? schedName(m.schedule_id) : "";
          return '<li class="flex gap-3 py-1.5"><span class="shrink-0 font-mono text-slate-600">' + fmtTime(m.sent_at) + "</span><span>" + esc(m.message) +
            '<span class="block text-slate-600">' + esc([m.sent_by_name || "Admin", to].filter(Boolean).join(", ")) + "</span></span></li>";
        }).join("") : '<li class="py-1 text-slate-600">Belum ada pesan.</li>';
      }).catch(fail);
    }
    // prepMsg menyiapkan modal sebelum dibuka: tujuan bawaan = jadwal yang
    // dipilih, atau semua jadwal berlangsung.
    function msgReach() {
      var n = {};
      ((snap && snap.rows) || []).forEach(function (r) { if (msgTo === "all" || r.schedule_id === msgTo) n[r.student_id] = 1; });
      n = Object.keys(n).length;
      $("[data-role=msg-send]").textContent = n ? "Kirim ke " + n + " peserta" : "Kirim";
    }
    function prepMsg(target) {
      msgTo = target || sid;
      msgTarget.innerHTML = (allMode() ? '<option value="all">Semua jadwal berlangsung</option>' : "") + schedList.map(function (x) {
        return '<option value="' + esc(x.id) + '">' + esc(x.name) + (x.event_name ? ", " + esc(x.event_name) : "") + "</option>";
      }).join("");
      msgTarget.value = msgTo;
      if (window.NalarUI) window.NalarUI.refresh(msgTarget);
      msgStatus.textContent = "";
      msgReach();
      loadMessages();
    }
    $("[data-act=msg-open]").addEventListener("click", function () { prepMsg(schedFilter); });
    msgTarget.addEventListener("change", function () { msgTo = msgTarget.value; msgStatus.textContent = ""; msgReach(); loadMessages(); });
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
      loadErr();
      rowsEl.innerHTML = loadRows(COLS);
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
    if (t === 2 || t === 9) return k.reference ? '<div class="whitespace-pre-wrap">' + esc(k.reference) + "</div>" : "Dinilai guru";
    if (t === 6) return (k.texts || []).map(esc).join(" / ") || "-";
    return answerText(type, payload, key);
  }

  // Keadaan kosong halaman (opsEmpty di ops.templ). Judul kosong = sembunyi.
  function showEmpty(title, hint) {
    var el = $("[data-role=empty]");
    if (!el) return;
    el.hidden = !title;
    $("[data-role=empty-title]", el).textContent = title || "";
    $("[data-role=empty-hint]", el).textContent = hint || "";
  }

  // Halaman Hasil
  function pageHasil() {
    var rowsEl = $("[data-role=rows]"), exportEl = $("[data-role=export]"), pagerEl = $("[data-role=pager]");
    var qEl = $("[data-role=q]"), roomEl = $("[data-role=room]"), tabsEl = $("[data-role=tabs]");
    var sumEl = $("[data-role=summary]"), bodyEl = $("[data-role=body]");
    var sid = "", page = 1, per = "50", state = "", qTimer = null, rooms = null;
    var loadSeq = 0; // respons lama yang datang terlambat diabaikan

    function stateBadge(r) {
      if (r.state === "pending") return '<span class="badge badge-warn">' + (r.ai_pending ? "Menunggu AI" : "Menunggu koreksi") + "</span>";
      if (r.state === "absent") return '<span class="badge badge-off">Belum ikut</span>';
      if (r.state === "done") return '<span class="badge badge-ok">Selesai</span>';
      return '<span class="badge ' + (r.status === "blocked" ? "badge-err" : "badge-info") + '">' + esc((STATUS[r.status] || [r.status])[0]) + "</span>";
    }
    function koreksiURL(peserta) {
      return ADM + "/koreksi?jadwal=" + encodeURIComponent(sid) + (peserta ? "&peserta=" + encodeURIComponent(peserta) : "");
    }

    // Sebaran nilai per puluhan: satu bulatan satu peserta, atau batang bila
    // pesertanya terlalu banyak untuk dihitung mata.
    function histHTML(bins, n) {
      var lo = 0, hi = 9, max = Math.max.apply(null, bins);
      while (lo < 9 && !bins[lo]) lo++;
      while (hi > 0 && !bins[hi]) hi--;
      while (hi - lo < 5) { if (hi < 9) hi++; else lo--; }
      var cols = "", text = [];
      for (var i = lo; i <= hi; i++) {
        var c = bins[i], dots = "";
        if (c) text.push(c + " peserta di " + i * 10 + "-" + (i === 9 ? 100 : i * 10 + 9));
        if (max > 8) dots = c ? '<b>' + c + '</b><span class="hist-bar" style="height:' + Math.max(4, Math.round(c / max * 88)) + 'px"></span>' : "";
        else for (var d = 0; d < c; d++) dots += '<span class="hist-dot"></span>';
        cols += '<div class="hist-col"><div class="hist-stack">' + dots + "</div><span>" + i * 10 + "</span></div>";
      }
      return '<div class="hist-wrap"><strong>Sebaran ' + n + ' nilai</strong><div class="hist" role="img" aria-label="' + esc(text.join(", ")) + '">' + cols + "</div></div>";
    }
    function renderSummary(s) {
      var tile = function (v, label, cls, extra) {
        return '<div class="stat"><span class="stat-value' + (cls ? " " + cls : "") + '">' + esc(v) + '</span><span class="stat-label">' + label + "</span>" + (extra || "") + "</div>";
      };
      var html = tile(s.registered, "peserta terdaftar") + tile(s.finished, "selesai dinilai");
      if (s.finished) html += tile(fmtScore(s.average), "rata-rata", "is-ink") + tile(fmtScore(s.highest), "nilai tertinggi") + tile(fmtScore(s.lowest), "nilai terendah");
      if (s.pending) html += tile(s.pending, "menunggu koreksi", "is-red", can("koreksi.view") ? '<a class="link" href="' + koreksiURL() + '">Koreksi sekarang</a>' : "");
      sumEl.innerHTML = '<div class="stat-grid">' + html + "</div>" + (s.finished > 1 ? histHTML(s.bins, s.finished) : "");
      sumEl.hidden = false;
    }
    function fillRooms(list) {
      var key = list.join("|");
      if (rooms && key === rooms.join("|")) return;
      rooms = list;
      var cur = roomEl.value;
      roomEl.innerHTML = '<option value="">Semua</option>' + list.map(function (n) {
        return '<option value="' + esc(n) + '"' + (n === cur ? " selected" : "") + ">" + esc(n) + "</option>";
      }).join("");
      roomEl.closest(".flt").hidden = list.length < 2;
      rowsEl.closest("table").classList.toggle("res-noroom", !list.length);
      if (window.NalarUI) window.NalarUI.refresh(roomEl);
    }

    function rowHTML(r) {
      var open = r.attempt_id && r.state !== "absent" && can("hasil.detail");
      var name = open ? '<button type="button" class="link" data-act="detail" data-id="' + esc(r.attempt_id) + '" data-student="' + esc(r.student_id) + '" data-state="' + esc(r.state) + '">' + esc(r.student_name) + "</button>" : "<strong>" + esc(r.student_name) + "</strong>";
      var sub = [];
      if (r.major_name) sub.push(esc(r.major_name));
      if (r.room_name) sub.push(esc(r.room_name));
      if (r.submitted_at) sub.push("selesai " + fmtTime(r.submitted_at));
      if (r.blur_count) sub.push("keluar layar " + r.blur_count + " kali");
      if (r.try_no > 1) sub.push("percobaan ke-" + r.try_no);
      var gone = r.state === "absent";
      return "<tr>" +
        '<td class="res-c-who">' + name + '<span class="mon-sub"><span class="nw font-mono">' + esc(r.exam_no) + "</span>" +
          (sub.length ? '<span class="res-sub-md">, ' + sub.map(function (x) { return '<span class="nw">' + x + "</span>"; }).join(", ") + "</span>" : "") + "</span></td>" +
        '<td class="res-c-major">' + esc(r.major_name || "-") + "</td>" +
        '<td class="res-c-room">' + esc(r.room_name || "-") + "</td>" +
        "<td>" + stateBadge(r) + "</td>" +
        '<td class="res-c-blur">' + (gone ? "" : r.blur_count >= 3 ? '<strong class="text-red-600">' + r.blur_count + " kali</strong>" : (r.blur_count || 0) + " kali") + "</td>" +
        '<td class="res-c-time font-mono">' + (r.submitted_at ? fmtTime(r.submitted_at) : "") + "</td>" +
        '<td class="res-c-try">' + (gone ? "" : "Ke-" + (r.try_no || 1)) + "</td>" +
        '<td class="text-right font-mono text-lg font-extrabold">' + (r.score == null ? "" : fmtScore(r.score)) + "</td></tr>";
    }

    function rowMsg(t) { return '<tr><td colspan="8" class="py-8! text-center text-slate-600">' + t + "</td></tr>"; }
    function load() {
      if (!sid) return;
      setExport();
      bodyEl.hidden = false;
      showEmpty("");
      if (!rowsEl.children.length) rowsEl.innerHTML = loadRows(8);
      var qv = qEl.value.trim();
      var url = ADM + "/hasil/list?schedule_id=" + encodeURIComponent(sid) + "&page=" + page + "&per=" + per + sfQS() +
        (state ? "&state=" + state : "") + (qv ? "&q=" + encodeURIComponent(qv) : "") + (roomEl.value ? "&room=" + encodeURIComponent(roomEl.value) : "");
      var my = ++loadSeq;
      get(url).then(function (j) {
        if (my !== loadSeq) return;
        loadErr();
        var list = j.results || [], c = j.counts || {};
        renderSummary(j.summary || {});
        fillRooms(j.rooms || []);
        Object.keys(c).forEach(function (k) { var el = $("[data-count=" + k + "]", tabsEl); if (el) el.textContent = c[k]; });
        $("[data-tab=running]", tabsEl).hidden = !c.running && state !== "running";
        setInfo(rangeInfo(j.page || page, j.per_page || 50, list.length, j.total || 0));
        rowsEl.innerHTML = list.length ? list.map(rowHTML).join("") :
          rowMsg(qv ? "Tidak ada peserta yang cocok dengan pencarian." :
            state === "pending" ? "Tidak ada yang menunggu koreksi." : state === "absent" ? "Semua peserta sudah ikut." : "Belum ada peserta di sini.");
        renderPager(pagerEl, j.page || page, j.total || 0, j.per_page || 50, function (p) { page = p; load(); },
          function (v) { per = v; page = 1; load(); });
      }).catch(function (e) {
        if (my !== loadSeq) return;
        rowsEl.innerHTML = "";
        bodyEl.hidden = true;
        loadErr("Hasil ujian tidak bisa dimuat", e, load, bodyEl);
      });
    }

    // Detail
    var detail = null, items = {}, dFilter = "all";
    function verdict(a) {
      var v = items[a.question_id], manual = a.question_type === 2 || a.question_type === 9;
      if (v == null) return "";
      if (v < 0) return '<span class="vd vd-wait">Menunggu koreksi</span>';
      if (manual) return '<span class="vd ' + (v >= 1 ? "vd-ok" : v > 0 ? "vd-half" : "vd-bad") + '">Nilai ' + fmtScore(v * 100) + "</span>";
      if (v >= 1) return '<span class="vd vd-ok">Benar</span>';
      if (v > 0) return '<span class="vd vd-half">Sebagian, ' + Math.round(v * 100) + "%</span>";
      return '<span class="vd vd-bad">Salah</span>';
    }
    function inFilter(a, f) {
      var v = items[a.question_id];
      return f === "wrong" ? v != null && v >= 0 && v < 1 : f === "doubt" ? a.is_doubtful : true;
    }
    function drawDetail() {
      var all = detail.answers || [], list = all.filter(function (a) { return inFilter(a, dFilter); });
      $("[data-role=d-list]", modal).innerHTML = list.length ? list.map(function (a) {
        var p = parse(a.payload) || {}, bad = items[a.question_id] === 0;
        return '<tr class="' + (bad ? "vd-row-bad" : "") + '"><td class="text-right font-mono font-bold">' + a.sequence + '</td><td class="d-soal"><strong>' + esc(TYPES[a.question_type] || "Tipe " + a.question_type) + '</strong><span class="ana-text text-slate-600">' + esc(stripHTML(p.text)) + "</span></td>" +
          '<td class="font-bold">' + answerText(a.question_type, a.payload, a.answer) + (a.is_doubtful ? ' <span class="tag-ragu">Ragu</span>' : "") + "</td>" +
          "<td>" + keyAnswerText(a.question_type, a.payload, a.answer_key) + "</td><td>" + verdict(a) + "</td></tr>";
      }).join("") : '<tr><td colspan="5" class="py-6! text-center text-slate-600">' + (all.length ? "Tidak ada jawaban di sini." : "Peserta ini belum menjawab satu soal pun.") + "</td></tr>";
      $$("[data-dfilter]", modal).forEach(function (b) {
        var f = b.getAttribute("data-dfilter");
        b.setAttribute("aria-selected", f === dFilter ? "true" : "false");
        $(".tab-count", b).textContent = all.filter(function (a) { return inFilter(a, f); }).length;
      });
    }
    // histLines: riwayat percobaan dan nilai tiap bagian, bila ada.
    function histLines(tries, parts) {
      var out = tries.map(function (t) {
        return "<li>Percobaan ke-" + t.try_no + (t.score == null ? ", belum dinilai" : ", nilai <strong>" + fmtScore(t.score) + "</strong>") + (t.blur_count ? ", keluar layar " + t.blur_count + " kali" : "") + "</li>";
      });
      if (parts.length > 1) parts.forEach(function (v, i) { out.push("<li>Bagian " + (i + 1) + " dari " + parts.length + ", nilai <strong>" + fmtScore(v) + "</strong></li>"); });
      if (!out.length) return "";
      return '<div class="d-hist"><strong>' + (tries.length ? "Riwayat, dipakai nilai tertinggi" : "Nilai tiap bagian") + "</strong><ul>" + out.join("") + "</ul></div>";
    }
    rowsEl.addEventListener("click", function (e) {
      var b = e.target.closest("[data-act=detail]");
      if (!b) return;
      var aid = b.getAttribute("data-id"), pending = b.getAttribute("data-state") === "pending" && can("koreksi.view"), peserta = b.getAttribute("data-student");
      openModal(b.textContent, '<p class="text-slate-600">Memuat...</p>');
      get(ADM + "/hasil/detail?attempt_id=" + encodeURIComponent(aid)).then(function (j) {
        detail = j.detail || {};
        items = j.items || {};
        dFilter = "all";
        var pu = ADM + "/hasil/cetak?attempt_id=" + encodeURIComponent(aid), tries = j.tries || [];
        var jam = (detail.started_at ? fmtTime(detail.started_at) : "") + (detail.submitted_at ? " sampai " + fmtTime(detail.submitted_at) : "");
        var tab = function (f, label) { return '<button type="button" class="tab-c" role="tab" data-dfilter="' + f + '">' + label + ' <span class="tab-count">0</span></button>'; };
        $("[data-role=modal-body]", modal).innerHTML = '<div class="d-head">' +
          '<div><span class="text-slate-600">Nilai</span><strong class="d-score' + (detail.score == null ? ' is-none">Belum ada' : '">' + fmtScore(detail.score)) + "</strong></div>" +
          '<ul class="d-info"><li class="font-mono">' + esc(detail.exam_no) + "</li><li>" + jam + "</li><li>" + (detail.blur_count ? "keluar layar " + detail.blur_count + " kali" : "tidak pernah keluar layar") + "</li></ul>" +
          histLines(tries, j.parts || []) + "</div>" +
          '<div class="d-tools"><div class="tabs-count" role="tablist" aria-label="Saring jawaban">' + tab("all", "Semua") + tab("wrong", "Belum benar") + tab("doubt", "Ragu") + "</div>" +
          '<details class="menu" data-menu><summary class="btn">' + svg("printer", "size-5") + "Cetak" + svg("chevron", "menu-caret size-4") + "</summary>" +
            '<div class="menu-panel"><a class="menu-item" target="_blank" rel="noopener" href="' + pu + '">Tanpa kunci jawaban</a>' +
            '<a class="menu-item" target="_blank" rel="noopener" href="' + pu + '&kunci=1">Dengan kunci jawaban</a></div></details></div>' +
          '<div class="overflow-x-auto"><table class="d-table min-w-full text-left"><thead><tr><th class="text-right">No</th><th>Soal</th><th>Jawaban siswa</th><th>Kunci</th><th>Hasil</th></tr></thead><tbody data-role="d-list"></tbody></table></div>' +
          '<div class="imp-actions">' + (pending ? '<a class="btn btn-second" href="' + koreksiURL(peserta) + '">Koreksi peserta ini</a>' : "") + '<button type="button" class="btn btn-primary" data-act="modal-close">Tutup</button></div>';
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
      state = t.getAttribute("data-tab") === "all" ? "" : t.getAttribute("data-tab");
      $$("[data-tab]", tabsEl).forEach(function (x) { x.setAttribute("aria-selected", x === t ? "true" : "false"); });
      page = 1;
      load();
    });
    qEl.addEventListener("input", function () {
      clearTimeout(qTimer);
      qTimer = setTimeout(function () { page = 1; load(); }, 300);
    });
    roomEl.addEventListener("change", function () { page = 1; load(); });
    // Export mengikuti isi tabel: saringan, tab status, pencarian, dan ruang.
    function setExport() {
      var qv = qEl.value.trim();
      exportEl.href = ADM + "/hasil/export?schedule_id=" + encodeURIComponent(sid) + sfQS() +
        (state ? "&state=" + encodeURIComponent(state) : "") + (qv ? "&q=" + encodeURIComponent(qv) : "") +
        (roomEl.value ? "&room=" + encodeURIComponent(roomEl.value) : "");
    }
    onSF(function () { page = 1; load(); });

    function pick(v) {
      sid = v;
      page = 1;
      exportEl.hidden = !v;
      if (v) { load(); return; }
      bodyEl.hidden = true;
      sumEl.hidden = true;
      if (schedSel.options.length > 1) showEmpty("Pilih jadwal", "Hasil peserta tampil setelah jadwal dipilih di atas.");
      else showEmpty("Belum ada jadwal", "Hasil muncul di sini setelah ada jadwal yang dikerjakan peserta.");
    }
    rememberSchedule(pick);
    if (!schedSel.value) pick("");
  }

  // Halaman Koreksi
  function pageKoreksi() {
    var schedEl = $("[data-role=ksched]"), peopleEl = $("[data-role=kstudents]"), findEl = $("[data-role=kfind]");
    var qnumsEl = $("[data-role=qnums]"), qheadEl = $("[data-role=qhead]");
    var listEl = $("[data-role=list]"), itemsEl = $("[data-role=items]");
    var tabsEl = $("[data-role=ktabs]"), pagerEl = $("[data-role=pager]"), progEl = $("[data-role=progress]"), modeEl = $("[data-role=kmode]");
    var editable = can("koreksi.save");
    var params = new URLSearchParams(location.search);
    var sid = "", mode = params.get("peserta") ? "student" : "question", qid = params.get("soal") || "", stid = params.get("peserta") || "";
    var state = "pending", page = 1, per = "25", view = null, scheds = [];
    var loadSeq = 0; // respons lama yang datang terlambat diabaikan
    var aiJobsEl = $("[data-role=ai-jobs]"), haltWrap = $("[data-role=ai-halt-wrap]");
    var aiNew = $("[data-ai-mode=antre]"), aiRetry = $("[data-ai-mode=ulangi]");
    var aiTimer = 0, aiOpen = 0, aiSeq = 0;

    // keyBlocks menampilkan jawaban rujukan dan pedoman penilaian; keduanya
    // dipakai guru dan Koreksi AI.
    function keyBlocks(raw) {
      var k = parse(raw) || {}, ref = k.reference || k.text || "", out = "";
      if (ref) out += '<div><h3 class="kq-label">Jawaban rujukan</h3><p class="kq-key">' + esc(ref) + "</p></div>";
      if (k.rubric) out += '<div><h3 class="kq-label">Pedoman penilaian</h3><p class="kq-key">' + esc(k.rubric) + "</p></div>";
      return out || '<div><h3 class="kq-label">Jawaban rujukan</h3><p class="kq-key">Belum diisi. Bisa ditambahkan di bank soal.</p></div>';
    }
    function qName(q) { return "Soal " + q.sequence + (scheds.multiBank ? " " + q.bank_code : "") + ", " + (TYPES[q.question_type] || "").toLowerCase(); }

    // Jadwal
    function schedLabel(x) {
      var left = x.total - x.done;
      return x.name + (x.event_name ? ", " + x.event_name : "") + ", " + (left ? "sisa " + left + " jawaban" : "selesai");
    }
    function loadSchedules(keep) {
      return get(ADM + "/koreksi/schedules").then(function (j) {
        scheds = j.schedules || [];
        if (!scheds.length) {
          schedEl.innerHTML = '<option value="">Tidak ada jadwal</option>';
          if (window.NalarUI) window.NalarUI.refresh(schedEl);
          nothing("Belum ada yang perlu dikoreksi", "Jawaban uraian muncul di sini setelah peserta mengumpulkan ujian.");
          return;
        }
        var want = keep || params.get("jadwal") || (function () { try { return localStorage.getItem("nalar.koreksi"); } catch (e) { return ""; } })();
        if (!scheds.some(function (x) { return x.id === want; })) want = scheds[0].id;
        schedEl.innerHTML = scheds.map(function (x) {
          return '<option value="' + esc(x.id) + '"' + (x.id === want ? " selected" : "") + ">" + esc(schedLabel(x)) + "</option>";
        }).join("");
        if (window.NalarUI) window.NalarUI.refresh(schedEl);
        if (!keep) pickSchedule(want);
      }).catch(function (e) {
        if (keep) fail(e); else loadErr("Daftar koreksi tidak bisa dimuat", e, loadSchedules, $("[data-role=empty]"));
      });
    }
    function pickSchedule(id) {
      sid = id;
      try { localStorage.setItem("nalar.koreksi", id); } catch (e) { /* abaikan */ }
      page = 1;
      aiOpen = 0;
      load();
      loadAI();
    }

    // Koreksi AI: banner antrean berhenti, tombol, dan jumlah yang masih dinilai.
    // Selama masih ada yang dinilai, keadaan diperiksa tiap 5 detik dan daftar
    // dimuat ulang begitu jumlahnya berkurang (kecuali guru sedang mengetik).
    function loadAI() {
      clearTimeout(aiTimer);
      if (!sid) return;
      var my = ++aiSeq;
      get(ADM + "/koreksi/ai?schedule_id=" + encodeURIComponent(sid)).then(function (j) {
        if (my !== aiSeq) return;
        var h = j.halt, jb = j.jobs || {}, open = jb.open || 0;
        haltWrap.hidden = !h;
        if (h) {
          $("[data-role=ai-halt-reason]", haltWrap).textContent = h.reason;
          $("[data-role=ai-halt-at]", haltWrap).textContent = j.halt_at || "";
        }
        if (aiNew) aiNew.hidden = !j.enabled;
        if (aiRetry) {
          aiRetry.hidden = !j.enabled || !jb.failed;
          $("[data-role=ai-retry]").textContent = "Ulangi " + jb.failed + " yang gagal";
        }
        aiJobsEl.textContent = !open ? "" : h ? open + " jawaban menunggu antrean AI berjalan lagi." : "AI sedang menilai " + open + " jawaban.";
        aiJobsEl.hidden = !open;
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
    [aiNew, aiRetry].forEach(function (b) {
      if (!b) return;
      b.addEventListener("click", function () {
        if (!sid) return;
        var m = b.getAttribute("data-ai-mode");
        b.disabled = true;
        post(ADM + "/koreksi/ai", { schedule_id: sid, mode: m }).then(function (j) {
          var msg = j.queued ? j.queued + " jawaban masuk antrean AI." : m === "ulangi" ? "Tidak ada jawaban yang gagal dinilai AI." : "Tidak ada jawaban baru untuk dinilai AI.";
          if (j.teacher) msg += " " + j.teacher + " jawaban tetap dikoreksi guru karena soalnya tanpa jawaban rujukan dan pedoman, atau berisi gambar.";
          note(msg);
          aiOpen = 0;
          load();
          loadAI();
        }).catch(fail).then(function () { b.disabled = false; });
      });
    });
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

    function nothing(title, hint) {
      showEmpty(title, hint);
      [listEl, progEl, modeEl, $("[data-role=pick-question]")].forEach(function (el) { el.hidden = true; });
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
        if (mode === "question" && !qById(qid) && view.questions.length) {
          var q0 = view.questions.filter(function (q) { return q.done < q.total; })[0] || view.questions[0];
          qid = q0.id;
          return load(focusNext);
        }
        if (mode === "student" && !sById(stid) && view.students.length) {
          var s0 = view.students.filter(function (x) { return x.done < x.total; })[0] || view.students[0];
          stid = s0.id;
          return load(focusNext);
        }
        loadErr();
        render(j);
        if (focusNext) focusFirstPending();
      }).catch(function (e) {
        if (my === loadSeq) loadErr("Jawaban tidak bisa dimuat", e, load, $("[data-role=empty]"));
      });
    }

    // Gambar
    function render(j) {
      if (!view.total) { nothing("Belum ada jawaban uraian", "Belum ada peserta jadwal ini yang mengumpulkan jawaban uraian."); return; }
      showEmpty("");
      var student = mode === "student";
      progEl.hidden = false;
      modeEl.hidden = false;
      listEl.hidden = false;
      listEl.classList.toggle("k-split", student);
      var banks = {};
      view.questions.forEach(function (q) { banks[q.bank_code] = 1; });
      scheds.multiBank = Object.keys(banks).length > 1;
      renderProgress();
      $$("[data-mode]").forEach(function (b) { b.setAttribute("aria-pressed", b.getAttribute("data-mode") === mode ? "true" : "false"); });
      $("[data-role=pick-question]").hidden = student;
      $("[data-role=pick-student]").hidden = !student;
      $("[data-role=kwho]").hidden = !student;
      if (student) {
        renderPeople();
        $("[data-role=kname]").textContent = (sById(stid) || {}).name || "";
      } else {
        renderQuestions();
        var q = qById(qid), p = parse(q.payload) || {};
        qheadEl.innerHTML = '<div><h3 class="kq-label">Soal</h3><p class="kq-text">' + esc(stripHTML(p.text)) + "</p></div>" + keyBlocks(q.answer_key);
      }
      renderCounts();
      $$("[data-state]", tabsEl).forEach(function (t) { t.setAttribute("aria-selected", t.getAttribute("data-state") === state ? "true" : "false"); });
      itemsEl.innerHTML = view.items.length ? view.items.map(itemHTML).join("") : '<p class="k-none">' + (({
        pending: "Semua jawaban di sini sudah dinilai.", done: "Belum ada yang dinilai.",
        ai: "Belum ada nilai dari AI.", check: "Tidak ada nilai AI yang perlu dicek.", ai_failed: "Tidak ada jawaban yang gagal dinilai AI."
      })[state] || "Tidak ada jawaban.") + "</p>";
      setInfo(rangeInfo(j.page || page, j.per_page || 25, view.items.length, view.item_total));
      renderPager(pagerEl, j.page || page, view.item_total, j.per_page || 25, function (p) { page = p; load(); },
        function (v) { per = v; page = 1; load(); });
    }
    function renderQuestions() {
      qnumsEl.innerHTML = view.questions.map(function (q) {
        var left = q.total - q.done;
        return '<button type="button" class="k-q" data-q="' + esc(q.id) + '" aria-pressed="' + (q.id === qid) + '"><b>' + q.sequence + "</b><span>" + esc(TYPES[q.question_type] || "") + (scheds.multiBank ? ", " + esc(q.bank_code) : "") + "</span>" +
          (left ? "<small><strong>" + left + "</strong> sisa</small>" : "<small>Selesai</small>") + "</button>";
      }).join("");
    }
    function renderPeople() {
      var f = findEl.value.trim().toLowerCase();
      var list = view.students.filter(function (x) { return !f || (x.name + " " + x.exam_no).toLowerCase().indexOf(f) >= 0; });
      peopleEl.innerHTML = list.length ? list.map(function (x) {
        return '<button type="button" class="k-p" data-s="' + esc(x.id) + '" aria-pressed="' + (x.id === stid) + '"><span><strong>' + esc(x.name) + "</strong><small>" + esc(x.exam_no) + "</small></span><small>" + x.done + " dari " + x.total + "</small></button>";
      }).join("") : '<p class="p-4 text-slate-600">Tidak ada peserta dengan nama itu.</p>';
    }
    // Tab saringan AI hanya tampil bila ada isinya (atau sedang dipilih).
    function renderCounts() {
      $("[data-kcount=pending]", tabsEl).textContent = view.pending_count;
      $("[data-kcount=done]", tabsEl).textContent = view.done_count;
      $("[data-kcount=all]", tabsEl).textContent = view.pending_count + view.done_count;
      [["ai", view.ai_count], ["check", view.check_count], ["ai_failed", view.ai_failed_count]].forEach(function (x) {
        $("[data-kcount=" + x[0] + "]", tabsEl).textContent = x[1] || 0;
        $('[data-state="' + x[0] + '"]', tabsEl).hidden = !x[1] && state !== x[0];
      });
    }
    function qById(id) { return view.questions.filter(function (q) { return q.id === id; })[0]; }
    function sById(id) { return view.students.filter(function (x) { return x.id === id; })[0]; }
    function renderProgress() {
      var pct = view.total ? Math.round(view.done / view.total * 100) : 0;
      $("[data-role=prog-done]").textContent = view.done;
      $("[data-role=prog-total]").textContent = view.total;
      var m = $("[data-role=meter]");
      m.setAttribute("aria-valuenow", pct);
      m.classList.toggle("is-full", pct === 100);
      m.firstElementChild.style.width = pct + "%";
    }
    // Keadaan nilai di samping kotaknya.
    function stateHTML(it) {
      if (it.score != null && it.source === "ai") return it.ai_flag ? '<strong class="k-warn">Dinilai AI, perlu dicek</strong>' : "Dinilai AI";
      if (it.score != null) return "Dinilai" + (it.reviewer_name ? " " + esc(it.reviewer_name) : "");
      if (it.ai_status === "queued" || it.ai_status === "running") return "Menunggu AI";
      if (it.ai_status === "failed") return '<strong class="text-red-600">Gagal dinilai AI</strong>';
      return "Belum dinilai";
    }
    // Alasan AI hanya untuk guru dan admin; tetap tampil sebagai rujukan setelah
    // guru mengubah nilainya.
    function aiHTML(it) {
      if (it.ai_score == null) {
        return it.score == null && it.ai_status === "failed" && it.ai_error ? '<div class="kitem-ai kitem-ai-err">' + svg("spark") + "<p>" + esc(it.ai_error) + "</p></div>" : "";
      }
      var v = fmtScore(it.ai_score), byAI = it.score != null && it.source === "ai", flag = it.ai_flag;
      var use = editable && (byAI ? flag : it.score !== it.ai_score) ? '<button type="button" class="btn btn-second btn-sm" data-act="use-ai" data-val="' + esc(it.ai_score) + '">' + (byAI ? "Setujui " : "Pakai ") + v + "</button>" : "";
      return '<div class="kitem-ai' + (flag ? " kitem-ai-warn" : "") + '">' + svg("spark") + "<p><strong>" + (flag ? "Perlu dicek, nilai AI " : "Nilai AI ") + v + ".</strong> " + esc(it.ai_note || "") +
        (flag ? " Sebabnya: " + esc(aiFlagText(flag)) + "." : "") + "</p>" + use + "</div>";
    }
    function itemHTML(it) {
      var q = qById(it.question_id) || {}, done = it.score != null, byAI = done && it.source === "ai", head, key = esc(it.attempt_id + it.question_id);
      if (mode === "question") head = '<h3 class="kitem-name">' + esc(it.student_name) + '</h3><p class="font-mono text-slate-600">' + esc(it.exam_no) + "</p>";
      else {
        head = '<h3 class="kitem-name">' + esc(qName(q)) + '</h3><p class="text-slate-600">' + esc(stripHTML((parse(q.payload) || {}).text)) + "</p>" +
          '<details class="k-ref"><summary>Rujukan dan pedoman</summary><div class="kq">' + keyBlocks(q.answer_key) + "</div></details>";
      }
      var noteText = byAI ? "" : it.note || ""; // alasan AI sudah tampil di kitem-ai
      var form = editable ? '<form class="kform" data-attempt="' + esc(it.attempt_id) + '" data-question="' + esc(it.question_id) + '" data-submitted="' + esc(it.submitted_at || "") + '">' +
          '<div class="kform-top"><label class="sr-only" for="ks-' + key + '">Nilai untuk ' + esc(it.student_name) + ', 0 sampai 100</label>' +
          '<input id="ks-' + key + '" name="score" type="number" step="any" min="0" max="100" inputmode="decimal" enterkeyhint="done" class="field kscore" value="' + (done ? esc(it.score) : "") + '" required>' +
          '<span data-role="state" aria-live="polite">' + stateHTML(it) + "</span></div>" +
          '<div class="kform-quick">' + [0, 50, 100].map(function (n) { return '<button type="button" class="btn btn-sm" data-quick="' + n + '" aria-label="Beri nilai ' + n + '">' + n + "</button>"; }).join("") + "</div>" +
          '<input name="note" class="field field-sm w-full" maxlength="500" placeholder="Catatan, boleh kosong" aria-label="Catatan untuk ' + esc(it.student_name) + '" autocomplete="off" value="' + esc(noteText) + '">' +
          '<button type="submit" class="btn btn-primary btn-sm">Simpan nilai</button>' +
        "</form>" : '<div class="kform"><div class="kform-top"><strong class="k-ro">' + (done ? fmtScore(it.score) : "-") + "</strong><span>" + stateHTML(it) + "</span></div>" + (noteText ? "<p>" + esc(noteText) + "</p>" : "") + "</div>";
      return '<article class="kitem' + (done ? " is-done" : "") + '"' + (byAI ? ' data-src="ai"' : "") + (byAI && it.ai_flag ? " data-flag" : "") + (!done && it.ai_status === "failed" ? " data-failed" : "") + ">" +
        '<div class="min-w-0">' + head + '<div class="kitem-ans">' + (answerText(it.question_type, q.payload, it.answer) || "-") + "</div>" + aiHTML(it) + "</div>" + form + "</article>";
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
        f.removeAttribute("data-dirty");
        $("[data-role=state]", f).textContent = "Tersimpan" + (r.reviewer_name ? ", " + r.reviewer_name : "");
        if (item.hasAttribute("data-src")) {
          view.ai_count--;
          if (item.hasAttribute("data-flag")) view.check_count--;
          item.removeAttribute("data-src");
          item.removeAttribute("data-flag");
        }
        if (item.hasAttribute("data-failed")) {
          view.ai_failed_count--;
          item.removeAttribute("data-failed");
        }
        if (!wasDone) {
          view.done++;
          view.pending_count--;
          view.done_count++;
          var qq = qById(f.getAttribute("data-question"));
          if (qq) qq.done++;
          renderProgress();
          if (mode === "question") renderQuestions();
          else { var ss = sById(stid); if (ss) ss.done++; renderPeople(); }
          var cur = scheds.filter(function (x) { return x.id === sid; })[0];
          if (cur) { cur.done++; var o = schedEl.querySelector('option[value="' + sid + '"]'); if (o) { o.textContent = schedLabel(cur); if (window.NalarUI) window.NalarUI.refresh(schedEl); } }
        }
        renderCounts();
        if (!focusFirstPending(f)) note("Semua jawaban di halaman ini sudah dinilai.");
      }).catch(fail);
    }
    itemsEl.addEventListener("submit", function (e) { e.preventDefault(); save(e.target); });
    itemsEl.addEventListener("input", function (e) { var f = e.target.closest(".kform"); if (f) f.setAttribute("data-dirty", ""); });
    itemsEl.addEventListener("click", function (e) {
      var b = e.target.closest("[data-quick],[data-act=use-ai]");
      if (!b) return;
      var f = $("form.kform", b.closest(".kitem"));
      f.score.value = b.getAttribute("data-quick") || b.getAttribute("data-val");
      save(f);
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
    findEl.addEventListener("input", renderPeople);
    peopleEl.addEventListener("click", function (e) {
      var b = e.target.closest("[data-s]");
      if (!b) return;
      stid = b.getAttribute("data-s");
      page = 1;
      load(true);
    });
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

  // Halaman Analisis soal
  function pageSummary() {
    var bankEl = $("[data-role=bank]"), genEl = $("[data-act=generate]"), exportEl = $("[data-role=export]"), bodyEl = $("[data-role=body]");
    var statsEl = $("[data-role=stats]"), rowsEl = $("[data-role=rows]"), tabsEl = $("[data-role=tabs]");
    var whenEl = $("[data-role=when]"), freshEl = $("[data-role=fresh]"), mapEl = $("[data-role=map]");
    var sPager = $("[data-role=pager]"), sst = { page: 1, per: 25 };
    var bid = "", banks = [], items = [], stat = null, tab = "all";
    var loadSeq = 0; // respons bank lama yang datang terlambat diabaikan

    function num(v) { return v == null ? "-" : Number(v).toFixed(2).replace(".", ","); }
    function pCat(p) { return p < 0.3 ? "Sukar" : p <= 0.7 ? "Sedang" : "Mudah"; }
    // reasons: sebab sebuah soal perlu dilihat lagi (kosong = baik).
    function reasons(it) {
      var out = [];
      if (it.p_value < 0.3) out.push("terlalu sukar");
      if (it.p_value > 0.9) out.push("terlalu mudah");
      if (it.discrimination < 0) out.push("daya beda minus, periksa kuncinya");
      else if (it.discrimination < 0.2) out.push("daya beda rendah");
      var s = out.join(" dan ");
      return s && s.charAt(0).toUpperCase() + s.slice(1);
    }
    function inTab(it) {
      if (tab === "revise") return !!reasons(it);
      if (tab === "hard") return it.p_value < 0.3;
      if (tab === "easy") return it.p_value > 0.7;
      return true;
    }

    function bankLabel(b) { return b.code + ", " + b.name + (b.result_count ? ", " + b.result_count + " hasil" : ", belum ada hasil"); }
    function loadBanks() { return get(ADM + "/summary/banks").then(function (j) {
      banks = j.banks || [];
      var want = new URLSearchParams(location.search).get("bank") || (function () { try { return localStorage.getItem("nalar.analisis"); } catch (e) { return ""; } })();
      bankEl.innerHTML = '<option value="">Pilih bank soal</option>' + banks.map(function (b) {
        return '<option value="' + esc(b.id) + '"' + (b.id === want ? " selected" : "") + ">" + esc(bankLabel(b)) + "</option>";
      }).join("");
      if (window.NalarUI) window.NalarUI.refresh(bankEl);
      pick(banks.some(function (b) { return b.id === want; }) ? want : "");
    }).catch(function (e) { loadErr("Daftar bank soal tidak bisa dimuat", e, loadBanks, $("[data-role=empty]")); }); }
    loadBanks();

    function pick(id) {
      bid = id;
      try { localStorage.setItem("nalar.analisis", id); } catch (e) { /* abaikan */ }
      if (genEl) genEl.disabled = !bid;
      sst.page = 1;
      load();
    }

    function load() {
      loadErr();
      [statsEl, whenEl, freshEl, exportEl, bodyEl].forEach(function (el) { el.hidden = true; });
      items = [];
      stat = null;
      if (!bid) {
        showEmpty(banks.length ? "Pilih bank soal" : "Belum ada bank soal", "Analisis menunjukkan soal mana yang terlalu sukar, terlalu mudah, atau tidak membedakan siswa.");
        return;
      }
      showEmpty("");
      var q = encodeURIComponent(bid), my = ++loadSeq;
      Promise.all([get(ADM + "/summary/bank?bank_id=" + q), get(ADM + "/summary/items?bank_id=" + q)]).then(function (r) {
        if (my !== loadSeq) return;
        var j = r[0], fresh = j.new_results || 0;
        stat = j.statistic;
        items = r[1].items || [];
        if (!stat) {
          showEmpty(fresh ? "Belum dihitung" : "Belum ada hasil ujian", fresh ? fresh + " hasil ujian siap dianalisis. Tekan Hitung analisis di atas." : "Bank ini belum pernah dipakai di ujian yang sudah dikumpulkan.");
          return;
        }
        whenEl.textContent = "Dihitung " + fmtTime(stat.generated_at) + " dari " + stat.sample_size + " peserta";
        whenEl.hidden = false;
        whenEl.title = (j.schedules || []).map(function (x) { return x.name + (x.event_name ? ", " + x.event_name : "") + " (" + x.graded + ")"; }).join("\n");
        freshEl.innerHTML = "<p><strong>" + fresh + " hasil baru</strong> masuk sejak perhitungan terakhir. Tekan Hitung analisis untuk memperbaruinya.</p>";
        freshEl.hidden = !fresh;
        exportEl.hidden = false;
        exportEl.href = ADM + "/summary/export?bank_id=" + q;
        bodyEl.hidden = false;
        sst.page = 1;
        renderStats();
        renderMap();
        draw();
      }).catch(function (e) { if (my === loadSeq) loadErr("Analisis tidak bisa dimuat", e, load, $("[data-role=empty]")); });
    }

    function renderStats() {
      var bad = items.filter(reasons).length, r = stat.reliability;
      var tiles = [
        [fmtScore(stat.mean), "rata-rata, dari " + fmtScore(stat.min_score) + " sampai " + fmtScore(stat.max_score), ""],
        [fmtScore(stat.std_dev), "simpangan baku", ""],
        stat.reliability_method ? [num(r), "reliabilitas, " + (r >= 0.7 ? "baik" : r >= 0.5 ? "cukup" : "rendah"), ""] : ["-", "reliabilitas", ""],
        [bad, "soal perlu revisi", bad ? "is-red" : ""]
      ];
      statsEl.innerHTML = '<div class="stat-grid">' + tiles.map(function (t) {
        return '<div class="stat"><span class="stat-value ' + t[2] + '">' + esc(t[0]) + '</span><span class="stat-label">' + esc(t[1]) + "</span></div>";
      }).join("") + "</div>";
      statsEl.hidden = false;
    }

    // Peta soal: kesukaran mendatar, daya beda tegak. Bulatan yang bertumpuk
    // digeser sedikit supaya nomornya tetap terbaca.
    function renderMap() {
      var lo = 0, hi = 0.5;
      items.forEach(function (it) { lo = Math.min(lo, it.discrimination); hi = Math.max(hi, it.discrimination); });
      lo = Math.floor(lo * 5 - 1e-9) / 5;
      if (lo > -0.2 && lo < 0) lo = -0.2;
      hi = Math.min(1, Math.ceil((hi + 0.05) * 5) / 5);
      mapEl.innerHTML = '<div class="qmap-in"></div>';
      var box = mapEl.firstChild, w = box.clientWidth, h = box.clientHeight, y = function (d) { return (d - lo) / (hi - lo) * 100; };
      var html = '<div class="qmap-mid"></div>';
      for (var g = lo; g <= hi + 0.001; g += 0.2) html += '<div class="qmap-line" style="bottom:' + y(g) + '%"><span>' + String(Math.round(g * 10) / 10).replace(".", ",") + "</span></div>";
      html += '<div class="qmap-min" style="bottom:' + y(0.2) + '%"><span>Batas daya beda 0,2</span></div>';
      var put = [], D = 30;
      items.forEach(function (it) {
        var x0 = it.p_value * w, y0 = y(it.discrimination) / 100 * h, x = x0, yy = y0;
        for (var n = 1; n < 500 && (x < 0 || x > w || yy < 0 || yy > h || put.some(function (p) { return Math.hypot(p[0] - x, p[1] - yy) < D; })); n++) {
          x = x0 + 5 * Math.sqrt(n) * Math.cos(n * 2.4);
          yy = y0 + 5 * Math.sqrt(n) * Math.sin(n * 2.4);
        }
        put.push([x, yy]);
        html += '<span class="qmap-dot' + (reasons(it) ? " is-bad" : "") + '" style="left:' + (x / w * 100).toFixed(2) + "%;bottom:" + (yy / h * 100).toFixed(2) + '%" title="Soal ' + it.sequence + ", p " + num(it.p_value) + ", daya beda " + num(it.discrimination) + '">' + it.sequence + "</span>";
      });
      html += '<div class="qmap-x"><span style="left:0">0</span><b style="left:15%">Sukar</b><span style="left:30%">0,3</span><b style="left:50%">Sedang</b><span style="left:70%">0,7</span><b style="left:85%">Mudah</b><span style="left:100%">1</span></div>';
      box.innerHTML = html;
      var bad = items.filter(reasons);
      mapEl.setAttribute("aria-label", items.length + " soal, " + bad.length + " perlu revisi. Angkanya ada di tabel di bawah.");
      $("[data-role=revise-list]").innerHTML = bad.length ? bad.slice(0, 7).map(function (it) {
        return '<li><a class="imp-no imp-no-bad" href="' + soalURL(it) + '">' + it.sequence + "</a>" + esc(reasons(it)) + "</li>";
      }).join("") + (bad.length > 7 ? '<li><button type="button" class="link" data-act="all-bad">Lihat ' + (bad.length - 7) + " soal lainnya</button></li>" : "") : "<li>Tidak ada. Semua soal cukup membedakan siswa.</li>";
    }
    function soalURL(it) { return ADM + "/banksoal/" + encodeURIComponent(bid) + "/soal?n=" + it.sequence; }

    // distText: pilihan salah yang paling banyak diambil.
    function distText(it) {
      var d = it.distractors || {}, correct = (parse(it.answer_key) || {}).choice || "";
      var keys = Object.keys(d).filter(function (x) { return x !== correct && d[x]; });
      if (!keys.length) return '<span class="text-slate-600">Tidak ada</span>';
      var letters = keys.every(function (x) { return /^[A-Z]$/.test(x); });
      keys.sort(letters ? undefined : function (a, b) { return d[b] - d[a]; });
      return keys.slice(0, letters ? 6 : 3).map(function (x) {
        var label;
        try { JSON.parse(x); label = answerText(it.question_type, it.payload, x).replace(/<br>/g, "; ").replace(/<[^>]+>/g, ""); } catch (e) { label = esc(x); }
        return '<span class="nw">' + label + " <strong>" + d[x] + "</strong></span>";
      }).join(", ");
    }

    function draw() {
      var n = { all: items.length, revise: 0, hard: 0, easy: 0 };
      items.forEach(function (it) {
        if (reasons(it)) n.revise++;
        if (it.p_value < 0.3) n.hard++;
        if (it.p_value > 0.7) n.easy++;
      });
      Object.keys(n).forEach(function (k) { $("[data-count=" + k + "]", tabsEl).textContent = n[k]; });
      var list = items.filter(inTab), shown = localPage(sPager, list, sst, draw);
      rowsEl.innerHTML = shown.length ? shown.map(function (it) {
        var p = parse(it.payload) || {}, d = it.discrimination;
        return '<tr><td class="text-right font-mono font-bold">' + it.sequence + "</td>" +
          '<td class="ana-c-text"><strong class="ana-text">' + esc(stripHTML(p.text) || "-") + '</strong><span class="block text-slate-600">' + esc(TYPES[it.question_type] || "") + ", " + it.correct_count + " dari " + it.sample_size + " benar</span></td>" +
          '<td><div class="pbar"><b>' + num(it.p_value) + '</b><span><i style="width:' + Math.round(it.p_value * 100) + '%"></i></span>' + pCat(it.p_value) + "</div></td>" +
          '<td><b class="font-mono">' + num(d) + "</b>" + (d < 0.2 ? '<strong class="block text-red-600">' + (d < 0 ? "Minus" : "Rendah") + "</strong>" : "") + "</td>" +
          '<td class="ana-c-dist">' + distText(it) + "</td>" +
          '<td class="text-right"><div class="row-acts"><a class="row-act" href="' + soalURL(it) + '">Buka soal</a></div></td></tr>';
      }).join("") : '<tr><td colspan="6" class="py-8! text-center text-slate-600">Tidak ada soal di sini.</td></tr>';
    }

    function setTab(k) {
      tab = k;
      $$("[data-tab]", tabsEl).forEach(function (x) { x.setAttribute("aria-selected", x.getAttribute("data-tab") === k ? "true" : "false"); });
      sst.page = 1;
      draw();
    }
    tabsEl.addEventListener("click", function (e) {
      var t = e.target.closest("[data-tab]");
      if (t) setTab(t.getAttribute("data-tab"));
    });
    $("[data-role=revise-list]").addEventListener("click", function (e) {
      if (!e.target.closest("[data-act=all-bad]")) return;
      setTab("revise");
      tabsEl.scrollIntoView({ block: "start" });
    });
    var lastW = window.innerWidth, rz = 0;
    window.addEventListener("resize", function () {
      if (window.innerWidth === lastW) return;
      lastW = window.innerWidth;
      clearTimeout(rz);
      rz = setTimeout(function () { if (stat) renderMap(); }, 150);
    });
    bankEl.addEventListener("change", function () { pick(bankEl.value); });
    if (genEl) genEl.addEventListener("click", function () {
      if (!bid) return;
      var lab = $("[data-role=gen-label]", genEl);
      genEl.disabled = true;
      lab.textContent = "Menghitung...";
      post(ADM + "/summary/generate", { bank_id: bid }).then(function () {
        note("Analisis selesai dihitung.");
        load();
        get(ADM + "/summary/banks").then(function (j) { banks = j.banks || banks; });
      }).catch(fail).then(function () {
        genEl.disabled = false;
        lab.textContent = "Hitung analisis";
      });
    });
  }

  // Halaman Ledger
  function pageLedger() {
    var evEl = $("[data-role=event]"), exportEl = $("[data-role=export]"), printEl = $("[data-role=print]"), sortEl = $("[data-role=sort]");
    var tableEl = $("[data-role=table]"), bodyEl = $("[data-role=body]"), lPager = $("[data-role=pager]"), lst = { page: 1, per: 25 };
    var cols = [], rows = [], avgs = [];

    function cellHTML(c) {
      if (c.state === "scored") return fmtScore(c.score);
      if (c.state === "pending") return '<strong class="font-sans" title="Sudah dikumpulkan, belum selesai dikoreksi">Menunggu</strong>';
      if (c.state === "running") return '<span class="font-sans">Mengerjakan</span>';
      return '<span title="Belum ikut">-</span>';
    }
    function sorted() {
      var list = rows.slice(), byNo = function (a, b) { return String(a.exam_no).localeCompare(String(b.exam_no)); };
      list.sort(sortEl.value === "rank" ? function (a, b) { return (a.rank || 1e9) - (b.rank || 1e9) || byNo(a, b); } : byNo);
      return list;
    }
    function drawLedger() {
      var shown = localPage(lPager, sorted(), lst, drawLedger);
      if (!rows.length) return;
      var num = function (v, cls) { return '<td class="text-right font-mono' + (cls || "") + '">' + v + "</td>"; };
      var scored = rows.filter(function (r) { return r.average != null; });
      var mean = scored.length ? scored.reduce(function (n, r) { return n + r.average; }, 0) / scored.length : null;
      tableEl.innerHTML = '<table class="led-table min-w-full text-left"><thead><tr><th class="text-right">Peringkat</th><th>Peserta</th>' +
        cols.map(function (c) { return '<th class="text-right" title="' + esc(c.subject_name || "") + '">' + esc(c.schedule_name) + "</th>"; }).join("") +
        '<th class="text-right">Total</th><th class="text-right">Rata-rata</th></tr></thead><tbody>' +
        shown.map(function (r) {
          return "<tr>" + num(r.rank || "-", " font-extrabold text-lg") + "<td><strong>" + esc(r.student_name) + '</strong><span class="mon-sub"><span class="font-mono">' + esc(r.exam_no) + "</span>" + (r.major_name ? ", " + esc(r.major_name) : "") + "</span></td>" +
            (r.cells || []).map(function (c) { return num(cellHTML(c)); }).join("") +
            num(r.average == null ? "-" : fmtScore(r.total)) + num(r.average == null ? "-" : fmtScore(r.average), " font-extrabold") + "</tr>";
        }).join("") + '</tbody><tfoot><tr class="tbl-sum"><td></td><td><strong>Rata-rata kelas</strong></td>' +
        avgs.map(function (v) { return num(v == null ? "-" : fmtScore(v)); }).join("") + "<td></td>" + num(fmtScore(mean)) + "</tr></tfoot></table>";
    }
    sortEl.addEventListener("change", function () { lst.page = 1; drawLedger(); });
    function loadLedger() {
      var id = evEl.value;
      loadErr();
      exportEl.hidden = printEl.hidden = bodyEl.hidden = true;
      rows = []; cols = []; avgs = []; lst.page = 1;
      if (!id) {
        if (evEl.options.length > 1) showEmpty("Pilih event", "Rekap nilai semua jadwal di event itu tampil di sini.");
        else showEmpty("Belum ada event", "Ledger terisi setelah ada event yang jadwalnya dikerjakan peserta.");
        return;
      }
      showEmpty("");
      try { localStorage.setItem("nalar.ledger", id); } catch (e) { /* abaikan */ }
      exportEl.href = ADM + "/ledger/export?event_id=" + encodeURIComponent(id) + sfQS();
      printEl.href = ADM + "/ledger/cetak?event_id=" + encodeURIComponent(id) + sfQS();
      get(ADM + "/ledger/event?event_id=" + encodeURIComponent(id) + sfQS()).then(function (j) {
        if (evEl.value !== id) return;
        var l = j.ledger || {};
        cols = l.columns || [];
        rows = l.rows || [];
        avgs = l.class_average || [];
        if (!rows.length) { showEmpty("Belum ada nilai", "Belum ada peserta dengan nilai pada event dan saringan ini."); return; }
        exportEl.hidden = printEl.hidden = bodyEl.hidden = false;
        drawLedger();
      }).catch(function (e) { if (evEl.value === id) loadErr("Ledger nilai tidak bisa dimuat", e, loadLedger, $("[data-role=empty]")); });
    }
    evEl.addEventListener("change", loadLedger);
    onSF(loadLedger);
    var last = null;
    try { last = localStorage.getItem("nalar.ledger"); } catch (e) { /* abaikan */ }
    if (last && Array.prototype.some.call(evEl.options, function (o) { return o.value === last; })) {
      evEl.value = last;
      if (window.NalarUI) window.NalarUI.refresh(evEl);
    }
    loadLedger();
  }

  // Halaman Setting
  function pageSetting() {
    var loaded = {};
    function showTab(name) {
      $$("[data-tab]").forEach(function (b) { b.setAttribute("aria-selected", b.getAttribute("data-tab") === name ? "true" : "false"); });
      $$("[data-pane]").forEach(function (p) { p.classList.toggle("hidden", p.getAttribute("data-pane") !== name); });
      $$("[data-for]").forEach(function (b) { b.classList.toggle("hidden", b.getAttribute("data-for") !== name); });
      if (!loaded[name]) {
        loaded[name] = true;
        ({ umum: drawLook, shortcut: loadShortcuts, device: loadDevices, backup: loadPurge, ai: loadAIUsage })[name]();
      }
      history.replaceState(null, "", "#" + name);
    }
    $("[data-role=tabs]").addEventListener("click", function (e) {
      var b = e.target.closest("[data-tab]");
      if (b) showTab(b.getAttribute("data-tab"));
    });

    // Umum
    var formEl = $("form[data-role=settings]"), lookEl = $("[data-role=look]");
    var colorEl = formEl.elements["exam.color"], savedColor = colorEl.value.toLowerCase(), saveBtn = $("[data-role=set-save]");
    // inkOf menggelapkan warna sampai teks putih terbaca, sama dengan Theme.CSS
    // (theme.go) dan applyColor (exam.js).
    function inkOf(hex) {
      var c = [1, 3, 5].map(function (i) { return parseInt(hex.substr(i, 2), 16); });
      function onWhite() {
        var l = c.map(function (x) { x /= 255; return x <= 0.03928 ? x / 12.92 : Math.pow((x + 0.055) / 1.055, 2.4); });
        return 1.05 / (0.2126 * l[0] + 0.7152 * l[1] + 0.0722 * l[2] + 0.05);
      }
      for (var n = 0; n < 60 && onWhite() < 5; n++) c = c.map(function (x) { return Math.round(x * 0.95); });
      return "rgb(" + c.join(",") + ")";
    }
    // drawLook menggambar ulang contoh login di samping form.
    function drawLook() {
      if (/^#[0-9a-f]{6}$/i.test(colorEl.value)) lookEl.style.setProperty("--tinta", inkOf(colorEl.value));
      $$(".swatch", formEl).forEach(function (b) { b.setAttribute("aria-pressed", b.getAttribute("data-color").toLowerCase() === colorEl.value.toLowerCase() ? "true" : "false"); });
      lookEl.classList.toggle("is-dark", formEl.elements["exam.theme"].value === "gelap");
      $$("[data-look]", lookEl).forEach(function (el) {
        var v = formEl.elements[el.getAttribute("data-look")].value.trim();
        el.textContent = v || el.getAttribute("data-empty") || "Nama sekolah";
      });
    }
    formEl.addEventListener("input", drawLook);
    formEl.addEventListener("click", function (e) {
      var b = e.target.closest(".swatch");
      if (b) { colorEl.value = b.getAttribute("data-color"); drawLook(); return; }
      if (e.target.closest("[data-act=logo-clear]")) setLogo("");
    });
    function setLogo(url) {
      formEl.elements["school.logo"].value = url;
      $(".logo-box", formEl).innerHTML = url ? '<img src="' + esc(url) + '" alt="Logo sekolah">' : "<span>Belum ada logo</span>";
      $("[data-act=logo-clear]", formEl).hidden = !url;
    }
    var logoFile = $("[data-role=logo-file]");
    if (logoFile) logoFile.addEventListener("change", function () {
      if (!logoFile.files.length) return;
      var fd = new FormData();
      fd.append("file", logoFile.files[0]);
      post(ADM + "/setting/logo", fd).then(function (j) { setLogo(j.url || ""); note("Logo diganti."); }).catch(fail).then(function () { logoFile.value = ""; });
    });
    formEl.addEventListener("submit", function (e) {
      e.preventDefault();
      var body = {}, old = saveBtn.textContent;
      // Checkbox tercentang menimpa input hidden "false" dengan nama sama.
      new FormData(formEl).forEach(function (v, k) { body[k] = v; });
      $$("[data-json-lines]", formEl).forEach(function (t) {
        body[t.getAttribute("data-json-lines")] = JSON.stringify(t.value.split("\n").map(function (x) { return x.trim(); }).filter(Boolean));
      });
      saveBtn.disabled = true;
      saveBtn.textContent = "Menyimpan...";
      post(ADM + "/setting/save", body).then(function () {
        note("Perubahan tersimpan." + (colorEl.value.toLowerCase() !== savedColor ? " Warna baru tampil setelah halaman dimuat ulang." : ""));
        savedColor = colorEl.value.toLowerCase();
      }).catch(fail)
        .then(function () { saveBtn.disabled = false; saveBtn.textContent = old; });
    });

    // Shortcut
    var ROLES = { admin: "Admin", operator: "Operator", guru: "Pengampu" };
    var scTb = $("[data-role=shortcuts]"), scForm = $("form[data-role=shortcut-form]");
    var scList = [], scSt = { page: 1, per: 25 };
    function loadShortcuts() {
      get(ADM + "/setting/shortcuts").then(function (j) {
        scList = j.shortcuts || [];
        drawShortcuts();
      }).catch(function (e) { loadErr("Daftar shortcut tidak bisa dimuat", e, loadShortcuts, scTb.closest(".overflow-x-auto")); });
    }
    function drawShortcuts() {
      var list = localPage($("[data-role=pager]", scTb.closest("section")), scList, scSt, drawShortcuts);
      scTb.innerHTML = list.length ? list.map(function (s) {
        var ic = $('[data-ic="' + String(s.icon).replace(/[^a-z]/g, "") + '"]');
        return "<tr><td><strong>" + esc(ROLES[s.role_code] || s.role_code) + '</strong></td><td><span class="sc-label">' + (ic ? ic.innerHTML : "") + "<strong>" + esc(s.label) + '</strong></span></td><td class="font-mono">' + esc(s.href) +
          "</td><td class=\"text-right\">" + rowActs(rowAct("", "del-shortcut", "danger", "trash", ' data-id="' + esc(s.id) + '" aria-label="Hapus ' + esc(s.label) + '" title="Hapus"')) + "</td></tr>";
      }).join("") : '<tr><td colspan="4" class="py-8! text-center text-slate-600">Belum ada shortcut. Tekan Tambah shortcut di atas.</td></tr>';
    }
    if (scForm) {
      var scErr = $("[data-role=sc-err]", scForm);
      scForm.addEventListener("submit", function (e) {
        e.preventDefault();
        var body = {};
        new FormData(scForm).forEach(function (v, k) { body[k] = v; });
        scErr.hidden = true;
        post(ADM + "/setting/shortcuts", body).then(function () {
          note("Shortcut ditambahkan.");
          scForm.reset();
          NalarUI.closePopup(scForm);
          loadShortcuts();
        }).catch(function (err) { scErr.textContent = err.message; scErr.hidden = false; });
      });
      scTb.addEventListener("click", function (e) {
        var b = e.target.closest("[data-act=del-shortcut]");
        if (!b) return;
        ask("Hapus shortcut " + $(".sc-label strong", b.closest("tr")).textContent + "?", true, "Hapus shortcut").then(function (y) {
          if (y) post(ADM + "/setting/shortcuts/delete", { id: b.getAttribute("data-id") }).then(function () { note("Shortcut dihapus."); loadShortcuts(); }).catch(fail);
        });
      });
    }

    // Perangkat
    var devTb = $("[data-role=devices]"), devQ = $("[data-role=dev-q]"), devState = $("[data-role=dev-state]");
    var dvList = [], dvSt = { page: 1, per: 25 };
    function loadDevices() {
      get(ADM + "/devices").then(function (j) {
        dvList = j.devices || [];
        drawDevices();
      }).catch(function (e) { loadErr("Daftar perangkat tidak bisa dimuat", e, loadDevices, devTb.closest(".overflow-x-auto")); });
    }
    function drawDevices() {
      var q = devQ.value.trim().toLowerCase(), st = devState.value;
      var hit = dvList.filter(function (d) {
        return (!q || (d.student_name + " " + d.exam_no).toLowerCase().indexOf(q) >= 0) && (!st || d.verified === (st === "ok"));
      });
      var list = localPage($("[data-role=pager]", devTb.closest("section")), hit, dvSt, drawDevices);
      devTb.innerHTML = list.length ? list.map(function (d) {
        var id = ' data-id="' + esc(d.id) + '"';
        return "<tr><td><strong>" + esc(d.student_name) + '</strong><span class="mon-sub font-mono">' + esc(d.exam_no) + '</span></td><td class="col-wide">' +
          esc([d.os, d.name].filter(Boolean).join(", ") || "-") + '</td><td class="dev-ip font-mono">' + esc(d.ip || "-") + '</td><td class="dev-ip font-mono">' + fmtTime(d.last_seen_at) +
          "</td><td>" + (d.verified ? '<span class="badge badge-ok">Terverifikasi</span>' : '<span class="badge badge-warn">Menunggu</span>') + "</td><td class=\"text-right\">" + rowActs(
            (d.verified ? rowAct("Batalkan", "verify", "", "", id + ' data-v="false"') : rowAct("Verifikasi", "verify", "fill", "", id + ' data-v="true"')) +
            rowAct("", "del-device", "danger", "trash", id + ' aria-label="Hapus perangkat ' + esc(d.student_name) + '" title="Hapus"')) + "</td></tr>";
      }).join("") : '<tr><td colspan="6" class="py-8! text-center text-slate-600">' + (dvList.length ? "Tidak ada perangkat yang cocok." : "Belum ada perangkat. Perangkat tercatat setelah siswa masuk ke aplikasi ujian.") + "</td></tr>";
    }
    if (devTb) {
      [devQ, devState].forEach(function (el) { el.addEventListener("input", function () { dvSt.page = 1; drawDevices(); }); });
      devState.addEventListener("change", function () { dvSt.page = 1; drawDevices(); });
      devTb.addEventListener("click", function (e) {
        var b = e.target.closest("[data-act]");
        if (!b) return;
        var id = b.getAttribute("data-id");
        if (b.getAttribute("data-act") === "verify") {
          var on = b.getAttribute("data-v") === "true";
          post(ADM + "/devices/verify", { id: id, verified: on }).then(function () { note(on ? "Perangkat diverifikasi." : "Verifikasi dibatalkan."); loadDevices(); }).catch(fail);
        } else {
          var who = $("strong", b.closest("tr")).textContent;
          ask("Hapus perangkat " + who + "? Perangkat tercatat lagi saat siswa ini masuk.", true, "Hapus perangkat").then(function (y) {
            if (y) post(ADM + "/devices/delete", { id: id }).then(function () { note("Perangkat dihapus."); loadDevices(); }).catch(fail);
          });
        }
      });
      $("[data-act=copy-url]").addEventListener("click", function () {
        var el = $("[data-role=exam-url]");
        navigator.clipboard.writeText(el.textContent).then(function () { note("Alamat disalin."); }, function () {
          getSelection().selectAllChildren(el);
          note("Alamat sudah dipilih. Tekan Ctrl+C untuk menyalin.");
        });
      });
    }

    // Backup dan hapus data
    var PURGE = { attempts: "Pengerjaan ujian", answers: "Jawaban", events: "Catatan kejadian", reviews: "Koreksi", devices: "Perangkat", item_statistics: "Analisis per soal", bank_statistics: "Analisis per bank" };
    var pgForm = $("form[data-role=purge]"), pgText = $("[data-role=purge-text]"), rsForm = $("form[data-role=restore]");
    function loadPurge() {
      get(ADM + "/purge").then(function (j) {
        var c = j.counts || {};
        pgText.textContent = j.confirm_text;
        $("[data-role=purge-counts]").innerHTML = Object.keys(PURGE).filter(function (k) { return c[k] != null; }).map(function (k) {
          return "<div><dt>" + PURGE[k] + "</dt><dd>" + Number(c[k]).toLocaleString("id-ID") + "</dd></div>";
        }).join("");
      }).catch(fail);
    }
    if (rsForm) rsForm.addEventListener("submit", function (e) {
      e.preventDefault();
      var btn = $("[type=submit]", rsForm);
      ask("Pulihkan dari backup? Semua data yang ada sekarang diganti dengan isi berkas.", true, "Pulihkan data").then(function (y) {
        if (!y) return;
        btn.disabled = true;
        post(ADM + "/backup/system/restore", new FormData(rsForm)).then(function () { note("Data dipulihkan dari backup."); rsForm.reset(); }).catch(fail).then(function () { btn.disabled = false; });
      });
    });
    if (pgForm) {
      var pgBtn = $("[type=submit]", pgForm);
      pgForm.confirm.addEventListener("input", function () { pgBtn.disabled = pgForm.confirm.value.trim() !== pgText.textContent; });
      pgForm.addEventListener("submit", function (e) {
        e.preventDefault();
        pgBtn.disabled = true;
        post(ADM + "/purge", { confirm: pgForm.confirm.value }, true).then(function () {
          note("Data transaksi dihapus.");
          pgForm.reset();
          NalarUI.closePopup(pgForm);
          loadPurge();
        }).catch(function (err) { pgBtn.disabled = false; fail(err); });
      });
    }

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
      var fmtEl = $("[data-role=ai-format]", aiForm), fmtOf = function () { return aiForm.elements.format.value; }, urlEl = aiForm.base_url, modelEl = aiForm.model;
      var aiErrEl = $("[data-role=ai-err]", aiForm);
      var defURL = fmtEl.getAttribute("data-default-url"), defModel = fmtEl.getAttribute("data-default-model");
      var syncAIHints = function () {
        var anth = fmtOf() === "anthropic";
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
        if (fmtOf() === "openai" && urlEl.value.trim() === defURL) { urlEl.value = ""; modelEl.value = ""; }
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
        var btn = $("[data-role=ai-save]");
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
        var btn = tForm.querySelector("button[type=submit] span");
        tErr.hidden = true;
        tOut.hidden = true;
        busy(btn, true, "Menguji...");
        post(ADM + "/ai/test", aiBody(tForm)).then(function (j) {
          var t = j.test || {};
          tOut.classList.toggle("kitem-ai-warn", !!t.flag);
          tOut.innerHTML = '<strong class="k-ro">' + esc(fmtVal(t.score)) + "</strong><p>" + esc(t.reason || "") +
            (t.flag ? " <strong>Perlu dicek: " + esc(aiFlagText(t.flag)) + ".</strong>" : "") +
            '<span class="mt-1 block text-slate-600">' + esc((t.model ? t.model + ", " : "") + aiTestText(t)) + "</span></p>";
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
