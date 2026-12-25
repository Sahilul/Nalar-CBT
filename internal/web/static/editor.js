// Editor rich text Nalar CBT.
// Contenteditable sederhana + toolbar + pratinjau KaTeX.
// Tanpa bundler: dimuat langsung sebagai <script> biasa.
(function () {
  "use strict";

  // Alamat dasar area admin (paths.Admin), dari <meta name="admin-base">.
  var ADM = (document.querySelector('meta[name="admin-base"]') || {}).content || "/dapur";

  var MATH_DELIMS = [
    { left: "$$", right: "$$", display: true },
    { left: "\\[", right: "\\]", display: true },
    { left: "$", right: "$", display: false },
    { left: "\\(", right: "\\)", display: false },
  ];

  function renderMath(el) {
    if (typeof window.renderMathInElement !== "function") return;
    try {
      window.renderMathInElement(el, {
        delimiters: MATH_DELIMS,
        throwOnError: false,
        ignoredTags: ["script", "noscript", "style", "textarea", "pre", "code"],
      });
    } catch (e) {
      // biarkan teks mentah bila gagal
    }
  }

  function exec(cmd, arg) {
    document.execCommand(cmd, false, arg || null);
  }


  function csrfToken() {
    var el = document.querySelector('input[name="_csrf"]') || document.querySelector("meta[name=csrf-token]");
    return el ? (el.value || el.getAttribute("content") || "") : "";
  }

  function el(tag, cls, text) {
    var e = document.createElement(tag);
    if (cls) e.className = cls;
    if (text != null) e.textContent = text;
    return e;
  }

  // Dialog unggah/pilih media (bukan dialog bawaan browser). Resolve {id,url,name,mime,kind} atau null.
  function pickMedia(opts) {
    opts = opts || {};
    var kind = opts.kind || "image";
    var base = opts.base || ADM + "/media";
    var label = kind === "audio" ? "audio" : "gambar";
    return new Promise(function (resolve) {
      var ov = el("div", "modal");
      ov.innerHTML = '<div class="imp" role="dialog" aria-modal="true" aria-labelledby="mp-title">' +
        '<div class="imp-head"><h2 id="mp-title" class="imp-title">Pilih ' + label + '</h2><button type="button" class="imp-x" data-x aria-label="Tutup"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" class="size-5" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18"/></svg></button></div>' +
        '<div class="imp-body"><div class="flex flex-wrap items-center justify-between gap-3">' +
        '<label class="search"><span class="sr-only">Cari nama berkas</span><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" aria-hidden="true"><circle cx="11" cy="11" r="6.5"/><path d="M16 16l4.5 4.5"/></svg><input type="search" class="field field-sm" placeholder="Cari nama berkas" data-q></label>' +
        '<label class="btn btn-second"><input type="file" class="sr-only" accept="' + kind + '/*" data-media-file><span data-up>Unggah dari komputer</span></label></div>' +
        '<p class="mt-3" role="status" data-status hidden></p>' +
        '<div class="media-pick-grid mt-4" data-grid></div>' +
        '<div class="mt-4" data-foot></div>' +
        '<p class="mt-4 text-slate-600">' + (kind === "audio" ? "MP3, WAV, OGG, atau M4A." : "JPG, PNG, GIF, atau WEBP.") + ' Berkas juga bisa diseret ke sini.</p>' +
        '<div class="imp-actions"><button type="button" class="btn" data-x>Batal</button></div></div></div>';
      document.body.appendChild(ov);
      function one(s) { return ov.querySelector(s); }
      var file = one("[data-media-file]"), q = one("[data-q]"), grid = one("[data-grid]"), status = one("[data-status]"), up = one("[data-up]"), drop = one(".imp");

      function done(v) {
        document.removeEventListener("keydown", onKey, true);
        ov.remove();
        resolve(v || null);
      }
      function onKey(e) { if (e.key === "Escape") { e.preventDefault(); done(null); } }
      document.addEventListener("keydown", onKey, true);
      ov.addEventListener("click", function (e) { if (e.target === ov || e.target.closest("[data-x]")) done(null); });

      function setStatus(msg, err) {
        status.textContent = msg;
        status.className = "mt-3 " + (err ? "font-bold text-red-600" : "text-slate-600");
        status.hidden = !msg;
        up.textContent = err || !msg ? "Unggah dari komputer" : "Mengunggah...";
      }

      function upload(f) {
        if (!f) return;
        if (f.type && f.type.indexOf(kind + "/") !== 0) { setStatus("Berkas harus berupa " + label + ".", true); return; }
        setStatus("Mengunggah " + f.name + "...");
        var fd = new FormData();
        fd.append("file", f);
        fd.append("kind", kind);
        fetch(base + "/upload.json", {
          method: "POST", body: fd, credentials: "same-origin",
          headers: { "X-CSRF-Token": csrfToken(), Accept: "application/json" }
        }).then(function (r) {
          return r.json().catch(function () { return { ok: false, error: "Unggah gagal (HTTP " + r.status + ")." }; });
        }).then(function (j) {
          if (!j.ok) { setStatus(j.error || "Unggah gagal.", true); return; }
          done(j.media);
        }).catch(function () { setStatus("Koneksi gagal.", true); });
      }
      file.addEventListener("change", function () { upload(file.files[0]); });
      drop.addEventListener("dragover", function (e) { e.preventDefault(); drop.classList.add("media-drop-over"); });
      drop.addEventListener("dragleave", function () { drop.classList.remove("media-drop-over"); });
      drop.addEventListener("drop", function (e) {
        e.preventDefault();
        drop.classList.remove("media-drop-over");
        upload(e.dataTransfer.files[0]);
      });

      var timer, page = 1, seq = 0, foot = one("[data-foot]");
      foot.innerHTML = window.NalarUI.pagerBarHTML(false);
      function draw(total, per, shown) {
        window.NalarUI.drawPager(foot.firstChild, page, total, per, shown, function (p) { page = p; load(); });
      }
      function load() {
        var my = ++seq;
        grid.innerHTML = "";
        grid.appendChild(el("p", "text-slate-600", "Memuat..."));
        fetch(base + "/pick.json?kind=" + kind + "&q=" + encodeURIComponent(q.value) + "&page=" + page, {
          credentials: "same-origin", headers: { Accept: "application/json" }
        }).then(function (r) { return r.json(); }).then(function (j) {
          if (my !== seq) return; // hasil pencarian lama, abaikan
          grid.innerHTML = "";
          var items = (j && j.items) || [];
          draw((j && j.total) || 0, (j && j.per_page) || 60, items.length);
          if (!items.length) { grid.appendChild(el("p", "text-slate-600", q.value ? "Tidak ada " + label + " dengan nama itu." : "Belum ada " + label + ". Unggah yang pertama.")); return; }
          items.forEach(function (m) {
            var b = el("button", "media-pick-item");
            b.type = "button";
            b.title = m.name;
            if (m.kind === "image") { var im = el("img"); im.src = m.url; im.alt = ""; im.loading = "lazy"; b.appendChild(im); }
            else { b.appendChild(el("span", "font-bold", "Audio")); }
            b.appendChild(el("span", "", m.name));
            b.addEventListener("click", function () { done(m); });
            grid.appendChild(b);
          });
        }).catch(function () {
          if (my !== seq) return;
          draw(0, 60, 0);
          grid.innerHTML = "";
          grid.appendChild(el("p", "font-bold text-red-600", "Gagal memuat media. Tutup lalu buka lagi."));
        });
      }
      q.addEventListener("input", function () { clearTimeout(timer); timer = setTimeout(function () { page = 1; load(); }, 300); });
      load();
      q.focus();
    });
  }

  // Field ID media (gambar/audio) dengan tombol Pilih + pratinjau.
  function initMediaField(root) {
    if (root._mf) return;
    root._mf = true;
    var kind = root.getAttribute("data-kind") || "image";
    var val = root.querySelector("[data-media-value]");
    var prev = root.querySelector("[data-media-preview]");
    var clr = root.querySelector("[data-media-clear]");
    function render(m) {
      prev.innerHTML = "";
      if (!m) {
        prev.appendChild(el("span", "text-slate-600", "Belum ada " + (kind === "audio" ? "audio" : "gambar")));
        clr.hidden = true;
        return;
      }
      var node = el(kind === "audio" ? "audio" : "img");
      node.src = m.url;
      if (kind === "audio") { node.controls = true; node.preload = "none"; } else { node.alt = ""; }
      prev.appendChild(node);
      clr.hidden = false;
    }
    root.querySelector("[data-media-pick]").addEventListener("click", function () {
      pickMedia({ kind: kind }).then(function (m) {
        if (!m) return;
        val.value = m.id;
        render(m);
      });
    });
    clr.addEventListener("click", function () { val.value = ""; render(null); });
  }

  function initEditor(root) {
    var input = root.querySelector("[data-rte-input]");
    var hidden = root.querySelector("[data-rte-value]");
    var preview = root.querySelector("[data-rte-preview]");
    if (!input || !hidden || root._rte) return;
    root._rte = true;

    function sync() {
      hidden.value = input.innerHTML;
    }

    input.addEventListener("input", sync);
    input.addEventListener("blur", sync);

    // Paste sebagai teks polos agar tidak menyelipkan style asing.
    input.addEventListener("paste", function (ev) {
      ev.preventDefault();
      var text = (ev.clipboardData || window.clipboardData).getData("text/plain");
      document.execCommand("insertText", false, text);
      sync();
    });

    root.querySelectorAll("[data-cmd]").forEach(function (btn) {
      btn.addEventListener("click", function () {
        input.focus();
        exec(btn.getAttribute("data-cmd"));
        sync();
      });
    });

    root.querySelectorAll("[data-block]").forEach(function (btn) {
      btn.addEventListener("click", function () {
        input.focus();
        exec("formatBlock", "<" + btn.getAttribute("data-block") + ">");
        sync();
      });
    });

    root.querySelectorAll("[data-align]").forEach(function (btn) {
      btn.addEventListener("click", function () {
        input.focus();
        var dir = btn.getAttribute("data-align");
        var map = { left: "justifyLeft", center: "justifyCenter", right: "justifyRight" };
        exec(map[dir] || "justifyLeft");
        sync();
      });
    });

    // Minta input lewat dialog kustom; seleksi editor disimpan agar sisipan tetap di posisi kursor.
    function ask(label, insert) {
      var sel = window.getSelection();
      var range = sel.rangeCount && input.contains(sel.anchorNode) ? sel.getRangeAt(0).cloneRange() : null;
      NalarUI.prompt(label, "", { okText: "Sisipkan" }).then(function (v) {
        if (!v) return;
        input.focus();
        if (range) { var s = window.getSelection(); s.removeAllRanges(); s.addRange(range); }
        insert(v);
        sync();
      });
    }

    var mathBtn = root.querySelector("[data-math]");
    if (mathBtn) {
      mathBtn.addEventListener("click", function () {
        ask("Rumus LaTeX (contoh: \\frac{a}{b} atau x^2):", function (tex) {
          document.execCommand("insertText", false, "$" + tex + "$");
        });
      });
    }

    var imgBtn = root.querySelector("[data-image]");
    if (imgBtn) {
      imgBtn.addEventListener("click", function () {
        var sel = window.getSelection();
        var range = sel.rangeCount && input.contains(sel.anchorNode) ? sel.getRangeAt(0).cloneRange() : null;
        pickMedia({ kind: "image", base: root.getAttribute("data-media-url") || ADM + "/media" }).then(function (m) {
          if (!m) return;
          input.focus();
          if (range) { var s = window.getSelection(); s.removeAllRanges(); s.addRange(range); }
          else { var r = document.createRange(); r.selectNodeContents(input); r.collapse(false); var s2 = window.getSelection(); s2.removeAllRanges(); s2.addRange(r); }
          document.execCommand("insertHTML", false, '<img src="' + m.url + '" alt="" data-media-id="' + m.id + '">');
          sync();
        });
      });
    }

    var previewBtn = root.querySelector("[data-toggle-preview]");
    if (previewBtn) {
      previewBtn.addEventListener("click", function () {
        var showing = !preview.classList.contains("hidden");
        if (showing) {
          preview.classList.add("hidden");
          input.classList.remove("hidden");
          previewBtn.classList.remove("rte-btn-active");
          return;
        }
        sync();
        preview.innerHTML = input.innerHTML;
        renderMath(preview);
        preview.classList.remove("hidden");
        input.classList.add("hidden");
        previewBtn.classList.add("rte-btn-active");
      });
    }

    sync();
  }

  // Daftar baris dinamis (opsi, pasangan, item, dst.): tambah/hapus baris lalu
  // nomori ulang nama field (prefix_i) dan *_count agar cocok dengan server.
  function own(el, sel, row) {
    return Array.prototype.filter.call(el.querySelectorAll(sel), function (n) {
      return n.closest(row ? "[data-repeat-row]" : "[data-repeat]") === el;
    });
  }
  function repeatRows(rep) {
    var list = own(rep, "[data-repeat-list]")[0];
    if (!list) return [];
    return Array.prototype.filter.call(list.children, function (n) { return n.hasAttribute("data-repeat-row"); });
  }
  function repeatLevel(rep) {
    var lvl = 0, p = rep.parentElement;
    while (p) { if (p.hasAttribute && p.hasAttribute("data-repeat-row")) lvl++; p = p.parentElement; }
    return lvl;
  }
  function setIndex(name, level, k) {
    var n = 0;
    return name.replace(/_(\d+)/g, function (m) { return n++ === level ? "_" + k : m; });
  }
  function letter(i) { return i < 26 ? String.fromCharCode(65 + i) : "O" + (i + 1); }

  function renumberRepeat(rep) {
    var lvl = repeatLevel(rep);
    var min = parseInt(rep.getAttribute("data-repeat-min") || "0", 10);
    var alpha = rep.getAttribute("data-repeat-label") === "alpha";
    var rows = repeatRows(rep);
    rows.forEach(function (row, k) {
      row.querySelectorAll("[name]").forEach(function (f) { f.name = setIndex(f.name, lvl, k); });
      row.querySelectorAll("template").forEach(function (t) {
        t.content.querySelectorAll("[name]").forEach(function (f) { f.name = setIndex(f.name, lvl, k); });
      });
      var lab = own(row, "[data-repeat-text]", true)[0];
      if (lab) lab.textContent = alpha ? letter(k) : String(k + 1);
      own(row, "[data-repeat-key]", true).forEach(function (f) { f.value = letter(k); });
      own(row, "[data-repeat-index]", true).forEach(function (f) { f.value = String(k); });
      own(row, "[data-repeat-remove]", true).forEach(function (b) { b.disabled = rows.length <= min; });
    });
    var cnt = own(rep, "[data-repeat-count]")[0];
    if (cnt) cnt.value = rows.length;
  }

  // Bentuk sel sama dengan questionMatrixRow di questions.templ.
  function matrixCell(check) {
    var inp = document.createElement("input");
    if (!check) {
      inp.type = "text"; inp.className = "field w-full";
      return inp;
    }
    inp.type = "checkbox"; inp.className = "chk"; inp.value = "1";
    var lab = document.createElement("label");
    lab.className = "flex items-center gap-2.5";
    lab.appendChild(inp);
    lab.appendChild(document.createElement("span"));
    return lab;
  }

  function syncMatrix(mx) {
    var cols = mx.querySelector("[data-matrix-cols]");
    var n = cols ? repeatRows(cols).length : 0;
    var check = mx.hasAttribute("data-matrix-check");
    mx.querySelectorAll("[data-matrix-cells]").forEach(function (box) {
      var row = box.closest("[data-repeat-row]");
      var label = row && row.querySelector("[data-rte-value]");
      var m = label ? /_(\d+)$/.exec(label.name) : null;
      var ri = m ? m[1] : "0";
      while (box.children.length > n) box.removeChild(box.lastElementChild);
      while (box.children.length < n) {
        box.appendChild(matrixCell(check));
      }
      Array.prototype.forEach.call(box.children, function (cell, j) {
        var inp = check ? cell.querySelector("input") : cell;
        inp.name = "row_cell_" + ri + "_" + j;
        if (check) {
          cell.querySelector("span").textContent = "Kolom " + (j + 1);
        } else {
          inp.placeholder = "Kolom " + (j + 1);
          inp.setAttribute("aria-label", "Kolom " + (j + 1));
        }
      });
    });
  }

  function renumberAll(root) {
    root.querySelectorAll("[data-repeat]").forEach(renumberRepeat);
    root.querySelectorAll("[data-matrix]").forEach(syncMatrix);
  }

  function initRow(row) {
    row.querySelectorAll("[data-rte]").forEach(initEditor);
    row.querySelectorAll("[data-media-field]").forEach(initMediaField);
  }

  document.addEventListener("click", function (e) {
    var add = e.target.closest && e.target.closest("[data-repeat-add]");
    if (add) {
      var rep = add.closest("[data-repeat]");
      var tpl = own(rep, "template[data-repeat-tpl]")[0];
      var list = own(rep, "[data-repeat-list]")[0];
      if (!tpl || !list) return;
      var frag = tpl.content.cloneNode(true);
      var row = frag.querySelector("[data-repeat-row]");
      list.appendChild(frag);
      var form = rep.closest("form") || document;
      renumberAll(form);
      initRow(row);
      var first = row.querySelector("[data-rte-input], input[type=text]");
      if (first) first.focus();
      return;
    }
    var rm = e.target.closest && e.target.closest("[data-repeat-remove]");
    if (rm && !rm.disabled) {
      var r = rm.closest("[data-repeat-row]");
      var f = r.closest("form") || document;
      var cols = r.closest("[data-matrix-cols]");
      if (cols) {
        var ci = repeatRows(cols).indexOf(r);
        cols.closest("[data-matrix]").querySelectorAll("[data-matrix-cells]").forEach(function (box) {
          if (box.children[ci]) box.removeChild(box.children[ci]);
        });
      }
      r.remove();
      renumberAll(f);
    }
  });

  function init(root) {
    root.querySelectorAll("[data-rte]").forEach(initEditor);
    root.querySelectorAll("[data-media-field]").forEach(initMediaField);
    root.querySelectorAll("[data-rte-view]").forEach(renderMath);
    renumberAll(root);
  }
  function boot() { init(document); }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", boot);
  } else {
    boot();
  }

  window.NalarEditor = { init: init, renderMath: renderMath, pickMedia: pickMedia, renumber: renumberAll };
})();
