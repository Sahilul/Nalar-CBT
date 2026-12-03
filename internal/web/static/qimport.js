// qimport.js: modal "Import soal" di halaman Soal bank soal. Guru memilih
// berkas Word (.docx), lalu "Periksa soal" membaca berkas di server dan
// membuka halaman Validasi soal. Belum ada soal yang
// disimpan sampai guru menekan Simpan di halaman itu.
// Template: internal/web/question_import.templ (questionImportModal).
(function () {
  "use strict";

  var modal = document.querySelector("[data-qi-modal]");
  if (!modal) return;

  function $(sel) { return modal.querySelector(sel); }
  var form = $("[data-qi-form]");
  var fileIn = $("[data-qi-file]"), name = $("[data-qi-name]");
  var drop = $("[data-qi-drop]"), checkBtn = $("[data-qi-check]"), errBox = $("[data-qi-err]");
  var nameDefault = name.textContent, opener = null, checkLabel = checkBtn.innerHTML;

  function sync() {
    var has = fileIn.files && fileIn.files.length;
    name.textContent = has ? fileIn.files[0].name : nameDefault;
    drop.classList.toggle("has-file", !!has);
    checkBtn.disabled = !has;
  }
  function showErr(msg) {
    errBox.textContent = msg || "";
    errBox.hidden = !msg;
  }
  function busy(on) {
    if (on) modal.setAttribute("data-busy", ""); else modal.removeAttribute("data-busy");
    checkBtn.disabled = on || !(fileIn.files && fileIn.files.length);
    if (on) checkBtn.textContent = "Membaca berkas..."; else checkBtn.innerHTML = checkLabel;
  }

  function open(btn) {
    opener = btn || null;
    form.reset();
    showErr("");
    sync();
    modal.classList.remove("hidden");
    document.body.style.overflow = "hidden";
    fileIn.focus();
  }
  function close() {
    if (modal.hasAttribute("data-busy")) return;
    modal.classList.add("hidden");
    document.body.style.overflow = "";
    if (opener) opener.focus();
  }

  form.addEventListener("submit", function (e) {
    e.preventDefault();
    if (checkBtn.disabled) return;
    showErr("");
    busy(true);
    fetch(form.action, {
      method: "POST",
      credentials: "same-origin",
      headers: { "X-Nalar-Modal": "1", Accept: "application/json" },
      body: new FormData(form)
    }).then(function (r) {
      return r.json().catch(function () {
        return { error: r.ok ? "Respons server tidak dikenali. Muat ulang halaman lalu coba lagi." : "Sesi berakhir atau server bermasalah. Muat ulang halaman lalu coba lagi." };
      });
    }).then(function (j) {
      if (j.redirect) { location.href = j.redirect; return; }
      busy(false);
      showErr(j.error || "Berkas gagal dibaca.");
    }).catch(function () {
      busy(false);
      showErr("Tidak dapat terhubung ke server. Periksa koneksi lalu coba lagi.");
    });
  });

  fileIn.addEventListener("change", sync);

  document.addEventListener("click", function (e) {
    var o = e.target.closest && e.target.closest("[data-qi-open]");
    if (o) { open(o); return; }
    if (modal.classList.contains("hidden")) return;
    if (e.target === modal || (e.target.closest && e.target.closest("[data-qi-close]"))) close();
  });
  document.addEventListener("keydown", function (e) {
    if (modal.classList.contains("hidden")) return;
    if (e.key === "Escape") {
      // Escape pertama menutup menu Unduh templat (ui.js), bukan modal.
      if (e.defaultPrevented) return;
      e.preventDefault();
      close();
      return;
    }
    if (e.key !== "Tab") return;
    // Fokus tetap di dalam modal.
    var f = Array.prototype.slice.call(modal.querySelectorAll(
      'a[href],button:not([disabled]),input:not([type=hidden]):not([disabled])'
    )).filter(function (el) { return el.offsetParent !== null || el.type === "file"; });
    if (!f.length) return;
    var first = f[0], last = f[f.length - 1];
    if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus(); }
    else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus(); }
  });

  // ?impor=1 (alamat lama /import, tombol Unggah ulang): buka modal langsung.
  var qs = new URLSearchParams(location.search);
  if (qs.get("impor") === "1") {
    qs.delete("impor");
    history.replaceState(null, "", location.pathname + (qs.toString() ? "?" + qs : "") + location.hash);
    open(document.querySelector("[data-qi-open]"));
  }
})();
