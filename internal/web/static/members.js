// members.js: tempel nomor ujian lalu cek (Anggota group dan peserta ruang
// event), serta modal Tambah (cari + centang peserta) di Anggota group.
// Template: internal/web/group_import.templ dan RoomMembersDialog.
(function () {
  "use strict";

  function $(sel, el) { return (el || document).querySelector(sel); }
  function $$(sel, el) { return Array.prototype.slice.call((el || document).querySelectorAll(sel)); }
  function esc(v) {
    return String(v == null ? "" : v).replace(/[&<>"']/g, function (c) {
      return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c];
    });
  }

  // busy mengunci modal selama menunggu server; atributnya berbeda karena modal
  // group ditutup di berkas ini dan modal ruang ditutup di ui.js.
  function setBusy(el, on) {
    var m = el.closest("[data-gm-modal]"), c = el.closest("[data-create-modal]");
    if (m) m.toggleAttribute("data-busy", on);
    if (c) c.toggleAttribute("data-create-busy", on);
  }
  function busy(form, btn, text) {
    setBusy(form, true);
    btn.disabled = true;
    btn.textContent = text;
  }

  // Tempel nomor ujian: tempel, cek, centang, simpan. Satu .imp berisi langkah
  // tempel [data-gm-step] dan langkah cek [data-gm-result]. Isi modal ruang
  // dipasang belakangan oleh ui.js, jadi kejadian ditangkap di document.
  function boxOf(el) { return el.closest && el.closest(".imp"); }
  function countNos(box) {
    var seen = {}, n = 0;
    // Aturan pecah sama dengan splitExamNos di server.
    $("[data-gm-raw]", box).value.split(/[\s,;]+/).forEach(function (v) {
      v = v.replace(/^["']+|["']+$/g, "").toUpperCase();
      if (v && !seen[v]) { seen[v] = 1; n++; }
    });
    $("[data-gm-count]", box).textContent = n;
  }
  function pasteErr(box, msg) {
    var el = $("[data-gm-err]", box);
    el.textContent = msg || "";
    el.hidden = !msg;
  }
  function showPaste(box) {
    var result = $("[data-gm-result]", box);
    result.hidden = true;
    result.innerHTML = "";
    $("[data-gm-step]", box).hidden = false;
    $("[data-gm-raw]", box).focus();
  }
  function pasteReset(box) {
    $("[data-gm-paste]", box).reset();
    pasteErr(box, "");
    countNos(box);
    showPaste(box);
  }
  function resultSync(box) {
    var f = $("[data-gm-confirm]", box);
    if (!f) return;
    var boxes = $$("input[name=ids]", f);
    var on = boxes.filter(function (b) { return b.checked; }).length;
    $$("[data-gm-n]", f).forEach(function (el) { el.textContent = on; });
    $("[data-gm-submit]", f).disabled = on === 0;
    var all = $("[data-gm-all]", f);
    if (all && boxes.length) { all.checked = on === boxes.length; all.indeterminate = on > 0 && on < boxes.length; }
  }
  function checkNos(form) {
    var box = boxOf(form), btn = $("[data-gm-check]", box), label = btn.innerHTML;
    pasteErr(box, "");
    busy(form, btn, "Mengecek...");
    function done() { setBusy(form, false); btn.disabled = false; btn.innerHTML = label; }
    fetch(form.action, {
      method: "POST",
      credentials: "same-origin",
      headers: { "X-Nalar-Modal": "1" },
      body: new URLSearchParams(new FormData(form))
    }).then(function (r) {
      var ct = r.headers.get("Content-Type") || "";
      if (ct.indexOf("application/json") >= 0) {
        return r.json().then(function (j) { pasteErr(box, j.error || "Gagal mengecek nomor ujian."); done(); });
      }
      if (!r.ok) { pasteErr(box, "Sesi berakhir atau server bermasalah. Muat ulang halaman lalu coba lagi."); done(); return; }
      return r.text().then(function (html) {
        done();
        var result = $("[data-gm-result]", box);
        result.innerHTML = html;
        $("[data-gm-step]", box).hidden = true;
        result.hidden = false;
        window.NalarUI.clientRows($("[data-client-rows]", result));
        resultSync(box);
        var first = $("input[name=ids], [data-gm-back]", result);
        if (first) first.focus();
      });
    }).catch(function () {
      pasteErr(box, "Tidak dapat terhubung ke server. Periksa koneksi lalu coba lagi.");
      done();
    });
  }
  document.addEventListener("input", function (e) {
    if (e.target.matches && e.target.matches("[data-gm-raw]")) countNos(boxOf(e.target));
  });
  document.addEventListener("click", function (e) {
    var b = e.target.closest && e.target.closest("[data-gm-back]");
    if (b) showPaste(boxOf(b));
  });
  document.addEventListener("change", function (e) {
    var f = e.target.closest && e.target.closest("[data-gm-confirm]");
    if (!f) return;
    if (e.target.matches("[data-gm-all]")) {
      $$("input[name=ids]", f).forEach(function (b) { b.checked = e.target.checked; });
    }
    resultSync(boxOf(f));
  });
  document.addEventListener("submit", function (e) {
    var f = e.target;
    if (!f.matches) return;
    if (f.matches("[data-gm-paste]")) { e.preventDefault(); checkNos(f); return; }
    if (!f.matches("[data-gm-confirm]")) return;
    if (!$$("input[name=ids]:checked", f).length) { e.preventDefault(); return; }
    busy(f, $("[data-gm-submit]", f), "Menyimpan...");
  });

  if (!$("[data-gm-open]")) return;

  // Buka/tutup modal.
  var cur = null, opener = null;
  function open(name, btn) {
    var m = $('[data-gm-modal="' + name + '"]');
    if (!m) return;
    cur = m;
    opener = btn;
    m.classList.remove("hidden");
    document.body.style.overflow = "hidden";
    if (name === "tambah") addReset(); else pasteReset($(".imp", m));
  }
  function close() {
    if (!cur || cur.hasAttribute("data-busy")) return;
    cur.classList.add("hidden");
    document.body.style.overflow = "";
    cur = null;
    if (opener) opener.focus();
  }
  document.addEventListener("click", function (e) {
    var o = e.target.closest && e.target.closest("[data-gm-open]");
    if (o) { open(o.getAttribute("data-gm-open"), o); return; }
    if (!cur) return;
    if (e.target === cur || (e.target.closest && e.target.closest("[data-gm-close]"))) close();
  });
  document.addEventListener("keydown", function (e) {
    if (!cur) return;
    // Escape yang sudah dipakai dropdown atau menu di dalam modal diabaikan.
    if (e.key === "Escape") { if (!e.defaultPrevented) { e.preventDefault(); close(); } return; }
    if (e.key !== "Tab") return;
    // Fokus tetap di dalam modal yang terbuka.
    var f = $$('a[href],button:not([disabled]),input:not([type=hidden]):not([disabled]),select,textarea', cur)
      .filter(function (el) { return el.offsetParent !== null; });
    if (!f.length) return;
    var first = f[0], last = f[f.length - 1];
    if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus(); }
    else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus(); }
  });
  // Modal Tambah: cari peserta, centang, simpan.
  var addForm = $("[data-gm-add]");
  var picked = {}; // id -> true, bertahan saat pencarian atau halaman diganti
  var addPage = 1, addPer = 25;
  var timer = null, seq = 0, resetting = false;
  function pickedCount() { return Object.keys(picked).length; }
  function addSync() {
    var n = pickedCount();
    $$("[data-gm-n]", addForm).forEach(function (el) { el.textContent = n; });
    $("[data-gm-submit]", addForm).disabled = n === 0;
    var boxes = $$("[data-gm-list] input[type=checkbox]", addForm);
    var on = boxes.filter(function (b) { return b.checked; }).length;
    var all = $("[data-gm-all]", addForm);
    all.disabled = boxes.length === 0;
    all.checked = boxes.length > 0 && on === boxes.length;
    all.indeterminate = on > 0 && on < boxes.length;
    boxes.forEach(function (b) { b.closest("tr").classList.toggle("is-sel", b.checked); });
  }
  function addMessage(text) {
    $("[data-gm-list]", addForm).innerHTML = '<tr><td colspan="4" class="py-8 text-center text-slate-600">' + esc(text) + "</td></tr>";
  }
  function addDraw(total, shown) {
    window.NalarUI.drawPager($("[data-pager-bar]", addForm), addPage, total, addPer, shown,
      function (p) { addPage = p; addLoad(); },
      function (v) { addPer = v === "all" ? 5000 : Number(v); addPage = 1; addLoad(); });
  }
  function addSearch() { clearTimeout(timer); addPage = 1; addLoad(); }
  function addLoad() {
    var q = $("[data-gm-q]", addForm).value.trim();
    var major = $("[data-gm-major]", addForm).value;
    var my = ++seq;
    var url = addForm.getAttribute("data-src") + "?q=" + encodeURIComponent(q) + "&major=" + encodeURIComponent(major) +
      "&page=" + addPage + "&per=" + (addPer >= 5000 ? "all" : addPer);
    fetch(url, { credentials: "same-origin", headers: { Accept: "application/json" } })
      .then(function (r) { if (!r.ok) throw new Error(r.status); return r.json(); })
      .then(function (j) {
        if (my !== seq) return; // hasil pencarian lama, abaikan
        var list = j.students || [];
        addDraw(j.total || 0, list.length);
        $(".gm-scroll", addForm).scrollTop = 0;
        if (!list.length) {
          addMessage(q || major ? "Tidak ada peserta yang cocok, atau semuanya sudah jadi anggota." : "Semua peserta sudah jadi anggota group ini.");
          addSync();
          return;
        }
        $("[data-gm-list]", addForm).innerHTML = list.map(function (s) {
          return "<tr><td><input type=\"checkbox\" class=\"chk\" data-id=\"" + esc(s.id) + "\"" + (picked[s.id] ? " checked" : "") +
            " aria-label=\"Pilih " + esc(s.name) + "\"></td>" +
            '<td class="whitespace-nowrap font-mono font-bold text-slate-900">' + esc(s.exam_no) + "</td>" +
            '<td class="text-slate-900">' + esc(s.name) + (s.active ? "" : ' <span class="badge badge-warn ml-1">Nonaktif</span>') + "</td>" +
            '<td class="text-slate-600">' + esc(s.major || "-") + "</td></tr>";
        }).join("");
        addSync();
      })
      .catch(function () {
        if (my !== seq) return;
        addDraw(0, 0);
        addMessage("Gagal memuat peserta. Periksa koneksi lalu ketik ulang pencarian.");
      });
  }
  function addReset() {
    picked = {};
    $("[data-gm-q]", addForm).value = "";
    $("[data-gm-major]", addForm).value = "";
    resetting = true; // perbarui label dropdown khusus (ui.js) tanpa memuat dua kali
    $("[data-gm-major]", addForm).dispatchEvent(new Event("change"));
    resetting = false;
    addMessage("Memuat peserta...");
    addSync();
    addSearch();
    $("[data-gm-q]", addForm).focus();
  }
  if (addForm) {
    $("[data-gm-q]", addForm).addEventListener("input", function () {
      clearTimeout(timer);
      timer = setTimeout(addSearch, 250);
    });
    $("[data-gm-q]", addForm).addEventListener("keydown", function (e) {
      if (e.key === "Enter") { e.preventDefault(); addSearch(); }
    });
    $("[data-gm-major]", addForm).addEventListener("change", function () {
      if (!resetting) addSearch();
    });
    addForm.addEventListener("change", function (e) {
      var b = e.target;
      if (b.matches("[data-gm-all]")) {
        $$("[data-gm-list] input[type=checkbox]", addForm).forEach(function (x) {
          x.checked = b.checked;
          if (b.checked) picked[x.getAttribute("data-id")] = true; else delete picked[x.getAttribute("data-id")];
        });
      } else if (b.matches("[data-gm-list] input[type=checkbox]")) {
        if (b.checked) picked[b.getAttribute("data-id")] = true; else delete picked[b.getAttribute("data-id")];
      } else {
        return;
      }
      addSync();
    });
    addForm.addEventListener("submit", function (e) {
      if (!pickedCount()) { e.preventDefault(); return; }
      $("[data-gm-ids]", addForm).innerHTML = Object.keys(picked).map(function (id) {
        return '<input type="hidden" name="ids" value="' + esc(id) + '">';
      }).join("");
      busy(addForm, $("[data-gm-submit]", addForm), "Menyimpan...");
    });
  }
})();
