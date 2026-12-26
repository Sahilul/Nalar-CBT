(function () {
  "use strict";

  var $ = function (id) { return document.getElementById(id); };
  var tenang = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  if (!tenang) document.documentElement.classList.add("gerak");

  // Menu di layar sempit
  var menu = $("menu"), tbMenu = document.querySelector(".kop-menu");
  function bukaMenu(on) {
    menu.classList.toggle("is-buka", on);
    tbMenu.setAttribute("aria-expanded", String(on));
    tbMenu.textContent = on ? "Tutup" : "Menu";
  }
  tbMenu.addEventListener("click", function () { bukaMenu(!menu.classList.contains("is-buka")); });
  menu.addEventListener("click", function (e) { if (e.target.closest("a")) bukaMenu(false); });
  document.addEventListener("keydown", function (e) {
    if (e.key === "Escape" && menu.classList.contains("is-buka")) { bukaMenu(false); tbMenu.focus(); }
  });

  // Lembar nilai: tiap angka dihitamkan di kolomnya, seperti di aplikasi
  function lembarNilai(teks) {
    var h = teks.split("").map(function (c) {
      var k = "<b>" + c + "</b>";
      for (var i = 0; i <= 9; i++) k += "<span" + (String(i) === c ? ' class="is-isi"' : "") + ">" + i + "</span>";
      return '<div aria-hidden="true">' + k + "</div>";
    }).join("");
    return '<div class="nl" role="img" aria-label="Nilai ' + teks + '">' + h + "</div>";
  }
  document.querySelectorAll("[data-nilai]").forEach(function (el) { el.innerHTML = lembarNilai(el.dataset.nilai); });

  // Contoh ujian di bagian pembuka
  var SOAL = [
    { t: "Hasil dari 12 × 8 adalah …", o: ["86", "96", "98", "106"], k: 1 },
    { t: "Ibu kota Provinsi Jawa Barat adalah …", o: ["Bandung", "Bogor", "Semarang", "Surabaya"], k: 0 },
    { t: "Lawan kata dari “luas” adalah …", o: ["lebar", "panjang", "lapang", "sempit"], k: 3 },
    { t: "Lambang sila pertama Pancasila adalah …", o: ["rantai", "pohon beringin", "bintang", "padi dan kapas"], k: 2 },
    { t: "Bagian tumbuhan yang menyerap air dari tanah adalah …", o: ["daun", "akar", "bunga", "biji"], k: 1 },
  ];
  // Data contoh: nilai teman sekelas, urut waktu mengumpulkan.
  var TEMAN = [60, 80, 60, 100, 60, 80, 40, 80, 60, 80, 100, 20, 60, 80, 60, 40, 80, 100, 60, 80, 40, 80, 100];
  var KUMPUL = [5, 9, 13, 17, 20, 23];
  var LAMA = 300, KURSI_KAMU = 15;
  var u;

  function awalUjian() {
    clearInterval(u && u.jam);
    u = { i: 0, jawab: [], ragu: [], mulai: false, usai: false, keluar: 0, sisa: LAMA, jam: 0, nilai: null };
  }
  function terjawab() { return u.jawab.filter(function (x) { return x !== undefined; }).length; }
  function menit(d) { return Math.floor(d / 60) + ":" + String(d % 60).padStart(2, "0"); }

  function mulai() {
    if (u.mulai) return;
    u.mulai = true;
    u.akhir = Date.now() + LAMA * 1000;
    u.jam = setInterval(function () {
      u.sisa = Math.max(0, Math.round((u.akhir - Date.now()) / 1000));
      gambarWaktu();
      if (!u.sisa) kumpulkan();
    }, 1000);
  }
  function gambarWaktu() {
    $("uj-waktu").textContent = menit(u.sisa);
    $("p-sisa").textContent = menit(u.sisa);
  }

  function gambarNomor() {
    $("uj-nomor").innerHTML = SOAL.map(function (_, i) {
      var c = u.ragu[i] ? "is-ragu" : u.jawab[i] !== undefined ? "is-isi" : "";
      return '<i class="' + c + (i === u.i ? " is-buka" : "") + '"></i>';
    }).join("");
  }
  function gambarSoal() {
    var s = SOAL[u.i];
    $("uj-no").textContent = u.i + 1;
    $("uj-teks").textContent = s.t;
    $("uj-opsi").innerHTML = s.o.map(function (o, i) {
      return '<label class="opt"><input type="radio" name="jawab" value="' + i + '"' + (u.jawab[u.i] === i ? " checked" : "") +
        '><span class="bulat">' + "ABCD"[i] + "</span><span>" + o + "</span></label>";
    }).join("");
    $("uj-prev").disabled = u.i === 0;
    $("uj-ragu").setAttribute("aria-pressed", String(!!u.ragu[u.i]));
    $("uj-next").textContent = u.i === SOAL.length - 1 ? "Kumpulkan" : "Berikutnya";
    gambarNomor();
  }

  function gambarPanel() {
    var n = u.usai ? TEMAN.length : KUMPUL[terjawab()];
    var kamu = u.usai ? "selesai" : u.mulai ? "jalan" : "belum";
    var h = "", j = 0;
    for (var i = 0; i <= TEMAN.length; i++) {
      var st = i === KURSI_KAMU ? kamu : (j++ * 7) % TEMAN.length < n ? "selesai" : "jalan";
      h += '<i class="titik' + (st === "belum" ? "" : " t-" + st) + (i === KURSI_KAMU ? " is-kamu" : "") + '"></i>';
    }
    $("kursi").innerHTML = h;
    var jml = { jalan: TEMAN.length - n + (kamu === "jalan"), belum: +(kamu === "belum"), selesai: n + (kamu === "selesai") };
    $("kunci").querySelectorAll("[data-n]").forEach(function (b) { b.textContent = +jml[b.dataset.n]; });
    var st2 = $("p-status");
    st2.dataset.st = kamu;
    st2.textContent = { belum: "Belum mulai", jalan: "Mengerjakan", selesai: "Selesai" }[kamu];
    $("p-keluar").textContent = u.keluar + " kali";
    $("p-keluar").classList.toggle("is-merah", u.keluar > 0);
    gambarWaktu();

    var nilai = TEMAN.slice(0, n), semua = u.usai ? nilai.concat(u.nilai) : nilai;
    $("h-n").textContent = semua.length;
    $("h-rata").textContent = Math.round(semua.reduce(function (a, b) { return a + b; }, 0) / semua.length);
    var kolom = [0, 20, 40, 60, 80, 100].map(function (v) {
      return { v: v, n: nilai.filter(function (x) { return x === v; }).length, kamu: u.usai && u.nilai === v };
    });
    $("sebaran").innerHTML = kolom.map(function (k) {
      return '<div><p>' + "<i></i>".repeat(k.n) + (k.kamu ? '<i class="is-kamu"></i>' : "") + "</p><b>" + k.v + "</b></div>";
    }).join("");
    $("sebaran").setAttribute("aria-label", "Sebaran nilai: " + kolom.map(function (k) { return (k.n + (k.kamu ? 1 : 0)) + " siswa bernilai " + k.v; }).join(", "));
    $("h-kamu").textContent = u.usai ? "Nilaimu " + u.nilai + ", bulatan bergaris kuning." : "Nilaimu masuk setelah dikumpulkan.";
  }

  function kumpulkan() {
    if (u.usai) return;
    clearInterval(u.jam);
    var benar = SOAL.filter(function (s, i) { return u.jawab[i] === s.k; }).length;
    var fokus = $("uj").contains(document.activeElement);
    u.usai = true;
    u.nilai = benar * 100 / SOAL.length;
    $("fin-teks").textContent = benar + " dari " + SOAL.length + " jawabanmu benar.";
    $("fin-nilai").innerHTML = lembarNilai(String(u.nilai));
    $("uj").hidden = true;
    $("fin").hidden = false;
    if (fokus) $("fin-j").focus({ preventScroll: true });
    gambarPanel();
  }

  $("uj-opsi").addEventListener("change", function (e) {
    mulai();
    u.jawab[u.i] = +e.target.value;
    $("uj-simpan").textContent = "Tersimpan";
    gambarNomor();
    gambarPanel();
  });
  $("uj-ragu").addEventListener("click", function () {
    mulai();
    u.ragu[u.i] = !u.ragu[u.i];
    this.setAttribute("aria-pressed", String(u.ragu[u.i]));
    gambarNomor();
    gambarPanel();
  });
  $("uj-prev").addEventListener("click", function () { if (u.i) { u.i--; gambarSoal(); } });
  $("uj-next").addEventListener("click", function () {
    mulai();
    if (u.i === SOAL.length - 1) { kumpulkan(); return; }
    u.i++;
    gambarSoal();
    gambarPanel();
  });
  $("fin-ulang").addEventListener("click", function () {
    awalUjian();
    $("uj").hidden = false;
    $("fin").hidden = true;
    $("uj-simpan").textContent = "Tersimpan otomatis";
    gambarSoal();
    gambarPanel();
    $("uj-opsi").querySelector("input").focus({ preventScroll: true });
  });
  document.addEventListener("visibilitychange", function () {
    if (document.hidden && u.mulai && !u.usai) { u.keluar++; gambarPanel(); }
  });
  awalUjian();
  gambarSoal();
  gambarPanel();

  // Kisi NALAR
  var ABJAD = "ABCDEFGHIJKLMNOPQRSTUVWXYZ";
  var kisi = $("kisi");
  kisi.innerHTML = "NALAR".split("").map(function (w) {
    return "<div><b>" + w + "</b>" + ABJAD.split("").map(function (r) { return "<i" + (r === w ? ' class="kena is-isi"' : "") + ">" + r + "</i>"; }).join("") + "</div>";
  }).join("");

  kisi.querySelectorAll("div").forEach(function (d) { d.classList.add("is-tulis"); });

  // Cerita: satu angka kemajuan gulir (0 sampai 1) menggerakkan semuanya
  if (!tenang) {
    var cerita = $("cerita"), judul = $("cerita-j");
    var akhir = cerita.querySelector(".akhir");
    var slip = [].slice.call(cerita.querySelectorAll(".slip li"));
    var kena = [].slice.call(kisi.querySelectorAll(".kena"));
    var kiri = akhir.querySelector(".akhir-kiri"), kanan = akhir.querySelector(".akhir-kanan");
    var hpMini = akhir.querySelector(".hp"), ket = akhir.querySelector(".akhir-ket");
    // Letak slip terhadap tengah layar, dalam pecahan lebar dan tinggi
    var LETAK = [[-0.3, -0.3, -3], [0.27, -0.33, 2], [-0.34, 0.09, 2], [0.33, 0.11, -2], [-0.22, 0.36, -2], [0.24, 0.35, 3]];
    var LETAK_HP = [[-0.09, -0.36, -3], [0.13, -0.27, 2], [-0.09, -0.18, 2], [0.09, 0.2, -2], [-0.1, 0.29, -2], [0.1, 0.38, 3]];
    var antre = false;

    var bagian = function (p, a, b) { return Math.max(0, Math.min(1, (p - a) / (b - a))); };
    var halus = function (t) { return t * t * (3 - 2 * t); };

    var gambar = function () {
      antre = false;
      var r = cerita.getBoundingClientRect(), vh = window.innerHeight, vw = window.innerWidth;
      if (r.bottom < -50 || r.top > vh + 50) return;
      var p = bagian(-r.top, 0, r.height - vh);
      // Slip pertama sudah masuk sebelum panggung menempel di layar
      var masuk = bagian(-r.top + vh * 0.5, 0, vh * 0.95);
      var kumpul = halus(bagian(p, 0.24, 0.4));
      var isi = bagian(p, 0.4, 0.58);
      var pudar = halus(bagian(p, 0.6, 0.7));
      var tampil = halus(bagian(p, 0.62, 0.8));
      var letak = vw < 960 ? LETAK_HP : LETAK;
      var tinggi = vh - 72;

      slip.forEach(function (el, i) {
        var m = halus(bagian(masuk, i * 0.13, i * 0.13 + 0.35)), l = letak[i];
        var jauh = (1 + (1 - m) * 0.5) * (1 - kumpul);
        el.style.opacity = m * (1 - bagian(kumpul, 0.7, 1));
        el.style.transform = "translate(-50%,-50%) translate(" + l[0] * vw * jauh + "px," + l[1] * tinggi * jauh + "px) rotate(" + l[2] + "deg) scale(" + (1 - kumpul * 0.75) + ")";
      });
      judul.style.opacity = 1 - bagian(kumpul, 0.35, 0.8);
      judul.style.visibility = kumpul > 0.8 ? "hidden" : "visible";

      var muncul = halus(bagian(p, 0.33, 0.43));
      kisi.style.visibility = muncul > 0 ? "visible" : "hidden";
      kisi.style.opacity = muncul * (1 - pudar * 0.88);
      kisi.style.transform = "translate(-50%,-50%) scale(" + (0.7 + muncul * 0.3 + pudar * 0.25) + ")";
      kena.forEach(function (el, i) {
        var on = isi > i / kena.length + 0.02;
        el.classList.toggle("is-isi", on);
        el.parentNode.classList.toggle("is-tulis", on);
      });

      akhir.style.visibility = tampil > 0 ? "visible" : "hidden";
      hpMini.style.transform = "translateY(" + (1 - tampil) * vh * 0.9 + "px)";
      var kata = halus(bagian(p, 0.72, 0.86)), geser = vw < 960 ? 0 : (1 - kata) * 22;
      kiri.style.opacity = kanan.style.opacity = kata;
      kiri.style.transform = "translateX(" + geser + "%)";
      kanan.style.transform = "translateX(-" + geser + "%)";
      ket.style.opacity = bagian(p, 0.84, 0.92);
    };
    // HP mengecil di layar pendek. Selisih kecil diabaikan: itu bilah alamat HP
    // yang muncul dan hilang saat menggulir.
    var ukurW = 0, ukurH = 0;
    var ukur = function () {
      var vh = window.innerHeight, vw = window.innerWidth;
      if (vw === ukurW && Math.abs(vh - ukurH) < 120) return;
      ukurW = vw;
      ukurH = vh;
      hpMini.style.zoom = vw < 960 ? Math.min(0.78, (vh - 300) / 598) : Math.min(1, (vh - 210) / 598);
    };
    var minta = function () { if (!antre) { antre = true; requestAnimationFrame(gambar); } };
    window.addEventListener("scroll", minta, { passive: true });
    window.addEventListener("resize", function () { ukur(); minta(); });
    ukur();
    gambar();
  }

  // Alur: di layar lebar gambar pindah ke panel yang menempel di kanan
  var langkah = [].slice.call(document.querySelectorAll("[data-langkah]"));
  var gbr = langkah.map(function (li) { return li.querySelector("figure"); });
  var panel = $("alur-layar"), lebarLayar = window.matchMedia("(min-width: 1000px)");
  function aktifkan(n) {
    langkah.forEach(function (li, i) { li.classList.toggle("is-aktif", i === n); gbr[i].classList.toggle("is-aktif", i === n); });
  }
  function susun() {
    gbr.forEach(function (f, i) { (lebarLayar.matches && !tenang ? panel : langkah[i]).appendChild(f); });
  }
  susun();
  aktifkan(0);
  lebarLayar.addEventListener("change", susun);
  if ("IntersectionObserver" in window) {
    var amati = new IntersectionObserver(function (es) {
      es.forEach(function (e) { if (e.isIntersecting) aktifkan(+e.target.dataset.langkah); });
    }, { rootMargin: "-50% 0px -50% 0px" });
    langkah.forEach(function (li) { amati.observe(li); });
  }

  // Gambar alur bisa dibuka lebih besar
  var besar = document.createElement("dialog");
  besar.className = "besar";
  besar.innerHTML = '<div class="besar-atas"><span id="besar-j"></span><button type="button" class="tb tb-kecil">Tutup</button></div><div class="besar-isi" tabindex="0"><img alt="" width="1440" height="900"></div>';
  besar.setAttribute("aria-labelledby", "besar-j");
  document.body.appendChild(besar);
  gbr.forEach(function (f, i) {
    var img = f.querySelector("img"), b = document.createElement("button"), nama = langkah[i].querySelector("h3").textContent;
    b.type = "button";
    b.className = "perbesar";
    b.setAttribute("aria-label", "Perbesar gambar: " + img.alt);
    f.insertBefore(b, img);
    b.appendChild(img);
    b.insertAdjacentHTML("beforeend", "<span>Perbesar gambar</span>");
    b.addEventListener("click", function () {
      var g = besar.querySelector("img");
      g.src = img.src;
      g.alt = img.alt;
      g.width = img.getAttribute("width");
      g.height = img.getAttribute("height");
      $("besar-j").textContent = nama;
      besar.showModal();
    });
  });
  besar.addEventListener("click", function (e) { if (e.target === besar || e.target.closest("button")) besar.close(); });

  // Tipe soal
  var contoh = [].slice.call(document.querySelectorAll("#lembar article"));
  var daftar = $("tipe-daftar");
  contoh.forEach(function (a, i) {
    var l = document.createElement("label");
    l.innerHTML = '<input type="radio" name="tipe" value="' + i + '"' + (i ? "" : " checked") + '><span class="bulat">' + (i + 1) + '</span><span class="nama">' + a.dataset.tipe + "</span>";
    daftar.appendChild(l);
    var h = document.createElement("div");
    h.className = "lembar-j";
    h.innerHTML = '<span class="no" aria-hidden="true">' + (i + 1) + "</span><h3>" + a.dataset.tipe + "</h3>";
    a.insertBefore(h, a.firstChild);
    a.hidden = i > 0;
  });
  daftar.addEventListener("change", function (e) {
    contoh.forEach(function (a, i) { a.hidden = i !== +e.target.value; });
  });

  // Internet putus
  var JML = 10, jw = 0, kirim = 0, sambung = true, jalan = 0;
  var sHp = $("s-hp"), sSv = $("s-server"), jalur = $("jalur"), status = $("putus-status"), tbJawab = $("jawab"), saklar = $("saklar");
  sHp.innerHTML = sSv.innerHTML = "<i></i>".repeat(JML);

  function gambarPutus() {
    [].forEach.call(sHp.children, function (el, i) { el.className = i < kirim ? "is-isi" : i < jw ? "is-tahan" : ""; });
    [].forEach.call(sSv.children, function (el, i) { el.className = i < kirim ? "is-isi" : ""; });
    jalur.toggleAttribute("data-putus", !sambung);
    saklar.setAttribute("aria-checked", String(sambung));
    $("saklar-teks").textContent = sambung ? "Tersambung" : "Terputus";
    tbJawab.textContent = jw < JML ? "Jawab soal " + (jw + 1) : "Ulangi dari awal";
    var tahan = jw - kirim;
    status.textContent = !sambung
      ? "Koneksi terputus. " + (tahan ? tahan + " jawaban aman di HP ini dan terkirim sendiri saat tersambung." : "Terus kerjakan, jawabanmu disimpan di HP ini.")
      : tahan ? "Mengirim " + tahan + " jawaban ke server."
      : jw ? kirim + " jawaban sudah tersimpan di server." : "Belum ada jawaban.";
  }
  // Jawaban dikirim satu per satu; berhenti di tempat bila sambungan putus.
  function kirimkan() {
    if (jalan || !sambung || kirim >= jw) return;
    var tiba = function () { jalan = 0; if (sambung && kirim < jw) kirim++; gambarPutus(); kirimkan(); };
    if (tenang) { tiba(); return; }
    var tegak = window.matchMedia("(max-width: 859px)").matches, k = $("kiriman");
    var jarak = tegak ? k.parentNode.offsetHeight - 14 : k.parentNode.offsetWidth - 14, ax = tegak ? "Y" : "X";
    jalan = k.animate([{ opacity: 1, transform: "translate" + ax + "(0)" }, { opacity: 1, transform: "translate" + ax + "(" + jarak + "px)" }], { duration: 320, easing: "ease-in" });
    jalan.onfinish = tiba;
    jalan.oncancel = function () { jalan = 0; };
  }
  tbJawab.addEventListener("click", function () {
    if (jw < JML) jw++; else { if (jalan) jalan.cancel(); jw = kirim = 0; }
    gambarPutus();
    kirimkan();
  });
  saklar.addEventListener("click", function () {
    sambung = !sambung;
    if (!sambung && jalan) jalan.cancel();
    gambarPutus();
    kirimkan();
  });
  gambarPutus();

  // Ukuran server: satu bulatan 50 siswa
  var laut = $("lautan");
  laut.innerHTML = Array.from({ length: 200 }, function (_, i) { return '<i style="--i:' + i + '"></i>'; }).join("");
  function pilihSiswa(v) {
    [].forEach.call(laut.children, function (el, i) { el.classList.toggle("is-isi", i < v / 50); });
    document.querySelectorAll("[data-siswa]").forEach(function (d) { d.hidden = +d.dataset.siswa !== v; });
  }
  $("jumlah").addEventListener("change", function (e) { pilihSiswa(+e.target.value); });
  pilihSiswa(+document.querySelector("[name=siswa]:checked").value);

  // Tempat memasang. Tautan #linux dan #windows ikut mengganti pilihannya.
  function pilihTempat(v) {
    document.querySelectorAll("[name=tempat]").forEach(function (r) { r.checked = r.value === v; });
    document.querySelectorAll("[data-tempat]").forEach(function (d) { d.hidden = d.dataset.tempat !== v; });
  }
  function tempatDariAlamat(alamat) {
    if (alamat === "#linux" || alamat === "#windows") pilihTempat(alamat.slice(1));
  }
  $("tempat").addEventListener("change", function (e) { pilihTempat(e.target.value); });
  pilihTempat(document.querySelector("[name=tempat]:checked").value);
  tempatDariAlamat(location.hash);
  // hashchange tidak terpicu bila tautan yang sama diklik dua kali.
  document.addEventListener("click", function (e) {
    var a = e.target.closest('a[href^="#"]');
    if (a) tempatDariAlamat(a.getAttribute("href"));
  });
  window.addEventListener("hashchange", function () { tempatDariAlamat(location.hash); });

  // Salin perintah
  var tbSalin = $("salin"), kembali = 0;
  tbSalin.addEventListener("click", function () {
    var kode = $("perintah");
    var kabar = function (tombol, pesan) {
      tbSalin.textContent = tombol;
      $("salin-status").textContent = pesan;
      clearTimeout(kembali);
      kembali = setTimeout(function () { tbSalin.textContent = "Salin perintah"; $("salin-status").textContent = ""; }, 2500);
    };
    var gagal = function () {
      window.getSelection().selectAllChildren(kode);
      kabar("Tekan Ctrl+C", "Perintah sudah dipilih. Tekan Ctrl+C untuk menyalin.");
    };
    if (!navigator.clipboard) { gagal(); return; }
    navigator.clipboard.writeText(kode.textContent).then(function () { kabar("Tersalin", "Perintah tersalin."); }, gagal);
  });
})();
