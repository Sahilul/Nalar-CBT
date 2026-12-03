// Import bertahap (form[data-import-form][data-staged]):
// 1) POST {url}/cek  → laporan pemeriksaan (dobel, kosong, sudah terdaftar)
// 2) POST {url}/mulai → job berjalan di server
// 3) EventSource {url}/progres?job= → progres realtime, lalu laporan akhir.
(function () {
  "use strict";

  function esc(s) {
    return String(s == null ? "" : s).replace(/[&<>"']/g, function (c) {
      return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c];
    });
  }
  function fmt(n) { return Number(n || 0).toLocaleString("id-ID"); }
  var ICON = {
    ok: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 12.5l4.5 4.5L19 7.5"/></svg>',
    warn: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 8v5M12 16.5v.5"/><path d="M10.3 3.9 2.4 18a2 2 0 0 0 1.7 3h15.8a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0z"/></svg>'
  };
  var KIND = { kosong: "Data kosong", dobel: "Dobel", terdaftar: "Sudah ada", gagal: "Gagal", kode: "Peringatan", sesi: "Sesi" };

  function panel(f) { return f.querySelector("[data-imp-panel]"); }
  function show(f, html) {
    f.querySelector("[data-imp-pick]").hidden = true;
    var p = panel(f);
    p.hidden = false;
    p.innerHTML = html;
    var h = p.querySelector("[tabindex='-1']");
    if (h) h.focus();
  }
  function busy(f, on) {
    var m = f.closest("[data-import-modal]");
    if (on) m.setAttribute("data-imp-busy", ""); else m.removeAttribute("data-imp-busy");
  }

  function reset(f) {
    if (f._es) { f._es.close(); f._es = null; }
    f._token = null;
    var p = panel(f);
    if (p) { p.hidden = true; p.innerHTML = ""; }
    var pick = f.querySelector("[data-imp-pick]");
    if (pick) pick.hidden = false;
    busy(f, false);
  }

  function post(url, body, csrf) {
    return fetch(url, { method: "POST", body: body, credentials: "same-origin", headers: { "X-CSRF-Token": csrf || "" } })
      .then(function (r) {
        return r.json().catch(function () { return { ok: false, error: "Respons server tidak valid (HTTP " + r.status + ")" }; });
      });
  }

  function issueTable(list, caption) {
    if (!list || !list.length) return "";
    var max = 200, rows = list.slice(0, max).map(function (x) {
      return "<tr><td class=\"imp-t-row\">" + esc(x.row) + "</td><td><span class=\"imp-tag is-" + esc(x.kind) + "\">" +
        esc(KIND[x.kind] || x.kind) + "</span></td><td>" + esc(x.message) + "</td></tr>";
    }).join("");
    var more = list.length > max ? "<p class=\"imp-more\">dan " + fmt(list.length - max) + " baris lainnya</p>" : "";
    return "<div class=\"imp-table\"><table><caption class=\"sr-only\">" + esc(caption) + "</caption>" +
      "<thead><tr><th scope=\"col\">Baris</th><th scope=\"col\">Jenis</th><th scope=\"col\">Keterangan</th></tr></thead><tbody>" +
      rows + "</tbody></table></div>" + more;
  }

  function stat(num, label, tone) {
    return "<div class=\"imp-stat" + (tone ? " is-" + tone : "") + "\"><span class=\"imp-stat-n\">" + fmt(num) + "</span>" + esc(label) + "</div>";
  }

  function fileName(f) { var i = f.querySelector("input[type=file]"); return i.files[0] ? i.files[0].name : ""; }

  function renderCheck(f, rep, token) {
    var bad = (rep.issues || []).length, okRows = rep.valid || 0;
    var head = bad
      ? "<div class=\"imp-res is-bad\"><span class=\"imp-res-ic\">" + ICON.warn + "</span><div><h3 tabindex=\"-1\">Berkas perlu diperbaiki</h3>" +
        "<p>" + fmt(bad) + " baris bermasalah. Perbaiki di Excel lalu unggah ulang. Belum ada data yang disimpan.</p></div></div>"
      : okRows
        ? "<div class=\"imp-res is-ok\"><span class=\"imp-res-ic\">" + ICON.ok + "</span><div><h3 tabindex=\"-1\">Berkas siap diimpor</h3>" +
          "<p>Tidak ada No Ujian dobel atau data wajib yang kosong.</p></div></div>"
        : "<div class=\"imp-res is-bad\"><span class=\"imp-res-ic\">" + ICON.warn + "</span><div><h3 tabindex=\"-1\">Berkas kosong</h3>" +
          "<p>Tidak ada baris data di bawah judul kolom.</p></div></div>";
    var stats = "<div class=\"imp-stats\">" + stat(rep.total, "Baris") + stat(okRows, "Siap", "ok") +
      stat(rep.dup, "No Ujian dobel", rep.dup ? "bad" : "") + stat(rep.empty, "Data kosong", rep.empty ? "bad" : "") +
      (rep.exists ? stat(rep.exists, "Sudah terdaftar", "bad") : "") + "</div>";
    var warn = (rep.warnings || []).length
      ? "<details class=\"imp-warn\"><summary>" + fmt(rep.warnings.length) + " peringatan (tidak menghalangi import)</summary>" +
        issueTable(rep.warnings, "Peringatan") + "</details>" : "";
    var act = bad || !okRows
      ? "<button type=\"button\" class=\"btn btn-secondary\" data-imp-act=\"close\">Tutup</button>" +
        "<button type=\"button\" class=\"btn btn-primary\" data-imp-act=\"again\">Unggah ulang</button>"
      : "<button type=\"button\" class=\"btn btn-secondary\" data-imp-act=\"again\">Ganti berkas</button>" +
        "<button type=\"button\" class=\"btn btn-primary\" data-imp-act=\"start\">Import " + fmt(okRows) + " peserta</button>";
    f._token = token;
    show(f, "<p class=\"imp-file\">" + esc(fileName(f)) + "</p>" + head + stats + issueTable(rep.issues, "Baris bermasalah") + warn +
      "<div class=\"imp-actions\">" + act + "</div>");
  }

  function renderProgress(f, j) {
    var pct = j.total ? Math.round((j.done / j.total) * 100) : 0;
    var p = panel(f), bar = p.querySelector("[data-imp-bar]");
    if (!bar) {
      show(f, "<div class=\"imp-run\"><h3 tabindex=\"-1\">Mengimpor peserta</h3>" +
        "<p class=\"imp-run-sub\">Jangan tutup halaman ini sampai selesai.</p>" +
        "<div class=\"imp-bar\" role=\"progressbar\" aria-valuemin=\"0\" aria-valuemax=\"100\" aria-label=\"Progres import\" data-imp-bar><span></span></div>" +
        "<div class=\"imp-run-row\"><span data-imp-count></span><strong data-imp-pct></strong></div>" +
        "<div class=\"imp-stats\" data-imp-live aria-live=\"polite\"></div></div>");
      bar = p.querySelector("[data-imp-bar]");
    }
    bar.setAttribute("aria-valuenow", pct);
    bar.firstChild.style.width = pct + "%";
    p.querySelector("[data-imp-pct]").textContent = pct + "%";
    p.querySelector("[data-imp-count]").textContent = fmt(j.done) + " dari " + fmt(j.total) + " baris";
    p.querySelector("[data-imp-live]").innerHTML = stat(j.created, "Dibuat", "ok") + stat(j.failed, "Gagal", j.failed ? "bad" : "");
  }

  function renderDone(f, j) {
    busy(f, false);
    f._done = true;
    var sec = j.ended && j.started ? Math.max(1, Math.round((new Date(j.ended) - new Date(j.started)) / 1000)) : 0;
    var fail = j.status === "gagal" || j.status === "putus" || j.failed > 0;
    var head = "<div class=\"imp-res " + (fail ? "is-warn" : "is-ok") + "\"><span class=\"imp-res-ic\">" + (fail ? ICON.warn : ICON.ok) + "</span><div>" +
      "<h3 tabindex=\"-1\">" + (j.status === "putus" ? "Progres import terputus" : j.status === "gagal" ? "Import terhenti" : fail ? "Import selesai dengan catatan" : "Import selesai") + "</h3>" +
      "<p>" + (j.message ? esc(j.message) : fmt(j.created) + " peserta baru tersimpan" + (sec ? " dalam " + fmt(sec) + " detik" : "") + ".") + "</p></div></div>";
    var stats = j.status === "putus" ? "" : "<div class=\"imp-stats\">" + stat(j.total, "Diproses") + stat(j.created, "Dibuat", "ok") + stat(j.failed, "Gagal", j.failed ? "bad" : "") + "</div>";
    // Password buatan sistem: berkas sekali unduh, berlaku 30 menit.
    var pw = j.password_url
      ? "<div class=\"alert alert-ok\">" + fmt(j.passwords) + " peserta mendapat password buatan sistem. Unduh daftarnya sekarang, berkas hanya bisa diunduh sekali.</div>" +
        "<p><a class=\"btn btn-primary\" href=\"" + esc(j.password_url) + "\" download>Unduh daftar password (.xlsx)</a></p>"
      : "";
    show(f, head + stats + issueTable(j.errors, "Baris gagal") + pw +
      "<div class=\"imp-actions\"><button type=\"button\" class=\"btn btn-secondary\" data-imp-act=\"again\">Import lagi</button>" +
      "<button type=\"button\" class=\"btn btn-primary\" data-imp-act=\"finish\">Selesai</button></div>");
  }

  function check(f) {
    var inp = f.querySelector("input[type=file]"), btn = f.querySelector("[data-import-submit]");
    var fd = new FormData();
    fd.append("file", inp.files[0]);
    btn.disabled = true;
    btn.textContent = "Memeriksa...";
    busy(f, true);
    post(f.getAttribute("action") + "/cek", fd, f.getAttribute("data-csrf")).then(function (j) {
      busy(f, false);
      btn.textContent = "Periksa berkas";
      btn.disabled = false;
      if (!j.ok) return window.NalarUI.alert(j.error || "Berkas gagal diperiksa.");
      renderCheck(f, j.report || {}, j.token);
    }).catch(function () {
      busy(f, false);
      btn.textContent = "Periksa berkas";
      btn.disabled = false;
      window.NalarUI.alert("Koneksi gagal.");
    });
  }

  function start(f) {
    var fd = new FormData();
    fd.append("token", f._token || "");
    var base = f.getAttribute("action");
    busy(f, true);
    renderProgress(f, { total: 0, done: 0, created: 0, failed: 0 });
    post(base + "/mulai", fd, f.getAttribute("data-csrf")).then(function (j) {
      if (!j.ok) { busy(f, false); reset(f); return window.NalarUI.alert(j.error || "Import gagal dimulai."); }
      renderProgress(f, { total: j.total, done: 0, created: 0, failed: 0 });
      var es = new EventSource(base + "/progres?job=" + encodeURIComponent(j.job));
      f._es = es;
      var errs = 0;
      es.addEventListener("progress", function (e) { errs = 0; renderProgress(f, JSON.parse(e.data)); });
      // Bila /progres gagal (ditolak server atau putus berulang), modal
      // tidak boleh terkunci "sibuk".
      es.onerror = function () {
        errs++;
        if (es.readyState !== EventSource.CLOSED && errs < 5) return; // browser mencoba lagi
        es.close(); f._es = null;
        renderDone(f, { status: "putus", total: j.total, created: 0, failed: 0,
          message: "Progres import tidak bisa dibaca karena koneksi terputus. Import mungkin tetap berjalan di server; muat ulang halaman untuk melihat data." });
      };
      es.addEventListener("done", function (e) { es.close(); f._es = null; renderDone(f, JSON.parse(e.data)); });
      es.addEventListener("gone", function () {
        es.close(); f._es = null;
        renderDone(f, { status: "gagal", total: j.total, created: 0, failed: 0, message: "Status import tidak ditemukan. Muat ulang halaman untuk melihat data." });
      });
    }).catch(function () { busy(f, false); reset(f); window.NalarUI.alert("Koneksi gagal."); });
  }

  document.addEventListener("submit", function (e) {
    var f = e.target;
    if (!f.matches || !f.matches("[data-import-form][data-staged]")) return;
    e.preventDefault();
    e.stopImmediatePropagation();
    if (f.querySelector("input[type=file]").files.length) check(f);
  }, true);

  document.addEventListener("click", function (e) {
    var b = e.target.closest && e.target.closest("[data-imp-act]");
    if (!b) return;
    var f = b.closest("[data-import-form]"), act = b.getAttribute("data-imp-act");
    if (act === "start") { b.disabled = true; start(f); return; }
    if (act === "again") {
      var keepDone = f._done;
      f.reset(); reset(f);
      f.dispatchEvent(new Event("change", { bubbles: true }));
      f._done = keepDone;
      f.querySelector("input[type=file]").focus();
      return;
    }
    if (act === "close" || act === "finish") {
      var x = f.closest("[data-import-modal]").querySelector("[data-import-close]");
      if (x) x.click();
    }
  });

  window.NalarImport = {
    reset: function (f) {
      var done = f._done;
      reset(f);
      f._done = false;
      if (done) location.reload();
    }
  };
})();
