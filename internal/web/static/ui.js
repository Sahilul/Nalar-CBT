// ui.js: dropdown kustom pengganti <select> bawaan browser.
// Select asli tetap ada (tersembunyi) agar submit form dan event change tetap jalan.
(function () {
  "use strict";

  var openDD = null;
  var chevron = '<svg class="dd-chev" viewBox="0 0 20 20" fill="currentColor" aria-hidden="true"><path fill-rule="evenodd" d="M5.23 7.21a.75.75 0 0 1 1.06.02L10 11.17l3.71-3.94a.75.75 0 1 1 1.08 1.04l-4.25 4.5a.75.75 0 0 1-1.08 0l-4.25-4.5a.75.75 0 0 1 .02-1.06Z" clip-rule="evenodd"/></svg>';
  var check = '<svg class="dd-check" viewBox="0 0 20 20" fill="currentColor" aria-hidden="true"><path fill-rule="evenodd" d="M16.7 5.3a1 1 0 0 1 0 1.4l-8 8a1 1 0 0 1-1.4 0l-4-4a1 1 0 1 1 1.4-1.4L8 12.6l7.3-7.3a1 1 0 0 1 1.4 0Z" clip-rule="evenodd"/></svg>';

  function closeOpen() {
    if (!openDD) return;
    openDD.wrap.classList.remove("dd-open");
    openDD.btn.setAttribute("aria-expanded", "false");
    openDD = null;
  }

  function labelOf(sel) {
    if (sel.multiple) {
      return Array.prototype.filter.call(sel.options, function (o) { return o.selected; })
        .map(function (o) { return o.text; }).join(", ");
    }
    var o = sel.options[sel.selectedIndex];
    return o ? o.text : "";
  }

  function enhance(sel) {
    if (sel.dataset.ddReady || sel.dataset.native !== undefined) return;
    sel.dataset.ddReady = "1";

    // Kelas field* ke tombol; kelas tata letak (w-, mt-, col-span) ke pembungkus.
    var cls = (sel.className || "").split(/\s+/).filter(Boolean);
    var fieldCls = cls.filter(function (c) { return c.indexOf("field") === 0; });
    var layoutCls = cls.filter(function (c) { return c.indexOf("field") !== 0; });
    var wrap = document.createElement("div");
    wrap.className = "dd " + layoutCls.join(" ");
    var btn = document.createElement("button");
    btn.type = "button";
    btn.className = "dd-btn " + (fieldCls.length ? fieldCls.join(" ") : "field");
    btn.setAttribute("aria-haspopup", "listbox");
    btn.setAttribute("aria-expanded", "false");
    if (sel.id) btn.id = sel.id + "-dd";
    var lbl = document.createElement("span");
    lbl.className = "dd-label";
    btn.appendChild(lbl);
    btn.insertAdjacentHTML("beforeend", chevron);

    var pop = document.createElement("div");
    pop.className = "dd-pop";
    pop.setAttribute("role", "listbox");
    var search = document.createElement("input");
    search.type = "text";
    search.className = "dd-search";
    search.placeholder = "Cari...";
    search.autocomplete = "off";
    var list = document.createElement("div");
    list.className = "dd-list";
    pop.appendChild(search);
    pop.appendChild(list);

    sel.parentNode.insertBefore(wrap, sel);
    wrap.appendChild(sel);
    wrap.appendChild(btn);
    wrap.appendChild(pop);
    sel.classList.add("dd-native");
    sel.tabIndex = -1;
    sel.setAttribute("aria-hidden", "true");

    var dd = { wrap: wrap, btn: btn, sel: sel, active: -1 };
    sel._ddBtn = btn;

    // Pilih banyak: semua pilihan tampil sebagai chip yang membungkus ke
    // baris berikutnya, bukan "N dipilih".
    function syncLabel() {
      var t = labelOf(sel);
      if (sel.multiple && t) {
        lbl.textContent = "";
        lbl.classList.add("dd-chips");
        Array.prototype.forEach.call(sel.options, function (o) {
          if (!o.selected) return;
          var c = document.createElement("span");
          c.className = "dd-chip";
          c.textContent = o.text;
          lbl.appendChild(c);
        });
      } else {
        lbl.classList.remove("dd-chips");
        lbl.textContent = t || "Pilih...";
      }
      lbl.classList.toggle("dd-ph", !t || (sel.value === "" && !sel.multiple));
      btn.disabled = sel.disabled;
    }

    function items() { return Array.prototype.slice.call(list.querySelectorAll(".dd-opt:not(.dd-hide)")); }

    function setActive(i) {
      var its = items();
      its.forEach(function (el) { el.classList.remove("dd-active"); });
      if (!its.length) { dd.active = -1; return; }
      dd.active = Math.max(0, Math.min(i, its.length - 1));
      its[dd.active].classList.add("dd-active");
      its[dd.active].scrollIntoView({ block: "nearest" });
    }

    function build() {
      list.innerHTML = "";
      var n = 0;
      Array.prototype.forEach.call(sel.children, function (node) {
        if (node.tagName === "OPTGROUP") {
          var g = document.createElement("div");
          g.className = "dd-group";
          g.textContent = node.label;
          list.appendChild(g);
          Array.prototype.forEach.call(node.children, addOpt);
        } else if (node.tagName === "OPTION") {
          addOpt(node);
        }
      });
      function addOpt(o) {
        if (o.hidden) return;
        n++;
        var el = document.createElement("div");
        el.className = "dd-opt" + (o.selected ? " dd-sel" : "") + (o.disabled ? " dd-dis" : "");
        el.setAttribute("role", "option");
        el.setAttribute("aria-selected", o.selected ? "true" : "false");
        el.dataset.value = o.value;
        var s = document.createElement("span");
        s.textContent = o.text;
        el.appendChild(s);
        el.insertAdjacentHTML("beforeend", check);
        el._opt = o;
        list.appendChild(el);
      }
      search.style.display = n > 8 ? "" : "none";
      syncLabel();
    }

    function choose(el) {
      var o = el._opt;
      if (!o || o.disabled) return;
      if (sel.multiple) {
        o.selected = !o.selected;
        el.classList.toggle("dd-sel", o.selected);
      } else {
        sel.value = o.value;
        closeOpen();
        btn.focus();
      }
      syncLabel();
      sel.dispatchEvent(new Event("input", { bubbles: true }));
      sel.dispatchEvent(new Event("change", { bubbles: true }));
      if (!sel.multiple) build();
    }

    function open() {
      if (sel.disabled) return;
      if (openDD && openDD !== dd) closeOpen();
      build();
      search.value = "";
      filter("");
      wrap.classList.add("dd-open");
      btn.setAttribute("aria-expanded", "true");
      var r = btn.getBoundingClientRect();
      wrap.classList.toggle("dd-up", window.innerHeight - r.bottom < 260 && r.top > 260);
      // Geser ke kiri bila daftar melewati tepi kanan layar.
      pop.style.left = "";
      var over = pop.getBoundingClientRect().right - document.documentElement.clientWidth + 8;
      if (over > 0) pop.style.left = -over + "px";
      openDD = dd;
      var its = items();
      var si = its.findIndex(function (el) { return el.classList.contains("dd-sel"); });
      setActive(si < 0 ? 0 : si);
      if (search.style.display !== "none") search.focus();
    }

    function filter(q) {
      q = q.toLowerCase();
      list.querySelectorAll(".dd-opt").forEach(function (el) {
        el.classList.toggle("dd-hide", q !== "" && el.textContent.toLowerCase().indexOf(q) < 0);
      });
      setActive(0);
    }

    btn.addEventListener("click", function () {
      if (wrap.classList.contains("dd-open")) closeOpen(); else open();
    });
    list.addEventListener("mousedown", function (e) { e.preventDefault(); });
    list.addEventListener("click", function (e) {
      var el = e.target.closest(".dd-opt");
      if (el) choose(el);
    });
    search.addEventListener("input", function () { filter(search.value); });

    function onKey(e) {
      var isOpen = wrap.classList.contains("dd-open");
      if (!isOpen && (e.key === "ArrowDown" || e.key === "ArrowUp" || e.key === "Enter" || e.key === " ") && e.target === btn) {
        e.preventDefault();
        open();
        return;
      }
      if (!isOpen) return;
      if (e.key === "ArrowDown") { e.preventDefault(); setActive(dd.active + 1); }
      else if (e.key === "ArrowUp") { e.preventDefault(); setActive(dd.active - 1); }
      else if (e.key === "Enter") { e.preventDefault(); var its = items(); if (its[dd.active]) choose(its[dd.active]); }
      else if (e.key === "Escape") { e.preventDefault(); closeOpen(); btn.focus(); }
      else if (e.key === "Tab") { closeOpen(); }
    }
    btn.addEventListener("keydown", onKey);
    search.addEventListener("keydown", onKey);

    sel.addEventListener("change", syncLabel);
    new MutationObserver(build).observe(sel, { childList: true, subtree: true, attributes: true, attributeFilter: ["disabled"] });
    var form = sel.form;
    if (form) form.addEventListener("reset", function () { setTimeout(build, 0); });
    sel._ddRefresh = build;
    build();
  }

  function scan(root) {
    if (root.tagName === "SELECT") { enhance(root); return; }
    if (root.querySelectorAll) {
      root.querySelectorAll("select").forEach(enhance);
      root.querySelectorAll("input[data-reveal]").forEach(reveal);
      root.querySelectorAll("[data-ai-summary]").forEach(aiSummary);
    }
  }

  // Ringkasan Koreksi AI di form jadwal: jumlah soal Uraian dan Setuju/Tidak
  // di bank terpilih dan berapa yang tetap dikoreksi guru.
  function aiSummary(el) {
    if (el._aiSum) return;
    el._aiSum = true;
    var sel = el.closest("form") && el.closest("form").querySelector("select[name=bank_id]");
    if (!sel) return;
    var idle = el.textContent;
    var seq = 0;
    function load() {
      var my = ++seq;
      if (!sel.value) { el.textContent = idle; return; }
      fetch(el.getAttribute("data-ai-summary") + "?bank_id=" + encodeURIComponent(sel.value), { credentials: "same-origin" })
        .then(function (r) { return r.json(); })
        .then(function (j) {
          if (my !== seq || !j || !j.ok) return;
          var s = j.summary || {};
          if (!s.manual) { el.textContent = "Bank ini tidak punya soal Uraian atau Setuju/Tidak."; return; }
          var t = s.manual + " soal Uraian atau Setuju/Tidak.";
          t += s.without_guide > 0
            ? " " + s.without_guide + " di antaranya belum punya jawaban rujukan atau pedoman penilaian, jadi tetap dikoreksi guru."
            : " Semuanya punya jawaban rujukan atau pedoman penilaian.";
          if (s.with_image > 0 && !j.vision) t += " " + s.with_image + " soal bergambar tetap dikoreksi guru karena model diatur tidak membaca gambar.";
          el.textContent = t;
        })
        .catch(function () {});
    }
    sel.addEventListener("change", load);
    load();
  }

  // Isian bersyarat: centang data-reveal="id" menampilkan wadah id. Isian di
  // wadah yang tersembunyi dinonaktifkan supaya required tidak menahan submit
  // dan nilainya tidak ikut terkirim.
  function reveal(chk) {
    var box = document.getElementById(chk.getAttribute("data-reveal"));
    if (!box) return;
    box.hidden = !chk.checked;
    chk.setAttribute("aria-expanded", chk.checked ? "true" : "false");
    box.querySelectorAll("input, select, textarea").forEach(function (el) { el.disabled = !chk.checked; });
  }
  document.addEventListener("change", function (e) {
    if (e.target.matches && e.target.matches("input[data-reveal]")) reveal(e.target);
  });

  // Isian rahasia (SecretField): Ganti membuka isian kosong (action=set),
  // Hapus menandai nilai untuk dihapus (action=clear), Batal kembali ke nilai
  // tersimpan (action=keep). Nilai tersimpan tidak pernah ada di halaman;
  // data-secret-has menandai ada nilai tersimpan.
  function secretMode(box, mode) {
    var has = box.hasAttribute("data-secret-has");
    var act = box.querySelector("[data-secret-action]"), input = box.querySelector("[data-secret-input]");
    var saved = box.querySelector("[data-secret-saved]"), edit = box.querySelector("[data-secret-edit]");
    var cleared = box.querySelector("[data-secret-cleared]"), undo = edit.querySelector("[data-secret-undo]");
    act.value = mode;
    saved.hidden = !(has && mode === "keep");
    edit.hidden = has ? mode !== "set" : mode === "clear";
    cleared.hidden = mode !== "clear";
    input.disabled = edit.hidden;
    if (undo) undo.hidden = !has;
    if (mode !== "set") input.value = "";
    if (mode === "set") input.focus();
  }
  // secretReset menyetel ulang isian rahasia setelah disimpan.
  function secretReset(box, has) {
    if (has) box.setAttribute("data-secret-has", "");
    else box.removeAttribute("data-secret-has");
    secretMode(box, "keep");
  }
  document.addEventListener("click", function (e) {
    var b = e.target.closest && e.target.closest("[data-secret-change],[data-secret-clear],[data-secret-undo]");
    if (!b) return;
    var box = b.closest("[data-secret]");
    if (!box) return;
    secretMode(box, b.hasAttribute("data-secret-change") ? "set" : b.hasAttribute("data-secret-clear") ? "clear" : "keep");
  });
  // Isian rahasia tanpa nilai tersimpan langsung terbuka: yang diketik dikirim.
  document.addEventListener("input", function (e) {
    var input = e.target.closest && e.target.closest("[data-secret-input]");
    var box = input && input.closest("[data-secret]");
    if (box && !box.hasAttribute("data-secret-has")) {
      box.querySelector("[data-secret-action]").value = input.value ? "set" : "keep";
    }
  });

  // Klik di dalam <label> diteruskan browser ke select asli dan membuka menu
  // bawaannya. Ditahan di sini; klik tulisan label memfokus dropdown kustom.
  // Fase capture: memilih opsi membangun ulang daftar sehingga targetnya lepas.
  document.addEventListener("click", function (e) {
    var l = e.target.closest && e.target.closest("label");
    var btn = l && l.control && l.control._ddBtn;
    if (!btn || e.target.closest("a, button, input, select, textarea")) return;
    e.preventDefault();
    if (!btn.parentNode.contains(e.target)) btn.focus();
  }, true);
  // composedPath: chip yang diklik sudah diganti saat daftar dibuka.
  document.addEventListener("click", function (e) {
    if (openDD && e.composedPath().indexOf(openDD.wrap) < 0) closeOpen();
  });
  window.addEventListener("resize", closeOpen);

  // okLabel: tombol Ya memakai kata kerja pertanyaannya ("Hapus group X").
  function okLabel(q) {
    var t = q.replace(/\?.*$/, "");
    return t.length <= 24 ? t : t.split(" ")[0];
  }
  // fillSel mengisi {n} dan {nama} di pertanyaan dengan baris yang tercentang.
  function fillSel(q, f) {
    if (q.indexOf("{n}") < 0) return q;
    var c = Array.prototype.slice.call(f ? f.elements : []).filter(function (x) { return x.name === "ids" && x.checked; });
    var names = c.map(function (x) { return (x.getAttribute("aria-label") || "").replace(/^Pilih /, ""); }).filter(Boolean);
    var more = names.length - 5, list = names.slice(0, 5).join(", ") + (more > 0 ? ", dan " + more + " lainnya" : "");
    return q.replace("{n}", c.length).replace("{nama}", list ? list + "." : "").replace(/ {2,}/g, " ").trim();
  }

  // Dialog pengganti confirm()/prompt() bawaan browser. Mengembalikan Promise.
  function dialog(opts) {
    return new Promise(function (resolve) {
      var ov = document.createElement("div");
      ov.className = "modal";
      ov.style.alignItems = "center";
      // Pertanyaan ("Hapus group X? ...") menjadi judul, sisanya isi dialog.
      var cut = opts.message.indexOf("? "), title = cut > 0 ? opts.message.slice(0, cut + 1) : "", text = cut > 0 ? opts.message.slice(cut + 2) : opts.message;
      if (!title && text.length <= 60) { title = text; text = ""; }
      var card = document.createElement("div");
      card.className = "imp card";
      card.setAttribute("role", opts.danger ? "alertdialog" : "dialog");
      card.setAttribute("aria-modal", "true");
      card.setAttribute("aria-label", title || text);
      var h = document.createElement("div");
      h.className = "imp-head";
      var h2 = document.createElement("h2");
      h2.className = "imp-title";
      h2.textContent = title || "Pemberitahuan";
      h.appendChild(h2);
      card.appendChild(h);
      var body = document.createElement("div");
      body.className = "imp-body";
      card.appendChild(body);
      if (text) {
        var p = document.createElement("p");
        p.className = "whitespace-pre-line";
        p.textContent = text;
        body.appendChild(p);
      }
      if (opts.detail) {
        var d = document.createElement("div");
        d.className = "gm-scroll mt-3 max-h-60! p-3 whitespace-pre-line";
        d.textContent = opts.detail;
        body.appendChild(d);
      }
      var input = null;
      if (opts.prompt) {
        input = document.createElement("input");
        input.className = "field w-full" + (text ? " mt-3" : "");
        input.type = opts.type || "text";
        input.value = opts.value == null ? "" : opts.value;
        input.setAttribute("aria-label", title || text);
        body.appendChild(input);
      }
      var row = document.createElement("div");
      row.className = "imp-actions";
      var no = document.createElement("button");
      no.type = "button";
      no.className = "btn";
      no.textContent = opts.cancelText || "Batal";
      var yes = document.createElement("button");
      yes.type = "button";
      yes.className = "btn " + (opts.danger ? "btn-danger" : "btn-primary");
      yes.textContent = opts.okText || okLabel(title || text);
      if (!opts.alert) row.appendChild(no);
      row.appendChild(yes);
      body.appendChild(row);
      ov.appendChild(card);
      var opener = document.activeElement;
      document.body.appendChild(ov);
      function done(v) {
        document.removeEventListener("keydown", onKey, true);
        ov.remove();
        // Fokus kembali ke elemen pembuka dialog.
        if (opener && opener.focus && document.contains(opener)) opener.focus();
        resolve(v);
      }
      function ok() { done(opts.prompt ? input.value : true); }
      function cancel() { done(opts.prompt ? null : false); }
      // Enter hanya menjalankan aksi bila fokus di tombol Ya (atau kotak
      // isian prompt); Enter di Batal membatalkan. Tab berputar di dalam dialog.
      function onKey(e) {
        var a = document.activeElement;
        if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); cancel(); }
        else if (e.key === "Enter") {
          e.preventDefault();
          e.stopPropagation();
          if (a === yes || (input && a === input)) ok();
          else if (a === no) cancel();
        } else if (e.key === "Tab") {
          var f = Array.prototype.slice.call(card.querySelectorAll("input,button"));
          var i = f.indexOf(a);
          e.preventDefault();
          if (e.shiftKey) f[i <= 0 ? f.length - 1 : i - 1].focus();
          else f[i < 0 || i === f.length - 1 ? 0 : i + 1].focus();
        }
      }
      document.addEventListener("keydown", onKey, true);
      yes.addEventListener("click", ok);
      no.addEventListener("click", cancel);
      ov.addEventListener("click", function (e) { if (e.target === ov) cancel(); });
      (input || yes).focus();
      if (input) input.select();
    });
  }

  window.NalarUI = {
    enhance: scan,
    refresh: function (sel) { if (sel && sel._ddRefresh) sel._ddRefresh(); },
    renderPager: renderPager,
    pagerBarHTML: pagerBarHTML,
    drawPager: drawPager,
    clientRows: rowFilter,
    confirm: function (message, o) { o = o || {}; o.message = message; return dialog(o); },
    alert: function (message, o) { o = o || {}; o.message = message; o.alert = true; o.okText = o.okText || "Tutup"; return dialog(o); },
    prompt: function (message, value, o) { o = o || {}; o.message = message; o.prompt = true; o.value = value; o.okText = o.okText || "Simpan"; return dialog(o); },
    secretReset: secretReset,
    // closePopup menutup popup umum ([data-modal]) yang memuat el.
    closePopup: function (el) { var m = el.closest(".modal[data-modal]"); if (m) closeModal(m); }
  };

  // Form dengan data-confirm meminta konfirmasi lewat dialog kustom.
  document.addEventListener("submit", function (e) {
    var f = e.target;
    if (!f.matches || !f.matches("form[data-confirm]") || f._confirmed) return;
    e.preventDefault();
    var q = f.getAttribute("data-confirm");
    window.NalarUI.confirm(q, { danger: true, okText: f.getAttribute("data-confirm-ok") }).then(function (ok) {
      if (!ok) return;
      f._confirmed = true;
      if (f.requestSubmit) f.requestSubmit(); else f.submit();
    });
  }, true);

  // Item menu yang mengirim baris terpilih (data-need-selection, DataTable
  // Menus) tidak dikirim selama belum ada baris dipilih. Didaftarkan sebelum
  // handler data-confirm supaya dialog konfirmasi tidak muncul lebih dulu.
  document.addEventListener("click", function (e) {
    var b = e.target.closest && e.target.closest("[data-need-selection]");
    if (!b || !b.form) return;
    if (b.form.querySelector("input[name=ids]:checked")) return;
    e.preventDefault();
    e.stopImmediatePropagation();
    var menu = b.closest("details[data-menu]");
    if (menu) menu.open = false;
    window.NalarUI.alert("Belum ada baris yang dipilih. Centang baris di tabel dulu.");
  }, true);

  // Tombol submit dengan data-confirm (mis. aksi massal berbahaya) meminta konfirmasi; formaction tombol tetap dipakai.
  document.addEventListener("click", function (e) {
    var b = e.target.closest && e.target.closest("button[data-confirm]");
    if (!b || b._confirmed) return;
    // data-confirm-ok mengganti teks tombol Ya; data-confirm-plain memakai
    // tombol biasa untuk aksi yang tidak menghapus.
    var o = { danger: !b.hasAttribute("data-confirm-plain"), okText: b.getAttribute("data-confirm-ok") };
    // Tombol contoh (Acuan UI) tanpa form: cukup tampilkan dialognya.
    if (b.type !== "submit") {
      window.NalarUI.confirm(b.getAttribute("data-confirm"), o);
      return;
    }
    var f = b.form;
    if (!f) return;
    e.preventDefault();
    window.NalarUI.confirm(fillSel(b.getAttribute("data-confirm"), f), o).then(function (ok) {
      if (!ok) return;
      if (f.requestSubmit) f.requestSubmit(b); else { b._confirmed = true; b.click(); }
    });
  }, true);

  // Paginasi bersama untuk pages.js dan tabel klien di bawah. renderPager meniru
  // pagerSized (Acuan UI > Paginasi): nomor halaman dengan panah dan elipsis
  // (pageWindow di components.templ), plus pilihan baris [data-role=per] di
  // footer [data-pager-bar] yang sama. Keduanya tampil selama ada data.
  var CHEV = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" class="size-4%s"><path d="M9 6l6 6-6 6"/></svg>';
  function pageWindow(cur, n) {
    var out = [], p;
    if (n <= 7) { for (p = 1; p <= n; p++) out.push(p); return out; }
    out.push(1);
    var lo = cur - 1, hi = cur + 1;
    if (lo < 2) { lo = 2; hi = 4; }
    if (hi > n - 1) { lo = n - 3; hi = n - 1; }
    if (lo > 2) out.push(0);
    for (p = lo; p <= hi; p++) out.push(p);
    if (hi < n - 1) out.push(0);
    out.push(n);
    return out;
  }
  function renderPager(el, page, total, perPage, onPage, onPer) {
    if (!el) return;
    var bar = el.closest("[data-pager-bar]");
    var wrap = bar && bar.querySelector("[data-role=per-wrap]"), sel = bar && bar.querySelector("[data-role=per]");
    if (wrap) wrap.hidden = !onPer || total <= 0;
    if (sel && onPer) {
      sel.value = perPage >= 5000 ? "all" : String(perPage);
      if (window.NalarUI) window.NalarUI.refresh(sel);
      sel.onchange = function () { onPer(sel.value); };
    }
    var pages = Math.max(1, Math.ceil(total / perPage));
    if (total <= 0) { el.innerHTML = ""; return; }
    var html = page > 1 ? '<button type="button" class="pg" data-page-no="' + (page - 1) + '" aria-label="Sebelumnya">' + CHEV.replace("%s", " rotate-180") + "</button>" : "";
    pageWindow(page, pages).forEach(function (p) {
      html += p === 0 ? '<span class="px-1 text-slate-400">...</span>'
        : '<button type="button" class="pg' + (p === page ? " pg-on" : "") + '" data-page-no="' + p + '"' + (p === page ? ' aria-current="page"' : "") + ">" + p + "</button>";
    });
    if (page < pages) html += '<button type="button" class="pg" data-page-no="' + (page + 1) + '" aria-label="Berikutnya">' + CHEV.replace("%s", "") + "</button>";
    el.innerHTML = html;
    el.onclick = function (e) {
      var b = e.target.closest("[data-page-no]");
      if (b) onPage(Number(b.getAttribute("data-page-no")));
    };
  }
  function pagerInfo(page, perPage, shown, total) {
    if (!total) return "";
    var from = (page - 1) * perPage + 1;
    return "Menampilkan " + from + " sampai " + (from + shown - 1) + " dari " + total;
  }

  // pagerBarHTML: footer yang sama dengan pagerBar (ops.templ) untuk isi yang
  // dirakit di JS. perPage false = tanpa pilihan jumlah baris.
  function pagerBarHTML(perPage) {
    return '<div class="pager" data-pager-bar><span data-role="info" aria-live="polite"></span>' +
      '<div class="flex flex-wrap items-center gap-x-4 gap-y-2">' +
      (perPage === false ? "" : '<label class="flex items-center gap-2" data-role="per-wrap" hidden><span>Per halaman</span>' +
        '<select class="field field-sm w-24" aria-label="Baris per halaman" data-role="per"><option value="25">25</option><option value="50">50</option><option value="100">100</option><option value="all">Semua</option></select></label>') +
      '<nav class="flex flex-wrap items-center gap-1.5" data-role="pager" aria-label="Halaman"></nav></div></div>';
  }
  // drawPager mengisi info dan nomor halaman satu footer sekaligus.
  function drawPager(bar, page, total, perPage, shown, onPage, onPer) {
    bar.querySelector("[data-role=info]").textContent = pagerInfo(page, perPage, shown, total);
    renderPager(bar.querySelector("[data-role=pager]"), page, total, perPage, onPage, onPer);
  }

  // Daftar yang dimuat utuh ([data-client-rows]: Group, Anggota, Referensi, ruang
  // event): input[data-row-filter] menyaring [data-row] (baris tabel atau kartu),
  // lalu hasilnya dipotong per halaman di footer [data-pager-bar].
  // [data-row-empty] tampil bila pencarian tidak menemukan apa pun.
  function rowFilter(card) {
    if (!card) return;
    var st = card._cp || (card._cp = { page: 1, per: 25 });
    var inp = card.querySelector("[data-row-filter]");
    var q = inp ? inp.value.trim().toLowerCase() : "";
    var rows = Array.prototype.slice.call(card.querySelectorAll("[data-row]"));
    var hits = rows.filter(function (r) { return !q || r.textContent.toLowerCase().indexOf(q) >= 0; });
    var pages = Math.max(1, Math.ceil(hits.length / st.per));
    if (st.page > pages) st.page = pages;
    var start = (st.page - 1) * st.per, end = start + st.per;
    rows.forEach(function (r) { r.hidden = true; });
    hits.slice(start, end).forEach(function (r) { r.hidden = false; });
    // Centang di baris yang tersembunyi (saringan atau halaman lain) dilepas
    // supaya aksi massal hanya mengenai baris yang terlihat. Pengecualian:
    // data-client-rows="keep" (langkah cek nomor ujian) memakai semua halaman.
    var unchecked = 0;
    if (card.getAttribute("data-client-rows") !== "keep") rows.forEach(function (r) {
      if (!r.hidden) return;
      r.querySelectorAll("input[type=checkbox][name=ids]:checked").forEach(function (c) { c.checked = false; unchecked++; });
    });
    if (unchecked) syncSelection(card);
    var bar = card.querySelector("[data-pager-bar]");
    if (bar) {
      drawPager(bar, st.page, hits.length, st.per, Math.min(end, hits.length) - start,
        function (p) { st.page = p; rowFilter(card); },
        function (v) { st.per = v === "all" ? 5000 : Number(v); st.page = 1; rowFilter(card); });
    }
    var empty = card.querySelector("[data-row-empty]");
    if (empty) empty.hidden = !(rows.length && hits.length === 0);
  }
  document.querySelectorAll("[data-client-rows]").forEach(rowFilter);
  document.addEventListener("input", function (e) {
    var inp = e.target.closest && e.target.closest("[data-row-filter]");
    if (!inp) return;
    var card = inp.closest(".card");
    if (card && card._cp) card._cp.page = 1;
    rowFilter(card);
  });
  // Enter di kolom saring tidak boleh mengirim form pembungkus (mis. hapus terpilih).
  document.addEventListener("keydown", function (e) {
    if (e.key === "Enter" && e.target.matches && e.target.matches("[data-row-filter]")) e.preventDefault();
  });
  // Pilih banyak: [data-select-all] mencentang baris yang tampil; [data-selcount]
  // di kartu yang sama menghitung input[name=ids] yang tercentang.
  function syncSelection(card) {
    var n = card.querySelectorAll("input[type=checkbox][name=ids]:checked").length;
    card.querySelectorAll("[data-selcount]").forEach(function (el) { el.textContent = n; });
    card.querySelectorAll("[data-needs-selection]").forEach(function (b) { b.disabled = n === 0; });
    card.querySelectorAll("[data-select-all]").forEach(function (a) { if (!n) a.checked = false; });
    card.querySelectorAll("[data-bulk-bar]").forEach(function (b) { b.hidden = n === 0; });
  }
  document.addEventListener("click", function (e) {
    var b = e.target.closest && e.target.closest("[data-clear-selection]"), card = b && b.closest(".card");
    if (!card) return;
    card.querySelectorAll("input[type=checkbox][name=ids]:checked").forEach(function (c) { c.checked = false; });
    syncSelection(card);
    var all = card.querySelector("[data-select-all]");
    if (all) all.focus();
  });
  document.addEventListener("change", function (e) {
    var t = e.target;
    if (!t.matches || !t.matches("[data-select-all], input[type=checkbox][name=ids]")) return;
    // Langkah cek nomor ujian (members.js) menghitung centangnya sendiri.
    var card = t.closest("[data-gm-result], .card");
    if (!card) return;
    if (t.matches("[data-select-all]")) {
      card.querySelectorAll("tbody tr:not([hidden]) input[type=checkbox][name=ids]").forEach(function (c) { c.checked = t.checked; });
    }
    syncSelection(card);
  });

  // Kirim berkas (multipart, field "file") lalu tampilkan respons JSON {ok, summary, errors[], error} lewat dialog kustom.
  function sendUpload(url, file, csrf, redirect, okMsg) {
    var fd = new FormData();
    fd.append("file", file);
    return fetch(url, {
      method: "POST",
      body: fd,
      credentials: "same-origin",
      headers: { "X-CSRF-Token": csrf || "", "X-Nalar-Modal": "1" }
    }).then(function (r) {
      return r.json().catch(function () { return { ok: false, error: "Respons server tidak valid (HTTP " + r.status + ")" }; });
    }).then(function (j) {
      var errs = (j.errors || []).map(function (x) { return "Baris " + (x.Row || x.row) + ": " + (x.Message || x.message); });
      var msg = j.ok ? (j.summary || okMsg || "Berhasil diunggah.") : (j.error || "Unggah gagal.");
      return window.NalarUI.alert(msg, { detail: j.detail || errs.join("\n") }).then(function () {
        if (!j.ok) return j;
        if (redirect) { location.href = redirect.replace("{bank_id}", j.bank_id || ""); } else { location.reload(); }
        return j;
      });
    }).catch(function () {
      return window.NalarUI.alert("Koneksi gagal.");
    });
  }

  // Input file dengan data-upload-url langsung diunggah.
  document.addEventListener("change", function (e) {
    var inp = e.target;
    if (!inp.matches || !inp.matches("input[type=file][data-upload-url]") || !inp.files.length) return;
    var lbl = inp.closest("label");
    if (lbl) lbl.classList.add("opacity-60", "pointer-events-none");
    sendUpload(inp.getAttribute("data-upload-url"), inp.files[0], inp.getAttribute("data-csrf"),
      inp.getAttribute("data-upload-redirect"), inp.getAttribute("data-upload-ok")).then(function () {
      inp.value = "";
      if (lbl) lbl.classList.remove("opacity-60", "pointer-events-none");
    });
  });

  // Dialog import: satu tombol membuka modal berisi unduh template + form unggah.
  function importModal(el) { var w = el.closest("[data-import]"); return w && w.querySelector("[data-import-modal]"); }
  function closeImport(m) {
    if (m.hasAttribute("data-imp-busy")) return;
    m.classList.add("hidden");
    var f = m.querySelector("[data-import-form]");
    if (f) {
      f.reset(); syncImport(f);
      if (window.NalarImport && f.hasAttribute("data-staged")) window.NalarImport.reset(f);
    }
    if (m._opener) m._opener.focus();
  }
  function syncImport(f) {
    var inp = f.querySelector("input[type=file]"), name = f.querySelector("[data-import-name]");
    var has = inp.files && inp.files.length;
    if (!name._def) name._def = name.textContent;
    name.textContent = has ? inp.files[0].name : name._def;
    var drop = f.querySelector("[data-import-drop]");
    if (drop) drop.classList.toggle("has-file", !!has);
    f.querySelector("[data-import-submit]").disabled = !has;
  }
  document.addEventListener("click", function (e) {
    var t = e.target.closest && e.target.closest("[data-import-open],[data-import-close],[data-import-modal]");
    if (!t) return;
    if (t.hasAttribute("data-import-open")) {
      var m = importModal(t);
      m._opener = t;
      m.classList.remove("hidden");
      var first = m.querySelector(".imp-body a, .imp-body button:not([disabled])");
      if (first) first.focus();
      return;
    }
    if (t.hasAttribute("data-import-close")) { closeImport(importModal(t)); return; }
    if (e.target === t) closeImport(t);
  });
  // Dialog "Tambah": form create di modal, dikirim via fetch (X-Nalar-Modal)
  // agar galat validasi tampil di dalam modal tanpa memuat ulang halaman.
  // data-create-open="id" membuka modal ber-id itu di luar wadah tombolnya.
  function createModal(el) { var id = el.getAttribute("data-create-open"); if (id) return document.getElementById(id); var w = el.closest("[data-create]"); return w && w.querySelector("[data-create-modal]"); }
  function createErr(m, msg) {
    var box = m.querySelector("[data-create-err]");
    if (!box) return;
    box.textContent = msg || "";
    box.hidden = !msg;
  }
  // Galat per isian: pesan di bawah kolomnya, kolom ditandai aria-invalid.
  // Atribut novalidate di form mematikan gelembung bawaan browser.
  function fieldLabel(el) {
    var l = el.labels && el.labels[0];
    return l ? l.textContent.trim().replace(/\s+/g, " ") : "";
  }
  function fieldErr(el, msg) {
    var dd = el.closest(".dd"), box = dd || el, id = (el.id || el.name) + "-galat", p = document.getElementById(id);
    [el, dd && dd.querySelector(".dd-btn")].forEach(function (x) {
      if (!x) return;
      if (msg) { x.setAttribute("aria-invalid", "true"); x.setAttribute("aria-errormessage", id); }
      else { x.removeAttribute("aria-invalid"); x.removeAttribute("aria-errormessage"); }
    });
    if (!msg) { if (p) p.remove(); return; }
    if (!p) {
      p = document.createElement("p");
      p.id = id;
      p.className = "field-err";
      box.parentNode.insertBefore(p, box.nextSibling);
    }
    p.textContent = msg;
  }
  function fieldMsg(el) {
    var v = el.validity, name = fieldLabel(el).toLowerCase() || "isian ini";
    if (v.valueMissing) return (el.tagName === "SELECT" || el.type === "radio" || el.type === "checkbox" ? "Pilih " : "Isi ") + name + ".";
    if (v.tooShort) return "Paling sedikit " + el.minLength + " huruf.";
    if (v.rangeUnderflow) return "Paling kecil " + el.min + ".";
    if (v.rangeOverflow) return "Paling besar " + el.max + ".";
    if (v.badInput) return "Isi dengan angka.";
    return el.title || "Isian ini belum sesuai.";
  }
  function clearFieldErrs(f) {
    f.querySelectorAll("[aria-errormessage]:not(.dd-btn)").forEach(function (el) { fieldErr(el, ""); });
  }
  function focusField(el) {
    var dd = el.closest(".dd");
    (dd ? dd.querySelector(".dd-btn") : el).focus();
  }
  // checkFields menandai isian yang salah; true bila semuanya benar.
  function checkFields(f, m) {
    clearFieldErrs(f);
    var bad = Array.prototype.slice.call(f.elements).filter(function (el) { return el.willValidate && el.name && !el.checkValidity(); });
    if (!bad.length) return true;
    bad.forEach(function (el) { fieldErr(el, fieldMsg(el)); });
    createErr(m, "Belum tersimpan. Perbaiki " + bad.length + " isian di bawah.");
    focusField(bad[0]);
    return false;
  }
  // serverErr memasang pesan server di kolom yang disebut pesan itu, atau di
  // atas form bila tidak ada yang cocok.
  function serverErr(f, m, msg) {
    var low = msg.toLowerCase();
    var hit = Array.prototype.slice.call(f.elements).filter(function (el) {
      var l = el.willValidate && el.type !== "checkbox" && el.type !== "radio" ? fieldLabel(el).toLowerCase() : "";
      return l && low.indexOf(l) === 0;
    }).sort(function (a, b) { return fieldLabel(b).length - fieldLabel(a).length; })[0];
    if (hit) {
      fieldErr(hit, msg);
      createErr(m, "Belum tersimpan. Perbaiki 1 isian di bawah.");
      focusField(hit);
      return;
    }
    createErr(m, msg);
    var first = f.querySelector("input:not([type=hidden])");
    if (first) first.focus();
  }
  ["input", "change"].forEach(function (ev) {
    document.addEventListener(ev, function (e) {
      if (e.target.hasAttribute && e.target.hasAttribute("aria-errormessage")) fieldErr(e.target, "");
    });
  });
  function closeCreate(m) {
    if (m.hasAttribute("data-create-busy")) return;
    m.classList.add("hidden");
    var f = m.querySelector("form");
    if (f) { f.reset(); clearFieldErrs(f); }
    createErr(m, "");
    if (m._opener) m._opener.focus();
  }
  document.addEventListener("click", function (e) {
    var t = e.target.closest && e.target.closest("[data-create-open],[data-create-close],[data-create-modal]");
    if (!t) return;
    if (t.hasAttribute("data-create-open")) {
      var m = createModal(t);
      m._opener = t;
      m.classList.remove("hidden");
      var first = m.querySelector(".imp-body input:not([type=hidden]), .imp-body select, .imp-body textarea");
      if (first) first.focus();
      return;
    }
    if (t.hasAttribute("data-create-close")) { closeCreate(createModal(t)); return; }
    if (e.target === t) closeCreate(t);
  });
  document.addEventListener("keydown", function (e) {
    if (e.key !== "Escape" || e.defaultPrevented) return;
    var m = document.querySelector("[data-create-modal]:not(.hidden)");
    if (m) closeCreate(m);
  });
  // Dialog "Ubah": tautan data-edit-open mengambil isi form dari halaman edit
  // (header X-Nalar-Modal) lalu memasangnya di satu modal bersama. Simpan,
  // tutup, dan Esc memakai alur dialog Tambah di atas. Bila gagal dimuat,
  // tautan dibuka sebagai halaman biasa.
  var editWrap = null;
  function editModal() {
    if (!editWrap) {
      editWrap = document.createElement("div");
      editWrap.setAttribute("data-create", "");
      editWrap.innerHTML = '<div class="modal imp-wrap hidden" data-create-modal></div>';
      document.body.appendChild(editWrap);
    }
    return editWrap.firstChild;
  }
  document.addEventListener("click", function (e) {
    var a = e.target.closest && e.target.closest("a[data-edit-open]");
    if (!a || e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    if (a.hasAttribute("data-edit-busy")) return;
    a.setAttribute("data-edit-busy", "");
    var href = a.getAttribute("href");
    fetch(href, { credentials: "same-origin", headers: { "X-Nalar-Modal": "1" } }).then(function (r) {
      if (!r.ok || (r.headers.get("Content-Type") || "").indexOf("text/html") < 0) throw new Error("http " + r.status);
      return r.text();
    }).then(function (html) {
      a.removeAttribute("data-edit-busy");
      var m = editModal(), from = m.contains(a) ? m._opener : a;
      m.innerHTML = html;
      if (!m.querySelector(".imp")) throw new Error("bukan isi modal");
      if (window.NalarEditor) window.NalarEditor.init(m);
      m._opener = from;
      m.classList.remove("hidden");
      if (m.querySelector("[data-row-filter]")) rowFilter(m.querySelector(".card"));
      var first = m.querySelector(".imp-body input:not([type=hidden]):not([readonly]), .imp-body select, .imp-body textarea");
      if (first) first.focus();
    }).catch(function () {
      location.href = href;
    });
  });
  document.addEventListener("submit", function (e) {
    var f = e.target;
    if (!f.matches || !f.matches("[data-create-form]")) return;
    e.preventDefault();
    var m = f.closest("[data-create-modal]");
    var btn = f.querySelector("[data-create-submit]");
    var label = btn.innerHTML;
    createErr(m, "");
    if (!checkFields(f, m)) return;
    btn.disabled = true;
    btn.textContent = "Menyimpan...";
    m.setAttribute("data-create-busy", "");
    function done() {
      m.removeAttribute("data-create-busy");
      btn.disabled = false;
      btn.innerHTML = label;
    }
    fetch(f.action, {
      method: "POST",
      credentials: "same-origin",
      headers: { "X-Nalar-Modal": "1", "Accept": "application/json" },
      body: new URLSearchParams(new FormData(f))
    }).then(function (r) {
      var ct = r.headers.get("Content-Type") || "";
      if (ct.indexOf("application/json") < 0) {
        createErr(m, r.status === 403 ? "Anda tidak punya izin untuk menyimpan data ini." : "Sesi berakhir atau server bermasalah. Muat ulang halaman lalu coba lagi.");
        done();
        return;
      }
      return r.json().then(function (j) {
        if (r.ok && j.redirect) { location.href = j.redirect; return; }
        if (r.ok && j.notice) {
          window.NalarUI.alert(j.notice).then(function () { location.reload(); });
          return;
        }
        if (r.ok && j.ok) {
          // Muat ulang halaman asal (pencarian dan halaman tabel tetap) dengan pesan sukses.
          var u = new URL(location.href);
          u.searchParams.set("ok", j.ok);
          u.searchParams.delete("err");
          location.href = u.toString();
          return;
        }
        done();
        serverErr(f, m, j.error || "Gagal menyimpan data.");
      });
    }).catch(function () {
      createErr(m, "Tidak dapat terhubung ke server. Periksa koneksi lalu coba lagi.");
      done();
    });
  });

  // Seret-lepas berkas ke area unggah.
  ["dragenter", "dragover"].forEach(function (ev) {
    document.addEventListener(ev, function (e) {
      var d = e.target.closest && e.target.closest("[data-import-drop]");
      if (!d) return;
      e.preventDefault();
      d.classList.add("is-over");
    });
  });
  ["dragleave", "drop"].forEach(function (ev) {
    document.addEventListener(ev, function (e) {
      var d = e.target.closest && e.target.closest("[data-import-drop]");
      if (!d) return;
      e.preventDefault();
      d.classList.remove("is-over");
      if (ev === "drop" && e.dataTransfer && e.dataTransfer.files.length) {
        var inp = d.querySelector("input[type=file]");
        inp.files = e.dataTransfer.files;
        inp.dispatchEvent(new Event("change", { bubbles: true }));
      }
    });
  });
  document.addEventListener("keydown", function (e) {
    if (e.key !== "Escape" || e.defaultPrevented) return;
    var m = document.querySelector("[data-import-modal]:not(.hidden)");
    if (m) closeImport(m);
  });
  document.addEventListener("change", function (e) {
    var f = e.target.closest && e.target.closest("[data-import-form]");
    if (f) syncImport(f);
  });
  document.addEventListener("submit", function (e) {
    var f = e.target;
    if (!f.matches || !f.matches("[data-import-form]")) return;
    e.preventDefault();
    var inp = f.querySelector("input[type=file]");
    if (!inp.files.length) return;
    var btn = f.querySelector("[data-import-submit]");
    if (!btn._label) btn._label = btn.textContent.trim();
    btn.disabled = true;
    btn.textContent = "Mengunggah...";
    sendUpload(f.getAttribute("action"), inp.files[0], f.getAttribute("data-csrf"), f.getAttribute("data-upload-redirect")).then(function () {
      btn.textContent = btn._label;
      syncImport(f);
    });
  });

  // Pencarian otomatis: form GET dengan data-autosearch dimuat ulang tanpa tombol Cari.
  // Konten <main> diganti dari respons server; fokus & kursor kotak cari dipertahankan.
  var asTimer, asCtrl;
  function autoSearch(f) {
    var url = new URL(f.getAttribute("action") || location.pathname, location.href);
    url.search = new URLSearchParams(new FormData(f)).toString();
    var active = document.activeElement, keepName = active && active.form === f ? active.name : null;
    var caret = keepName && active.selectionStart != null ? active.selectionStart : null;
    if (asCtrl) asCtrl.abort();
    asCtrl = window.AbortController ? new AbortController() : null;
    var main = document.querySelector("main");
    if (main) main.setAttribute("aria-busy", "true");
    fetch(url.toString(), { credentials: "same-origin", signal: asCtrl && asCtrl.signal }).then(function (r) {
      return r.text();
    }).then(function (html) {
      var doc = new DOMParser().parseFromString(html, "text/html");
      var nm = doc.querySelector("main");
      if (!main || !nm) { location.href = url.toString(); return; }
      main.innerHTML = nm.innerHTML;
      main.removeAttribute("aria-busy");
      if (window.NalarEditor) main.querySelectorAll("[data-rte-view]").forEach(window.NalarEditor.renderMath);
      history.replaceState(null, "", url.toString());
      if (keepName) {
        var nf = main.querySelector("form[data-autosearch]");
        var el = nf && nf.elements[keepName];
        if (el && el.focus) {
          el.focus();
          if (caret != null && el.setSelectionRange) el.setSelectionRange(caret, caret);
        }
      }
    }).catch(function (err) {
      if (err && err.name === "AbortError") return;
      if (main) main.removeAttribute("aria-busy");
    });
  }
  document.addEventListener("input", function (e) {
    var f = e.target.form;
    if (!f || !f.hasAttribute("data-autosearch") || e.target.tagName === "SELECT") return;
    // Kotak "Cari..." di dalam dropdown filter hanya menyaring pilihannya.
    if (e.target.classList.contains("dd-search")) return;
    clearTimeout(asTimer);
    asTimer = setTimeout(function () { autoSearch(f); }, 350);
  });
  document.addEventListener("change", function (e) {
    var t = e.target, f = t.form;
    if (!f || !f.hasAttribute("data-autosearch") || (t.tagName !== "SELECT" && t.type !== "date")) return;
    clearTimeout(asTimer);
    autoSearch(f);
  });
  document.addEventListener("submit", function (e) {
    var f = e.target;
    if (!f.matches || !f.matches("form[data-autosearch]")) return;
    e.preventDefault();
    clearTimeout(asTimer);
    autoSearch(f);
  });

  // Form soal: tampilkan blok isian sesuai tipe yang dipilih; blok lain
  // disabled agar field-nya tidak ikut terkirim.
  function syncQType(sel) {
    var form = sel.form; if (!form) return;
    var v = sel.value;
    form.querySelectorAll("fieldset[data-qtypes]").forEach(function (fs) {
      var on = fs.getAttribute("data-qtypes").split(" ").indexOf(v) >= 0;
      fs.hidden = !on; fs.disabled = !on;
    });
  }
  document.addEventListener("change", function (e) {
    if (e.target.matches && e.target.matches("select[data-qtype-select]")) syncQType(e.target);
  });

  // Popup umum (Acuan UI > Modal): tombol [data-modal-open="id"] membuka
  // .modal[data-modal] ber-id itu; [data-modal-close], klik latar, dan Escape
  // menutup. Fokus masuk ke elemen aria-current (bila ada) dan kembali ke
  // tombol pembuka saat ditutup.
  function openModal(m, opener) {
    m._opener = opener || null;
    m.classList.remove("hidden");
    document.body.style.overflow = "hidden";
    var f = m.querySelector("[aria-current]") || m.querySelector(".imp-body :is(input:not([type=hidden]),select,textarea,.dd-btn)") ||
      m.querySelector("a[href],button:not([disabled])");
    if (f) f.focus();
  }
  function closeModal(m) {
    m.classList.add("hidden");
    document.body.style.overflow = "";
    if (m._opener) m._opener.focus();
  }
  document.addEventListener("click", function (e) {
    var o = e.target.closest && e.target.closest("[data-modal-open]");
    if (o) {
      var m = document.getElementById(o.getAttribute("data-modal-open"));
      if (m && m.hasAttribute("data-modal")) openModal(m, o);
      return;
    }
    var open = e.target.closest && e.target.closest(".modal[data-modal]:not(.hidden)");
    if (!open) return;
    if (e.target === open || e.target.closest("[data-modal-close]")) closeModal(open);
  });
  document.addEventListener("keydown", function (e) {
    var m = document.querySelector(".modal[data-modal]:not(.hidden)");
    if (!m) return;
    if (e.key === "Escape" && !e.defaultPrevented) { e.preventDefault(); closeModal(m); return; }
    if (e.key !== "Tab") return;
    var f = Array.prototype.slice.call(m.querySelectorAll("a[href],button:not([disabled]),input,select,textarea"))
      .filter(function (el) { return el.offsetParent !== null; });
    if (!f.length) return;
    var first = f[0], last = f[f.length - 1];
    if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus(); }
    else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus(); }
  });

  // Form bank soal: nomor tiap tipe, jumlah, dan peta nomor mengikuti isian.
  function syncComp(f) {
    var n = 0, w = 0, map = f.querySelector("[data-comp-map]");
    map.textContent = "";
    f.querySelectorAll("[data-comp-row]").forEach(function (tr) {
      var c = Math.max(0, parseInt(tr.querySelector("[data-comp-max]").value, 10) || 0);
      w += parseFloat(tr.querySelector("[data-comp-weight]").value) || 0;
      var from = n + 1, to = n + c;
      tr.querySelector("[data-comp-range]").textContent = !c ? "-" : c === 1 ? String(from) : from + " sampai " + to;
      n = to;
      if (!c) return;
      var box = document.createElement("div"), nums = document.createElement("span");
      box.appendChild(document.createElement("strong")).textContent = tr.getAttribute("data-name");
      nums.className = "comp-nums";
      for (var i = from; i <= Math.min(to, from + 199); i++) nums.appendChild(document.createElement("i")).textContent = i;
      box.appendChild(nums);
      map.appendChild(box);
    });
    f.querySelector("[data-comp-total]").textContent = n;
    f.querySelector("[data-comp-wsum]").textContent = Math.round(w * 100) / 100 + "%";
  }
  document.addEventListener("input", function (e) {
    var f = e.target.closest && e.target.closest("[data-comp]");
    if (f && e.target.matches("[data-comp-max],[data-comp-weight]")) syncComp(f);
  });

  // Isian angka: nol di depan dibuang saat mengetik (0 lalu 10 jadi 10,
  // bukan 010), dan nilai 0 terpilih saat diklik supaya langsung tertimpa.
  document.addEventListener("input", function (e) {
    var el = e.target;
    if (!el.matches || !el.matches('input[type="number"]')) return;
    var v = el.value;
    var m = /^(-?)0+(\d)/.exec(v);
    if (m) el.value = m[1] + v.slice(m[0].length - 1);
  });
  document.addEventListener("focusin", function (e) {
    var el = e.target;
    if (el.matches && el.matches('input[type="number"]') && el.value === "0") {
      setTimeout(function () { el.select(); }, 0);
    }
  });

  // Input berkas yang langsung mengirim formnya begitu berkas dipilih.
  document.addEventListener("change", function (e) {
    var i = e.target;
    if (i.matches && i.matches("input[type=file][data-auto-submit]") && i.files.length) i.form.submit();
  });

  // Select navigasi (mis. baris per halaman): nilai option adalah URL tujuan.
  document.addEventListener("change", function (e) {
    var s = e.target;
    if (s.matches && s.matches("select[data-nav]") && s.value) location.href = s.value;
    // Pilihan yang menentukan isi form lain (mis. event jadwal menentukan
    // pilihan ruang): muat ulang halaman dengan parameter itu. Dengan
    // data-nav-keep, isian form yang sudah diisi ikut dibawa (keep=1) agar
    // handler bisa mengisinya kembali.
    if (s.matches && s.matches("select[data-nav-param]")) {
      var u = new URL(location.href);
      if (s.hasAttribute("data-nav-keep") && s.form) {
        u.search = "";
        new FormData(s.form).forEach(function (v, k) {
          if (k !== "_csrf" && typeof v === "string") u.searchParams.append(k, v);
        });
        u.searchParams.set("keep", "1");
      }
      u.searchParams.set(s.getAttribute("data-nav-param"), s.value);
      location.href = u.toString();
    }
  });

  // Menu tombol (<details data-menu>): tutup saat klik di luar, Escape,
  // atau setelah item dipilih. Hanya satu menu terbuka sekaligus.
  function closeMenus(except) {
    document.querySelectorAll("details[data-menu][open]").forEach(function (d) {
      if (d !== except) d.open = false;
    });
  }
  document.addEventListener("click", function (e) {
    var d = e.target.closest && e.target.closest("details[data-menu]");
    if (d && e.target.closest(".menu-item")) { d.open = false; return; }
    closeMenus(d);
  });
  // Menu di dalam tabel (details[data-menu-float]): panel .menu-float diberi
  // posisi fixed dari tombolnya supaya tidak terpotong overflow tabel.
  function placeFloat(d) {
    var p = d.querySelector(".menu-float");
    var r = d.querySelector("summary").getBoundingClientRect();
    if (!p) return;
    var left = Math.min(Math.max(8, r.right - p.offsetWidth), window.innerWidth - p.offsetWidth - 8);
    var top = r.bottom + 6;
    if (top + p.offsetHeight > window.innerHeight - 8) top = Math.max(8, r.top - p.offsetHeight - 6);
    p.style.left = left + "px";
    p.style.top = top + "px";
  }
  document.addEventListener("toggle", function (e) {
    var d = e.target;
    if (d.matches && d.matches("details[data-menu-float]") && d.open) placeFloat(d);
  }, true);
  ["scroll", "resize"].forEach(function (ev) {
    window.addEventListener(ev, function () {
      document.querySelectorAll("details[data-menu-float][open]").forEach(placeFloat);
    }, true);
  });
  // Fase capture: berjalan sebelum handler Escape modal (ui.js, pages.js,
  // members.js), yang melihat defaultPrevented dan tidak ikut menutup.
  document.addEventListener("keydown", function (e) {
    if (e.key !== "Escape") return;
    var d = document.querySelector("details[data-menu][open]");
    if (!d) return;
    e.preventDefault(); // modal di sekitarnya tidak ikut tertutup
    d.open = false;
    d.querySelector("summary").focus();
  }, true);

  // Menu samping: di HP dibuka tombol Menu sebagai layar penuh. Isi halaman
  // dibuat inert selama menu terbuka supaya fokus tidak lolos ke belakang.
  function initSide() {
    var side = document.querySelector("[data-side]"), openBtn = document.querySelector("[data-side-open]");
    if (!side || !openBtn) return;
    var rest = [document.querySelector("[data-side-rest]"), openBtn.closest(".adm-bar")];
    var wide = window.matchMedia("(min-width: 1024px)");
    function set(open, keepFocus) {
      if (open === side.hasAttribute("data-open")) return;
      side.toggleAttribute("data-open", open);
      openBtn.setAttribute("aria-expanded", open ? "true" : "false");
      rest.forEach(function (el) { if (el) el.inert = open; });
      document.documentElement.classList.toggle("overflow-hidden", open);
      if (keepFocus) return;
      if (open) side.querySelector("[data-side-close]").focus(); else openBtn.focus();
    }
    openBtn.addEventListener("click", function () { set(true); });
    side.addEventListener("click", function (e) {
      if (e.target.closest("[data-side-close]")) set(false);
      else if (e.target.closest("a[data-edit-open]")) set(false, true);
    });
    document.addEventListener("keydown", function (e) {
      if (e.key !== "Escape" || !side.hasAttribute("data-open")) return;
      e.preventDefault();
      set(false);
    }, true);
    wide.addEventListener("change", function () { if (wide.matches) set(false, true); });
    var cur = side.querySelector("[aria-current]"), box = side.querySelector(".side-scroll");
    if (cur && box && cur.offsetTop + cur.offsetHeight > box.clientHeight) cur.scrollIntoView({ block: "center" });
  }

  // Jam server di bilah atas berjalan dari waktu saat halaman dirender, bukan
  // jam laptop yang membukanya.
  function initClock() {
    var el = document.querySelector("[data-server-clock]");
    if (!el) return;
    var base = new Date(el.getAttribute("data-server-clock")).getTime(), t0 = performance.now();
    if (isNaN(base)) return;
    function two(n) { return (n < 10 ? "0" : "") + n; }
    setInterval(function () {
      var d = new Date(base + performance.now() - t0);
      el.textContent = two(d.getHours()) + "." + two(d.getMinutes()) + "." + two(d.getSeconds());
    }, 1000);
  }

  function init() {
    scan(document);
    initSide();
    initClock();
    new MutationObserver(function (muts) {
      muts.forEach(function (m) {
        m.addedNodes.forEach(function (n) { if (n.nodeType === 1) scan(n); });
      });
    }).observe(document.body, { childList: true, subtree: true });
  }
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", init); else init();
})();
