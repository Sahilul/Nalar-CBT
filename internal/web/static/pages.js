// pages.js: perilaku halaman operasional admin (monitor, hasil, koreksi, dst).
// Hanya aktif bila halaman memiliki elemen [data-page].
(function () {
  "use strict";

  // Alamat dasar area admin (paths.Admin), dari <meta name="admin-base">.
  var ADM = (document.querySelector('meta[name="admin-base"]') || {}).content || "/dapur";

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

  // ---------- notifikasi ----------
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

  // ---------- HTTP ----------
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

  // ---------- modal ----------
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
    if (e.key === "Escape" && !modal.classList.contains("hidden")) closeModal();
  });

  // ---------- footer tabel: info jumlah data (pola Desain UI) ----------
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

  // ---------- pager ----------
  // Penggambar nomor halaman ada di ui.js (NalarUI.renderPager) agar sama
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

  // =====================================================================
  // MONITOR
  // =====================================================================
  function pageMonitor() {
    var rowsEl = $("[data-role=rows]"), statsEl = $("[data-role=stats]"), liveEl = $("[data-role=live]");
    var filterEl = $("[data-role=filter]");
    var snap = null, ws = null, sid = "", retry = 0, pollTimer = null;

    function setLive(on) {
      liveEl.textContent = on ? "Langsung" : "Offline";
      liveEl.className = "badge " + (on ? "badge-ok" : "badge-off");
    }

    function renderStats() {
      var by = (snap && snap.by_status) || {};
      var items = [
        ["Total", snap ? snap.total : 0, "text-slate-900"],
        ["Mengerjakan", (by.in_progress || 0) + (by.transition || 0) + (by.paused || 0), "text-brand-700"],
        ["Terblokir", by.blocked || 0, "text-red-600"],
        ["Selesai", (by.submitted || 0) + (by.graded || 0), "text-emerald-600"],
        ["Belum mulai", by.not_started || 0, "text-slate-500"]
      ];
      statsEl.innerHTML = items.map(function (it) {
        return '<div class="card p-4"><div class="text-xs font-semibold uppercase tracking-wide text-slate-500">' + it[0] +
          '</div><div class="mt-1 text-2xl font-extrabold ' + it[2] + '">' + it[1] + "</div></div>";
      }).join("");
    }

    var mst = { page: 1, per: 25 }, mPager = $("[data-role=pager]");
    function renderRows() {
      if (!snap) return;
      var f = filterEl.value;
      var list = (snap.rows || []).filter(function (r) {
        if (!f) return true;
        if (f === "blocked") return r.blocked || r.status === "blocked";
        return r.status === f;
      });
      var shown = localPage(mPager, list, mst, renderRows);
      if (!list.length) {
        rowsEl.innerHTML = '<tr><td colspan="8" class="py-8 text-center text-slate-500">' +
          ((snap.rows || []).length ? "Tidak ada peserta dengan status ini." : "Belum ada peserta yang mulai.") + "</td></tr>";
        return;
      }
      var act = can("monitor.reset"), fin = can("monitor.finish");
      rowsEl.innerHTML = shown.map(function (r) {
        var running = r.status === "in_progress" || r.status === "paused" || r.status === "transition" || r.status === "blocked";
        var btns = "";
        if (act) {
          if (r.blocked || r.status === "blocked") btns += rowAct("Buka blokir", "unblock", "primary", "lock");
          if (running) btns += rowAct("Tambah waktu", "extend", "state", "clock");
        }
        if (fin && running) btns += rowAct("Selesaikan", "finish", "state", "filecheck");
        if (act) {
          btns += rowAct("Reset", "reset", "danger", "x");
        }
        return '<tr data-attempt="' + esc(r.attempt_id) + '" data-student="' + esc(r.student_id) + '">' +
          '<td class="font-mono">' + esc(r.exam_no) + "</td>" +
          '<td class="font-semibold">' + esc(r.student_name) + "</td>" +
          "<td>" + statusBadge(r.status, r.blocked) + "</td>" +
          "<td>" + (Number(r.current_part) + 1) + "</td>" +
          '<td><span class="' + (r.blur_count > 0 ? "font-bold text-amber-600" : "") + '">' + r.blur_count + "</span></td>" +
          (r.status === "paused" ? '<td class="font-mono text-amber-600">Dijeda</td>' :
          '<td class="font-mono" data-deadline="' + (running ? esc(r.deadline_at || "") : "") + '">' + (running ? remaining(r.deadline_at) : "-") + "</td>") +
          "<td>" + fmtScore(r.score) + "</td>" +
          '<td class="whitespace-nowrap text-right">' + rowActs(btns) + "</td></tr>";
      }).join("");
    }

    function loadNotStarted() {
      if (!sid) return;
      get(ADM + "/monitor/not-started?schedule_id=" + encodeURIComponent(sid) + sfQS()).then(function (j) {
        var list = j.students || [];
        $("[data-role=ns-count]").textContent = j.total != null ? j.total : list.length;
        $("[data-role=not-started]").innerHTML = list.length ? '<ul class="divide-y divide-slate-100">' + list.map(function (s) {
          return '<li class="flex justify-between gap-2 py-1.5"><span>' + esc(s.name) + '</span><span class="font-mono text-slate-500">' + esc(s.exam_no) + "</span></li>";
        }).join("") + "</ul>" : '<p class="text-slate-500">Semua peserta sudah mulai.</p>';
      }).catch(fail);
    }

    function loadSnapshot() {
      if (!sid) return;
      return get(ADM + "/monitor/snapshot?schedule_id=" + encodeURIComponent(sid) + sfQS()).then(function (j) {
        snap = j.snapshot;
        setPaused(!!j.paused);
        renderStats();
        renderRows();
      }).catch(fail);
    }

    var pauseBtn = $("[data-act=pause]"), resumeBtn = $("[data-act=resume]"), pausedEl = $("[data-role=paused]");
    function setPaused(on) {
      if (!pauseBtn) return;
      pauseBtn.disabled = !sid;
      pauseBtn.classList.toggle("hidden", on);
      resumeBtn.classList.toggle("hidden", !on);
      pausedEl.classList.toggle("hidden", !on);
    }
    if (pauseBtn) {
      pauseBtn.addEventListener("click", function () {
        if (!sid) return;
        ask("Jeda seluruh peserta yang sedang mengerjakan jadwal ini? Waktu berhenti sampai dilanjutkan.", true).then(function (y) {
          if (!y) return;
          post(ADM + "/monitor/pause", { schedule_id: sid }).then(function (j) { note("Jadwal dijeda (" + j.attempts + " peserta)."); loadSnapshot(); }).catch(fail);
        });
      });
      resumeBtn.addEventListener("click", function () {
        if (!sid) return;
        post(ADM + "/monitor/resume", { schedule_id: sid }).then(function (j) { note("Jadwal dilanjutkan (" + j.attempts + " peserta)."); loadSnapshot(); }).catch(fail);
      });
    }

    function applyAttempt(data) {
      if (!snap || !data) return;
      var rows = snap.rows || (snap.rows = []);
      var idx = -1;
      for (var i = 0; i < rows.length; i++) if (rows[i].attempt_id === data.attempt_id) { idx = i; break; }
      if (idx >= 0) rows[idx] = Object.assign({}, rows[idx], data);
      else { loadSnapshot(); return; }
      var by = {};
      rows.forEach(function (r) { by[r.status] = (by[r.status] || 0) + 1; });
      snap.by_status = by;
      renderStats();
      renderRows();
    }

    function connect() {
      if (ws) { ws.onclose = null; ws.close(); ws = null; }
      if (!sid) return;
      var proto = location.protocol === "https:" ? "wss://" : "ws://";
      try {
        ws = new WebSocket(proto + location.host + ADM + "/monitor/ws?schedule_id=" + encodeURIComponent(sid));
      } catch (e) { setLive(false); return; }
      ws.onopen = function () { setLive(true); retry = 0; };
      ws.onmessage = function (ev) {
        var m;
        try { m = JSON.parse(ev.data); } catch (e) { return; }
        if (m.schedule_id && m.schedule_id !== sid) return;
        if (m.type === "snapshot") { snap = m.data; renderStats(); renderRows(); }
        else if (m.type === "attempt") applyAttempt(m.data);
        else if (m.type === "refresh") loadSnapshot();
      };
      ws.onclose = function () {
        setLive(false);
        ws = null;
        retry = Math.min(retry + 1, 6);
        setTimeout(function () { if (sid) connect(); }, 1000 * retry * 2);
      };
    }

    function select(v) {
      sid = v;
      mst.page = 1;
      snap = null;
      clearInterval(pollTimer);
      if (!sid) {
        if (ws) { ws.onclose = null; ws.close(); ws = null; }
        setLive(false);
        rowsEl.innerHTML = '<tr><td colspan="8" class="py-8 text-center text-slate-500">Pilih jadwal untuk memantau.</td></tr>';
        statsEl.innerHTML = "";
        return;
      }
      rowsEl.innerHTML = '<tr><td colspan="8" class="py-8 text-center text-slate-500">Memuat...</td></tr>';
      loadSnapshot();
      loadNotStarted();
      connect();
      // Cadangan bila WebSocket terputus: segarkan berkala.
      pollTimer = setInterval(function () {
        if (!ws || ws.readyState !== 1) loadSnapshot();
        loadNotStarted();
      }, 20000);
    }

    filterEl.addEventListener("change", function () { mst.page = 1; renderRows(); });
    onSF(function () { if (sid) { loadSnapshot(); loadNotStarted(); } });
    setInterval(function () {
      $$("[data-deadline]", rowsEl).forEach(function (td) {
        var d = td.getAttribute("data-deadline");
        if (d) td.textContent = remaining(d);
      });
    }, 1000);

    rowsEl.addEventListener("click", function (e) {
      var b = e.target.closest("[data-act]");
      if (!b) return;
      var tr = b.closest("tr"), aid = tr.getAttribute("data-attempt");
      var act = b.getAttribute("data-act");
      if (act === "reset") {
        ask("Reset peserta ini? Semua jawaban dihapus dan peserta kembali ke belum mulai.", true).then(function (y) {
          if (!y) return;
          post(ADM + "/monitor/reset", { attempt_id: aid }).then(function () { note("Peserta direset."); loadSnapshot(); loadNotStarted(); }).catch(fail);
        });
      } else if (act === "finish") {
        ask("Selesaikan paksa ujian peserta ini? Jawaban yang tersimpan langsung dinilai.", true).then(function (y) {
          if (!y) return;
          post(ADM + "/monitor/force-finish", { attempt_id: aid }).then(function () { note("Ujian peserta diselesaikan."); loadSnapshot(); }).catch(fail);
        });
      } else if (act === "unblock") {
        post(ADM + "/monitor/unblock", { attempt_id: aid }).then(function () { note("Blokir dibuka."); loadSnapshot(); }).catch(fail);
      } else if (act === "extend") {
        NalarUI.prompt("Tambah waktu berapa menit? (1-240)", "5", { type: "number", okText: "Tambah" }).then(function (m) {
          if (m == null) return;
          var n = parseInt(m, 10);
          if (!(n >= 1 && n <= 240)) { note("Menit harus 1-240.", true); return; }
          post(ADM + "/monitor/extend?minutes=" + n, { attempt_id: aid }).then(function () { note("Waktu ditambah " + n + " menit."); loadSnapshot(); }).catch(fail);
        });
      }
    });

    $("form[data-role=broadcast]").addEventListener("submit", function (e) {
      e.preventDefault();
      var ta = e.target.message;
      if (!sid) { note("Pilih jadwal dulu.", true); return; }
      if (!ta.value.trim()) return;
      post(ADM + "/monitor/broadcast", { schedule_id: sid, message: ta.value.trim() }).then(function () {
        note("Pesan terkirim ke peserta.");
        ta.value = "";
      }).catch(fail);
    });

    rememberSchedule(select);
  }

  // =====================================================================
  // UJIAN PESERTA & LOGIN PESERTA (berbasis snapshot monitor)
  // =====================================================================
  function pageParticipants(isLogin) {
    var rowsEl = $("[data-role=rows]"), qEl = $("[data-role=q]");
    var cols = isLogin ? 4 : 7;
    var sid = "", list = [], pst = { page: 1, per: 25 }, pPager = $("[data-role=pager]");

    function render() {
      var q = qEl.value.trim().toLowerCase();
      var f = list.filter(function (r) {
        return !q || (r.exam_no || "").toLowerCase().indexOf(q) >= 0 || (r.name || "").toLowerCase().indexOf(q) >= 0;
      });
      var shown = localPage(pPager, f, pst, render);
      if (!f.length) {
        rowsEl.innerHTML = '<tr><td colspan="' + cols + '" class="py-8 text-center text-slate-500">' +
          (list.length ? "Tidak ada peserta yang cocok dengan pencarian." : "Belum ada peserta di jadwal ini.") + "</td></tr>";
        return;
      }
      var canReset = can("monitor.reset") || isLogin;
      rowsEl.innerHTML = shown.map(function (r) {
        var head = '<tr data-attempt="' + esc(r.attempt_id || "") + '" data-student="' + esc(r.student_id) + '"><td class="font-mono">' + esc(r.exam_no) +
          '</td><td class="font-semibold">' + esc(r.name) + "</td><td>" + statusBadge(r.status, r.blocked) + "</td>";
        if (isLogin) {
          return head + '<td class="whitespace-nowrap text-right">' + rowActs(rowAct("Reset login", "reset-login", "state", "logout")) + "</td></tr>";
        }
        var btn = canReset && r.attempt_id && r.status !== "not_started"
          ? rowAct("Reset ujian", "reset", "danger", "x") : "";
        return head + "<td>" + fmtTime(r.started_at) + "</td><td>" + fmtTime(r.submitted_at) + "</td><td>" + fmtScore(r.score) +
          '</td><td class="whitespace-nowrap text-right">' + rowActs(btn) + "</td></tr>";
      }).join("");
    }

    function load() {
      if (!sid) return;
      rowsEl.innerHTML = '<tr><td colspan="' + cols + '" class="py-8 text-center text-slate-500">Memuat...</td></tr>';
      var q = encodeURIComponent(sid);
      Promise.all([get(ADM + "/monitor/snapshot?schedule_id=" + q + sfQS()), get(ADM + "/monitor/not-started?schedule_id=" + q + sfQS())]).then(function (res) {
        var rows = (res[0].snapshot && res[0].snapshot.rows) || [];
        var seen = {};
        list = rows.map(function (r) {
          seen[r.student_id] = true;
          return { attempt_id: r.attempt_id, student_id: r.student_id, exam_no: r.exam_no, name: r.student_name, status: r.status,
            blocked: r.blocked, started_at: r.started_at, submitted_at: r.submitted_at, score: r.score };
        });
        (res[1].students || []).forEach(function (s) {
          if (!seen[s.student_id]) list.push({ student_id: s.student_id, exam_no: s.exam_no, name: s.name, status: "not_started" });
        });
        list.sort(function (a, b) { return String(a.exam_no).localeCompare(String(b.exam_no), undefined, { numeric: true }); });
        render();
      }).catch(fail);
    }

    qEl.addEventListener("input", function () { pst.page = 1; render(); });
    onSF(load);
    var allBtn = $("[data-act=reset-login-all]");
    if (allBtn) allBtn.addEventListener("click", function () {
      ask("Reset login SEMUA peserta? Seluruh peserta yang sedang login harus masuk ulang. Jawaban tidak hilang.", true).then(function (y) {
        if (y) post(ADM + "/monitor/reset-login-all", {}).then(function (j) { note("Login direset: " + j.sessions + " sesi."); }).catch(fail);
      });
    });
    rowsEl.addEventListener("click", function (e) {
      var b = e.target.closest("[data-act]");
      if (!b) return;
      var tr = b.closest("tr");
      if (b.getAttribute("data-act") === "reset") {
        ask("Reset ujian peserta ini? Semua jawaban dihapus.", true).then(function (y) {
          if (y) post(ADM + "/monitor/reset", { attempt_id: tr.getAttribute("data-attempt") }).then(function () { note("Ujian peserta direset."); load(); }).catch(fail);
        });
      } else {
        ask("Reset login peserta ini?").then(function (y) {
          if (y) post(ADM + "/monitor/reset-login", { student_id: tr.getAttribute("data-student") }).then(function () { note("Login peserta direset."); }).catch(fail);
        });
      }
    });
    rememberSchedule(function (v) { sid = v; pst.page = 1; if (v) load(); });
  }

  // =====================================================================
  // Tampilan jawaban (dipakai Hasil & Koreksi)
  // =====================================================================
  function parse(v) {
    if (v == null) return null;
    if (typeof v === "string") { try { return JSON.parse(v); } catch (e) { return v; } }
    return v;
  }
  function stripHTML(h) {
    var d = document.createElement("div");
    d.innerHTML = h || "";
    return d.textContent || "";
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
      case 12: return (ans.checks || []).map(function (r) { return Array.isArray(r) ? r.join("/") : esc(r); }).join("; ") || "-";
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

  // =====================================================================
  // HASIL
  // =====================================================================
  function pageHasil() {
    var rowsEl = $("[data-role=rows]"), exportEl = $("[data-role=export]"), pagerEl = $("[data-role=pager]");
    var qEl = $("[data-role=q]"), qTimer = null;
    var sid = "", page = 1, per = "50";
    if (qEl) qEl.addEventListener("input", function () {
      clearTimeout(qTimer);
      qTimer = setTimeout(function () { page = 1; load(); }, 300);
    });

    function load() {
      if (!sid) return;
      rowsEl.innerHTML = '<tr><td colspan="8" class="py-8 text-center text-slate-500">Memuat...</td></tr>';
      var qv = qEl ? qEl.value.trim() : "";
      get(ADM + "/hasil/list?schedule_id=" + encodeURIComponent(sid) + "&page=" + page + "&per=" + per + sfQS() + (qv ? "&q=" + encodeURIComponent(qv) : "")).then(function (j) {
        var list = j.results || [];
        setInfo(rangeInfo(j.page || page, j.per_page || 50, list.length, j.total || 0, "peserta"));
        if (!list.length) {
          rowsEl.innerHTML = '<tr><td colspan="8" class="py-8 text-center text-slate-500">' + (qv ? "Tidak ada peserta yang cocok dengan pencarian." : "Belum ada hasil.") + "</td></tr>";
        } else {
          rowsEl.innerHTML = list.map(function (r) {
            var btn = can("hasil.detail") ? rowAct("Detail", "detail", "primary", "eye", ' data-id="' + esc(r.attempt_id) + '"') : "";
            return '<tr><td class="font-mono">' + esc(r.exam_no) + '</td><td class="font-semibold">' + esc(r.student_name) + "</td><td>" +
              esc(r.major_name || "-") + "</td><td>" + statusBadge(r.status) + "</td><td>" + r.blur_count + "</td><td>" + fmtTime(r.submitted_at) +
              '</td><td class="text-right font-mono font-bold">' + fmtScore(r.score) + '</td><td class="whitespace-nowrap text-right">' + rowActs(btn) + "</td></tr>";
          }).join("");
        }
        renderPager(pagerEl, j.page || page, j.total || 0, j.per_page || 50, function (p) { page = p; load(); },
          function (v) { per = v; page = 1; load(); });
      }).catch(fail);
    }

    rowsEl.addEventListener("click", function (e) {
      var b = e.target.closest("[data-act=detail]");
      if (!b) return;
      openModal("Detail jawaban", '<p class="text-slate-500">Memuat...</p>');
      get(ADM + "/hasil/detail?attempt_id=" + encodeURIComponent(b.getAttribute("data-id"))).then(function (j) {
        var d = j.detail || {};
        var pu = ADM + "/hasil/cetak?attempt_id=" + encodeURIComponent(b.getAttribute("data-id"));
        var tools = '<div class="mb-3 flex flex-wrap justify-end gap-2"><a class="btn btn-secondary btn-sm" target="_blank" href="' + pu + '">Cetak hasil</a>' +
          '<a class="btn btn-secondary btn-sm" target="_blank" href="' + pu + '&kunci=1">Cetak dengan kunci</a></div>';
        var head = tools + '<div class="mb-4 grid gap-2 text-sm sm:grid-cols-3">' +
          "<div><span class=\"text-slate-500\">Peserta</span><div class=\"font-semibold\">" + esc(d.student_name) + " (" + esc(d.exam_no) + ")</div></div>" +
          "<div><span class=\"text-slate-500\">Status</span><div>" + statusBadge(d.status, d.blocked) + "</div></div>" +
          "<div><span class=\"text-slate-500\">Nilai</span><div class=\"text-xl font-extrabold\">" + fmtScore(d.score) + "</div></div></div>";
        var ans = (d.answers || []).map(function (a) {
          var p = parse(a.payload) || {};
          return '<div class="rounded-xl border border-slate-200 p-3"><div class="mb-1 flex flex-wrap items-center gap-2 text-xs text-slate-500">' +
            '<span class="font-bold text-slate-700">No ' + a.sequence + "</span><span>Bagian " + (a.part_index + 1) + "</span><span>" + esc(TYPES[a.question_type] || "Tipe " + a.question_type) + "</span>" +
            (a.is_doubtful ? '<span class="badge badge-warn">Ragu</span>' : "") + "</div>" +
            '<div class="mb-2 text-sm text-slate-700">' + esc(stripHTML(p.text).slice(0, 240)) + "</div>" +
            '<div class="grid gap-2 text-sm sm:grid-cols-2"><div><span class="text-xs text-slate-500">Jawaban</span><div class="font-semibold">' + answerText(a.question_type, a.payload, a.answer) +
            '</div></div><div><span class="text-xs text-slate-500">Kunci</span><div>' + keyAnswerText(a.question_type, a.payload, a.answer_key) + "</div></div></div></div>";
        }).join("");
        $("[data-role=modal-body]", modal).innerHTML = head + '<div class="space-y-2">' + (ans || '<p class="text-slate-500">Belum ada jawaban.</p>') + "</div>";
      }).catch(function (e) { closeModal(); fail(e); });
    });

    rememberSchedule(function (v) {
      sid = v;
      page = 1;
      exportEl.classList.toggle("hidden", !v);
      exportEl.href = ADM + "/hasil/export?schedule_id=" + encodeURIComponent(v) + sfQS();
      if (v) load();
    });
    onSF(function () {
      page = 1;
      exportEl.href = ADM + "/hasil/export?schedule_id=" + encodeURIComponent(sid) + sfQS();
      load();
    });
  }

  // =====================================================================
  // KOREKSI
  // =====================================================================
  function pageKoreksi() {
    var rowsEl = $("[data-role=rows]"), pagerEl = $("[data-role=pager]");
    var sid = "", page = 1, per = "25", editable = can("koreksi.save");

    function load() {
      if (!sid) return;
      rowsEl.innerHTML = '<div class="card p-8 text-center text-slate-500">Memuat...</div>';
      get(ADM + "/koreksi/answers?schedule_id=" + encodeURIComponent(sid) + "&page=" + page + "&per=" + per).then(function (j) {
        var list = j.answers || [];
        setInfo(rangeInfo(j.page || page, j.per_page || 25, list.length, j.total || 0, "jawaban"));
        if (!list.length) {
          rowsEl.innerHTML = '<div class="card p-8 text-center text-slate-500">Tidak ada jawaban uraian pada jadwal ini.</div>';
        } else {
          rowsEl.innerHTML = list.map(function (a) {
            var p = parse(a.payload) || {};
            var key = parse(a.answer_key) || {};
            var keyText = key.reference || key.text || key.rubric || "";
            var form = editable ? '<form class="mt-3 flex flex-wrap items-end gap-2 border-t border-slate-100 pt-3" data-attempt="' + esc(a.attempt_id) + '" data-question="' + esc(a.question_id) + '">' +
              '<div><label class="label">Nilai</label><input name="score" type="number" step="0.01" min="0" class="field field-sm w-28" required></div>' +
              '<div class="min-w-48 flex-1"><label class="label">Catatan</label><input name="note" class="field field-sm w-full" maxlength="500"></div>' +
              '<button class="btn btn-primary btn-sm" type="submit">Simpan nilai</button><span class="text-xs text-slate-500" data-role="saved"></span></form>' : "";
            return '<div class="card p-4"><div class="mb-2 flex flex-wrap items-center gap-2 text-sm"><span class="font-mono text-slate-500">' + esc(a.exam_no) +
              '</span><span class="font-semibold">' + esc(a.student_name) + '</span><span class="badge badge-info">' + esc(TYPES[a.question_type] || "") + "</span></div>" +
              '<div class="mb-2 rounded-lg bg-slate-50 p-3 text-sm text-slate-700">' + esc(stripHTML(p.text)) + "</div>" +
              '<div class="grid gap-3 sm:grid-cols-2"><div><div class="text-xs font-semibold text-slate-500">Jawaban peserta</div><div class="text-sm">' +
              answerText(a.question_type, a.payload, a.answer) + '</div></div><div><div class="text-xs font-semibold text-slate-500">Kunci / rubrik</div><div class="text-sm text-slate-600 whitespace-pre-wrap">' +
              esc(keyText || "-") + "</div></div></div>" + form + "</div>";
          }).join("");
        }
        renderPager(pagerEl, j.page || page, j.total || 0, j.per_page || 25, function (p) { page = p; load(); },
          function (v) { per = v; page = 1; load(); });
      }).catch(fail);
    }

    rowsEl.addEventListener("submit", function (e) {
      e.preventDefault();
      var f = e.target;
      post(ADM + "/koreksi/save", {
        attempt_id: f.getAttribute("data-attempt"), question_id: f.getAttribute("data-question"),
        score: f.score.value, note: f.note.value, agreed: "true"
      }).then(function () {
        $("[data-role=saved]", f).textContent = "Tersimpan";
        note("Nilai tersimpan.");
      }).catch(fail);
    });
    rememberSchedule(function (v) { sid = v; page = 1; if (v) load(); });
  }

  // =====================================================================
  // SUMMARY
  // =====================================================================
  function pageSummary() {
    var bankEl = $("[data-role=bank]"), genEl = $("[data-act=generate]"), exportEl = $("[data-role=export]");
    var statsEl = $("[data-role=stats]"), rowsEl = $("[data-role=rows]");
    var bid = "";

    function category(p) {
      if (p == null) return "-";
      if (p < 0.3) return '<span class="badge badge-err">Sukar</span>';
      if (p <= 0.7) return '<span class="badge badge-ok">Sedang</span>';
      return '<span class="badge badge-info">Mudah</span>';
    }

    get(ADM + "/summary/banks").then(function (j) {
      var banks = j.banks || [];
      bankEl.innerHTML = '<option value="">Pilih bank soal...</option>' + banks.map(function (b) {
        return '<option value="' + esc(b.id) + '">' + esc(b.code + " - " + b.name) + " (" + b.question_count + " soal)</option>";
      }).join("");
    }).catch(fail);

    function load() {
      setInfo("");
      if (!bid) {
        items = [];
        localPage(sPager, items, sst, drawItems);
        statsEl.innerHTML = "";
        rowsEl.innerHTML = '<tr><td colspan="8" class="py-8 text-center text-slate-500">Pilih bank soal.</td></tr>';
        return;
      }
      rowsEl.innerHTML = '<tr><td colspan="8" class="py-8 text-center text-slate-500">Memuat...</td></tr>';
      var q = encodeURIComponent(bid);
      get(ADM + "/summary/bank?bank_id=" + q).then(function (j) {
        var s = j.statistic || {};
        var items = [["Sampel", s.sample_size, 0], ["Rata-rata", s.mean], ["Simpangan baku", s.std_dev], ["Terendah", s.min_score],
          ["Tertinggi", s.max_score], ["Reliabilitas", s.reliability, 3], ["Dihitung", null]];
        statsEl.innerHTML = items.map(function (it, i) {
          var v = i === 6 ? fmtTime(s.generated_at) : fmtNum(it[1], it[2]);
          return '<div class="card p-3"><div class="text-xs font-semibold text-slate-500">' + it[0] + '</div><div class="mt-1 text-lg font-extrabold">' + v + "</div></div>";
        }).join("");
        exportEl.classList.remove("hidden");
        exportEl.href = ADM + "/summary/export?bank_id=" + q;
      }).catch(function (e) {
        exportEl.classList.add("hidden");
        statsEl.innerHTML = '<div class="card col-span-full p-4 text-sm text-slate-500">' +
          (e.status === 404 ? "Analisis belum dihitung. Klik Hitung analisis." : esc(e.message)) + "</div>";
      });
      get(ADM + "/summary/items?bank_id=" + q).then(function (j) {
        items = j.items || [];
        sst.page = 1;
        drawItems();
      }).catch(fail);
    }

    var items = [], sst = { page: 1, per: 25 }, sPager = $("[data-role=pager]");
    function drawItems() {
        var list = localPage(sPager, items, sst, drawItems);
        if (!items.length) {
          rowsEl.innerHTML = '<tr><td colspan="8" class="py-8 text-center text-slate-500">Belum ada data analisis. Klik Hitung analisis setelah ujian selesai.</td></tr>';
          return;
        }
        rowsEl.innerHTML = list.map(function (it) {
          var dist = it.distractors ? Object.keys(it.distractors).sort().map(function (k) {
            var label;
            try { JSON.parse(k); label = answerText(it.question_type, null, k).replace(/<br>/g, "; ").replace(/<[^>]+>/g, ""); } catch (e) { label = esc(k); }
            return '<div>' + label + ": <b>" + it.distractors[k] + "</b></div>";
          }).join("") : "-";
          var db = it.discrimination;
          var dbCls = db < 0.2 ? "text-red-600" : db >= 0.4 ? "text-emerald-600" : "";
          return "<tr><td>" + it.sequence + "</td><td>" + esc(TYPES[it.question_type] || it.question_type) + '</td><td class="text-right">' + it.sample_size +
            '</td><td class="text-right">' + it.correct_count + '</td><td class="text-right font-mono">' + fmtNum(it.p_value) + "</td><td>" + category(it.p_value) +
            '</td><td class="text-right font-mono ' + dbCls + '">' + fmtNum(db) + '</td><td class="text-xs">' + (dist || "-") + "</td></tr>";
        }).join("");
    }

    bankEl.addEventListener("change", function () {
      bid = bankEl.value;
      if (genEl) genEl.disabled = !bid;
      load();
    });
    if (genEl) genEl.addEventListener("click", function () {
      if (!bid) return;
      genEl.disabled = true;
      genEl.textContent = "Menghitung...";
      post(ADM + "/summary/generate", { bank_id: bid }).then(function () {
        note("Analisis selesai dihitung.");
        load();
      }).catch(fail).then(function () {
        genEl.disabled = false;
        genEl.textContent = "Hitung analisis";
      });
    });
  }

  // =====================================================================
  // LEDGER
  // =====================================================================
  function pageLedger() {
    var evEl = $("[data-role=event]"), exportEl = $("[data-role=export]"), printEl = $("[data-role=print]"), tableEl = $("[data-role=table]");
    var lPager = $("[data-role=pager]"), lst = { page: 1, per: 25 }, cols = [], rows = [];
    function drawLedger() {
      var shown = localPage(lPager, rows, lst, drawLedger);
      if (!rows.length) { tableEl.innerHTML = '<p class="p-8 text-center text-slate-500">Belum ada nilai pada kegiatan ini.</p>'; return; }
      var head = '<tr><th class="text-left">No. Ujian</th><th class="text-left">Nama</th><th class="text-left">Jurusan</th>' +
        cols.map(function (c) { return '<th class="text-right"><div>' + esc(c.subject_name || c.schedule_name) + '</div><div class="text-[11px] font-normal text-slate-500">' + esc(c.schedule_name) + "</div></th>"; }).join("") +
        '<th class="text-right">Total</th></tr>';
      var body = shown.map(function (r) {
        return '<tr><td class="font-mono">' + esc(r.exam_no) + '</td><td class="font-semibold">' + esc(r.student_name) + "</td><td>" + esc(r.major_name || "-") + "</td>" +
          (r.cells || []).map(function (c) { return '<td class="text-right">' + fmtScore(c.score) + "</td>"; }).join("") +
          '<td class="text-right font-bold">' + fmtScore(r.total) + "</td></tr>";
      }).join("");
      tableEl.innerHTML = '<table class="min-w-full divide-y divide-slate-100 text-left"><thead>' + head + '</thead><tbody class="divide-y divide-slate-100">' + body + "</tbody></table>";
    }
    function loadLedger() {
      var id = evEl.value;
      exportEl.classList.toggle("hidden", !id);
      if (printEl) {
        printEl.classList.toggle("hidden", !id);
        printEl.href = ADM + "/ledger/cetak?event_id=" + encodeURIComponent(id) + sfQS();
      }
      rows = []; cols = []; lst.page = 1;
      localPage(lPager, rows, lst, drawLedger);
      if (!id) { tableEl.innerHTML = '<p class="p-8 text-center text-slate-500">Pilih kegiatan.</p>'; return; }
      exportEl.href = ADM + "/ledger/export?event_id=" + encodeURIComponent(id) + sfQS();
      tableEl.innerHTML = '<p class="p-8 text-center text-slate-500">Memuat...</p>';
      get(ADM + "/ledger/event?event_id=" + encodeURIComponent(id) + sfQS()).then(function (j) {
        var l = j.ledger || {};
        cols = l.columns || [];
        rows = l.rows || [];
        drawLedger();
      }).catch(fail);
    }
    evEl.addEventListener("change", loadLedger);
    onSF(loadLedger);
  }


  // =====================================================================
  // SETTING
  // =====================================================================
  function pageSetting() {
    var loaded = {};
    function showTab(name) {
      $$("[data-tab]").forEach(function (b) { b.classList.toggle("pg-on", b.getAttribute("data-tab") === name); });
      $$("[data-pane]").forEach(function (p) { p.classList.toggle("hidden", p.getAttribute("data-pane") !== name); });
      if (!loaded[name]) {
        loaded[name] = true;
        ({ umum: loadSettings, shortcut: loadShortcuts, device: loadDevices, backup: loadPurge })[name]();
      }
      history.replaceState(null, "", "#" + name);
    }
    $("[data-role=tabs]").addEventListener("click", function (e) {
      var b = e.target.closest("[data-tab]");
      if (b) showTab(b.getAttribute("data-tab"));
    });

    // --- umum ---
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

    // --- shortcut ---
    var ROLES = { admin: "Head Master", operator: "Operator", guru: "Pengampu" };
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

    // --- device ---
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

    // --- backup & purge ---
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

    var initial = location.hash.replace("#", "");
    showTab(initial && $("[data-tab=\"" + initial + "\"]") ? initial : "umum");
  }

  var pages = {
    monitor: pageMonitor,
    "ujian-peserta": function () { pageParticipants(false); },
    "login-peserta": function () { pageParticipants(true); },
    hasil: pageHasil,
    koreksi: pageKoreksi,
    summary: pageSummary,
    ledger: pageLedger,
    setting: pageSetting
  };
  if (pages[kind]) pages[kind]();
})();
