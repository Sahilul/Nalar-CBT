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
      ov.style.alignItems = "center";
      var card = el("div", "card modal-card p-5");
      card.style.maxWidth = "40rem";
      card.style.width = "100%";
      card.setAttribute("role", "dialog");
      card.setAttribute("aria-modal", "true");
      card.appendChild(el("p", "text-sm font-semibold text-slate-900", "Sisipkan " + label));

      var tabs = el("div", "mt-3 flex gap-1 border-b border-slate-200");
      var tUp = el("button", "rte-tab rte-tab-active", "Unggah dari komputer");
      var tLib = el("button", "rte-tab", "Pustaka media");
      tUp.type = tLib.type = "button";
      tabs.appendChild(tUp); tabs.appendChild(tLib);
      card.appendChild(tabs);

      var paneUp = el("div", "mt-4");
      var drop = el("label", "media-drop");
      var file = el("input");
      file.type = "file";
      file.accept = kind + "/*";
      file.className = "sr-only";
      file.setAttribute("data-media-file", "");
      drop.appendChild(file);
      drop.appendChild(el("span", "text-sm font-medium text-slate-700", "Klik untuk memilih " + label + " atau seret ke sini"));
      drop.appendChild(el("span", "text-xs text-slate-500", kind === "audio" ? "MP3, WAV, OGG, M4A" : "JPG, PNG, GIF, WEBP"));
      paneUp.appendChild(drop);
      var status = el("p", "mt-2 hidden text-xs");
      paneUp.appendChild(status);
      card.appendChild(paneUp);

      var paneLib = el("div", "mt-4 hidden");
      var q = el("input", "field w-full");
      q.type = "search";
      q.placeholder = "Cari nama berkas...";
      paneLib.appendChild(q);
      var grid = el("div", "media-pick-grid mt-3 max-h-80 overflow-auto");
      paneLib.appendChild(grid);
      card.appendChild(paneLib);

      var row = el("div", "mt-5 flex justify-end");
      var close = el("button", "btn btn-secondary btn-sm", "Batal");
      close.type = "button";
      row.appendChild(close);
      card.appendChild(row);
      ov.appendChild(card);
      document.body.appendChild(ov);

      function done(v) {
        document.removeEventListener("keydown", onKey, true);
        ov.remove();
        resolve(v || null);
      }
      function onKey(e) { if (e.key === "Escape") { e.preventDefault(); done(null); } }
      document.addEventListener("keydown", onKey, true);
      close.addEventListener("click", function () { done(null); });
      ov.addEventListener("click", function (e) { if (e.target === ov) done(null); });

      function show(which) {
        var up = which === "up";
        paneUp.classList.toggle("hidden", !up);
        paneLib.classList.toggle("hidden", up);
        tUp.classList.toggle("rte-tab-active", up);
        tLib.classList.toggle("rte-tab-active", !up);
        if (!up && !grid._loaded) load();
      }
      tUp.addEventListener("click", function () { show("up"); });
      tLib.addEventListener("click", function () { show("lib"); });

      function setStatus(msg, err) {
        status.textContent = msg;
        status.className = "mt-2 text-xs " + (err ? "text-red-600" : "text-slate-600");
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

      var timer;
      function load() {
        grid._loaded = true;
        grid.innerHTML = "";
        grid.appendChild(el("p", "text-xs text-slate-500", "Memuat..."));
        fetch(base + "/pick.json?kind=" + kind + "&q=" + encodeURIComponent(q.value), {
          credentials: "same-origin", headers: { Accept: "application/json" }
        }).then(function (r) { return r.json(); }).then(function (j) {
          grid.innerHTML = "";
          var items = (j && j.items) || [];
          if (!items.length) { grid.appendChild(el("p", "text-xs text-slate-500", "Belum ada " + label + ".")); return; }
          items.forEach(function (m) {
            var b = el("button", "media-pick-item");
            b.type = "button";
            b.title = m.name;
            if (m.kind === "image") { var im = el("img"); im.src = m.url; im.alt = ""; im.loading = "lazy"; b.appendChild(im); }
            else { b.appendChild(el("span", "font-semibold text-slate-700", "Audio")); }
            b.appendChild(el("span", "", m.name));
            b.addEventListener("click", function () { done(m); });
            grid.appendChild(b);
          });
        }).catch(function () {
          grid.innerHTML = "";
          grid.appendChild(el("p", "text-xs text-red-600", "Gagal memuat media."));
        });
      }
      q.addEventListener("input", function () { clearTimeout(timer); timer = setTimeout(load, 300); });
      tUp.focus();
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
        prev.appendChild(el("span", "text-xs text-slate-400", "Belum ada " + (kind === "audio" ? "audio" : "gambar")));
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
    if (!input || !hidden) return;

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
    lab.className = "flex items-center gap-2.5 text-sm font-semibold text-slate-700";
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

  function boot() {
    document.querySelectorAll("[data-rte]").forEach(initEditor);
    document.querySelectorAll("[data-media-field]").forEach(initMediaField);
    document.querySelectorAll("[data-rte-view]").forEach(renderMath);
    renumberAll(document);
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", boot);
  } else {
    boot();
  }

  window.NalarEditor = { renderMath: renderMath, pickMedia: pickMedia, renumber: renumberAll };
})();
