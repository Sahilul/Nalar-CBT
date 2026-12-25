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
    ok: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="square" aria-hidden="true"><path d="M5 12.5l4.5 4.5L19 7.5"/></svg>',
    warn: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="square" aria-hidden="true"><path d="M12 8v5M12 16.5v.5"/><path d="M10.3 3.9 2.4 18a2 2 0 0 0 1.7 3h15.8a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0z"/></svg>'
  };
  var KIND = { kosong: "Data kosong", dobel: "Nomor ganda", terdaftar: "Sudah ada", gagal: "Gagal", kode: "Peringatan", sesi: "Sesi" };

  function panel(f) { return f.querySelector("[data-imp-panel]"); }
  function show(f, html) {
    f.querySelector("[data-imp-pick]").hidden = true;
    var p = panel(f);
    p.hidden = false;
    p.innerHTML = html;
    p.querySelectorAll("[data-client-rows]").forEach(window.NalarUI.clientRows);
    var h = p.querySelector("[tabindex='-1']");
    if (h) h.focus();
  }
  // step menandai tahap berjalan (1-3) di kepala dialog; 4 = semua selesai.
  function step(f, n) {
    f.querySelectorAll("[data-imp-steps] > li").forEach(function (li, i) {
      li.classList.toggle("is-done", i + 1 < n);
      if (i + 1 === n) li.setAttribute("aria-current", "step"); else li.removeAttribute("aria-current");
    });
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
    step(f, 1);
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
    var rows = list.map(function (x) {
      return "<tr data-row><td class=\"imp-t-row\">" + esc(x.row) + "</td><td><span class=\"imp-tag is-" + esc(x.kind) + "\">" +
        esc(KIND[x.kind] || x.kind) + "</span></td><td>" + esc(x.message) + "</td></tr>";
    }).join("");
    return "<div data-client-rows><div class=\"imp-table\"><table><caption class=\"sr-only\">" + esc(caption) + "</caption>" +
      "<thead><tr><th scope=\"col\">Baris</th><th scope=\"col\">Jenis</th><th scope=\"col\">Keterangan</th></tr></thead><tbody>" +
      rows + "</tbody></table></div><div class=\"mt-3\">" + window.NalarUI.pagerBarHTML() + "</div></div>";
  }

  function stat(num, label, tone) {
    return "<div class=\"imp-stat" + (tone ? " is-" + tone : "") + "\"><span class=\"imp-stat-n\">" + fmt(num) + "</span>" + esc(label) + "</div>";
  }

  function fileName(f) { var i = f.querySelector("input[type=file]"); return i.files[0] ? i.files[0].name : ""; }

  function renderCheck(f, rep, token) {
    var bad = (rep.issues || []).length, okRows = rep.valid || 0;
    var head = bad
      ? "<div class=\"imp-res is-bad\"><span class=\"imp-res-ic\">" + ICON.warn + "</span><div><h3 tabindex=\"-1\">Berkas perlu diperbaiki</h3>" +
        "<p>" + fmt(bad) + " baris bermasalah. Perbaiki di Excel lalu unggah ulang. Belum ada yang disimpan.</p></div></div>"
      : okRows
        ? "<div class=\"imp-res is-ok\"><span class=\"imp-res-ic\">" + ICON.ok + "</span><div><h3 tabindex=\"-1\">Berkas siap diimpor</h3>" +
          "<p>Tidak ada nomor ujian ganda atau data wajib yang kosong.</p></div></div>"
        : "<div class=\"imp-res is-bad\"><span class=\"imp-res-ic\">" + ICON.warn + "</span><div><h3 tabindex=\"-1\">Berkas kosong</h3>" +
          "<p>Tidak ada baris data di bawah judul kolom.</p></div></div>";
    var stats = "<div class=\"imp-stats\">" + stat(rep.total, "baris dibaca") + stat(okRows, "siap diimpor", "ok") +
      stat(rep.dup, "ganda", rep.dup ? "bad" : "") + stat(rep.empty, "kosong", rep.empty ? "bad" : "") +
      (rep.exists ? stat(rep.exists, "sudah ada", "bad") : "") + "</div>";
    var warn = (rep.warnings || []).length
      ? "<details class=\"imp-warn\"><summary>" + fmt(rep.warnings.length) + " peringatan (tidak menghalangi impor)</summary>" +
        issueTable(rep.warnings, "Peringatan") + "</details>" : "";
    var act = bad || !okRows
      ? "<button type=\"button\" class=\"btn\" data-imp-act=\"close\">Tutup</button>" +
        "<button type=\"button\" class=\"btn btn-primary\" data-imp-act=\"again\">Unggah ulang</button>"
      : "<button type=\"button\" class=\"btn\" data-imp-act=\"again\">Ganti berkas</button>" +
        "<button type=\"button\" class=\"btn btn-primary\" data-imp-act=\"start\">Impor " + fmt(okRows) + " peserta</button>";
    f._token = token;
    step(f, 2);
    show(f, "<p class=\"imp-file\">" + esc(fileName(f)) + "</p>" + head + stats + issueTable(rep.issues, "Baris bermasalah") + warn +
      "<div class=\"imp-actions\">" + act + "</div>");
  }

  var DOTS = 60;
  function renderProgress(f, j) {
    var n = j.total ? Math.floor((j.done / j.total) * DOTS) : 0;
    var p = panel(f), bar = p.querySelector("[data-imp-bar]");
    if (!bar) {
      step(f, 3);
      show(f, "<div class=\"imp-run\"><div class=\"imp-run-row\"><h3 tabindex=\"-1\">Menyimpan peserta</h3><span data-imp-count></span></div>" +
        "<div class=\"dots\" role=\"progressbar\" aria-valuemin=\"0\" aria-valuemax=\"100\" aria-label=\"Kemajuan impor\" data-imp-bar>" +
        new Array(DOTS + 1).join("<span class=\"dot\"></span>") + "</div>" +
        "<p class=\"imp-run-live\" data-imp-live aria-live=\"polite\"></p>" +
        "<p class=\"imp-run-sub\">Tunggu di sini sampai selesai untuk melihat hasilnya.</p></div>");
      bar = p.querySelector("[data-imp-bar]");
    }
    bar.setAttribute("aria-valuenow", j.total ? Math.round((j.done / j.total) * 100) : 0);
    Array.prototype.forEach.call(bar.children, function (d, i) { d.classList.toggle("dot-done", i < n); });
    p.querySelector("[data-imp-count]").innerHTML = "<strong>" + fmt(j.done) + "</strong> dari " + fmt(j.total);
    p.querySelector("[data-imp-live]").innerHTML = "<strong>" + fmt(j.created) + "</strong> tersimpan <strong" + (j.failed ? " class=\"is-bad\"" : "") + ">" + fmt(j.failed) + "</strong> gagal";
  }

  function renderDone(f, j) {
    busy(f, false);
    f._done = true;
    step(f, 4);
    var sec = j.ended && j.started ? Math.max(1, Math.round((new Date(j.ended) - new Date(j.started)) / 1000)) : 0;
    var fail = j.status === "gagal" || j.status === "putus" || j.failed > 0;
    var head = "<div class=\"imp-res " + (fail ? "is-warn" : "is-ok") + "\"><span class=\"imp-res-ic\">" + (fail ? ICON.warn : ICON.ok) + "</span><div>" +
      "<h3 tabindex=\"-1\">" + (j.status === "putus" ? "Kemajuan impor terputus" : j.status === "gagal" ? "Impor terhenti" : fail ? "Impor selesai dengan catatan" : "Impor selesai") + "</h3>" +
      "<p>" + (j.message ? esc(j.message) : fmt(j.created) + " peserta baru tersimpan" + (sec ? " dalam " + fmt(sec) + " detik" : "") + ".") + "</p></div></div>";
    var stats = j.status === "putus" ? "" : "<div class=\"imp-stats\">" + stat(j.total, "diproses") + stat(j.created, "tersimpan", "ok") + stat(j.failed, "gagal", j.failed ? "bad" : "") + "</div>";
    show(f, head + stats + issueTable(j.errors, "Baris gagal") +
      "<div class=\"imp-actions\"><button type=\"button\" class=\"btn\" data-imp-act=\"again\">Impor lagi</button>" +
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
      if (!j.ok) { busy(f, false); reset(f); return window.NalarUI.alert(j.error || "Impor gagal dimulai."); }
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
          message: "Kemajuan impor tidak bisa dibaca karena koneksi terputus. Impor mungkin tetap berjalan di server; muat ulang halaman untuk melihat data." });
      };
      es.addEventListener("done", function (e) { es.close(); f._es = null; renderDone(f, JSON.parse(e.data)); });
      es.addEventListener("gone", function () {
        es.close(); f._es = null;
        renderDone(f, { status: "gagal", total: j.total, created: 0, failed: 0, message: "Status impor tidak ditemukan. Muat ulang halaman untuk melihat data." });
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
