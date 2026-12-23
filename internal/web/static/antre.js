// antre.js: pensil di layar tunggu login. Ia menghitamkan kisi nama dan
// mengeja satu kata, supaya siswa punya tontonan selama mengantre.
// Hanya hiasan: tanpa berkas ini antrean di exam.js tetap berjalan.
(function () {
  "use strict";

  // Kisinya hanya punya huruf A sampai R.
  var ABC = "ABCDEFGHIJKLMNOPQR";
  var KATA = [
    ["PAHAM", "Semoga soalnya bikin kamu begini."],
    ["KODOK", "Belum tentu keluar di soal. Pensilnya cuma iseng."],
    ["HAFAL", "Rumusnya, bukan lirik lagunya."],
    ["BAKMI", "Pensilnya belum sarapan."],
    ["BENAR", "Semoga jawabanmu banyak yang begini."],
    ["MEREM", "Sebentar saja, jangan sampai ketiduran."],
    ["MAHIR", "Pensil ini juga latihan dulu."],
    ["DAMAI", "Tarik napas, lalu buang pelan-pelan."],
    ["KEREN", "Kamu, yang sabar mengantre."],
  ];

  // Letak bulatan (b) dan kotak huruf (k) untuk huruf ke-i pada kata ke-t.
  var HP = {
    tempat: 1, r: 8, skala: 0.8, isi: "var(--pensil)", huruf: 15, masuk: [330, -120],
    b: function (t, i, c) { return [40 + 17.6 * ABC.indexOf(c), 29 * i + 11.5]; },
    k: function (t, i) { return [11.5, 29 * i + 17]; },
    miring: function (x) { return 52 - 104 * (x / 350); },
  };
  var LEBAR = {
    luas: true, tempat: 3, r: 16, skala: 1.75, isi: "#fff", huruf: 27, masuk: [700, -260],
    b: function (t, i, c) { return [22 + 44 * (6 * t + i), 76 + 40 * ABC.indexOf(c)]; },
    k: function (t, i) { return [22 + 44 * (6 * t + i), 32]; },
    miring: function (x, y) { return y < 260 ? 118 : 48; },
  };

  // Ujung pensil di titik 0,0, badannya ke atas, penghapusnya di y = -114.
  var PENSIL = '<g stroke="var(--pensil)" stroke-width="2" stroke-linejoin="round">' +
    '<path d="M-10-103v-5a6 6 0 0 1 6-6h8a6 6 0 0 1 6 6v5z" fill="var(--di-tinta)"/>' +
    '<path d="M-10-94h20v-9h-20z" fill="#fff"/><path d="M-4-94v-9M3-94v-9" stroke-width="1.4"/>' +
    '<path class="an-badan" d="M-10-28v-66h20v66z"/><path class="an-sisi" d="M4-28v-66h6v66z" stroke="none"/><path d="M-10-28v-66h20v66z" fill="none"/>' +
    '<path d="M-10-28L0 0 10-28q-5-4-10 0t-10 0z" fill="#fff"/><path d="M-3.4-9.4L0 0l3.4-9.4z" fill="var(--pensil)"/></g>' +
    '<g data-p="mata"><circle cx="-4.6" cy="-60" r="5" fill="#fff" stroke="var(--pensil)" stroke-width="1.6"/><circle cx="5.4" cy="-60" r="5" fill="#fff" stroke="var(--pensil)" stroke-width="1.6"/>' +
    '<g data-p="bola" fill="var(--pensil)"><circle cx="-4.6" cy="-60" r="2.3"/><circle cx="5.4" cy="-60" r="2.3"/></g></g>' +
    '<path data-p="senang" class="an-garis-mata" d="M-9-58q4.4-6 8.8 0M1-58q4.4-6 8.8 0"/>' +
    '<path data-p="tidur" class="an-garis-mata" d="M-9-60q4.4 5 8.8 0M1-60q4.4 5 8.8 0"/>';

  function el(tag, attr, into) {
    var e = document.createElementNS("http://www.w3.org/2000/svg", tag);
    Object.keys(attr).forEach(function (k) { e.setAttribute(k, attr[k]); });
    if (into) into.appendChild(e);
    return e;
  }

  function halus(k) { return k < 0.5 ? 2 * k * k : 1 - Math.pow(2 - 2 * k, 2) / 2; }
  function lurus(k) { return k; }
  function pegas(k) { return 1 + 2.7 * Math.pow(k - 1, 3) + 1.7 * Math.pow(k - 1, 2); }
  function abaikan() { /* gerak ini diganti gerak lain */ }

  // buka menjalankan pensil di dalam `wadah` (kepala layar tunggu).
  function buka(wadah) {
    var teks = wadah.querySelector(".an-kata");
    var diam = window.matchMedia("(prefers-reduced-motion: reduce)");
    var kerja = 0, cepat = 1, urut = Math.floor(Math.random() * KATA.length), kedip = 0;
    var G, svg, lapis, badan, bagian, P, isian = [], keadaan = "";

    function gambar() {
      var a = P.miring + 180 * P.balik, f = G.skala;
      badan.setAttribute("transform", "translate(" + (P.x + P.gx) + " " + (P.y + P.gy - P.lompat) + ") rotate(" + a + ") scale(" + f * (2 - P.pipih) + " " + f * P.pipih + ") translate(0 " + 114 * P.balik + ")");
      var buka = P.kedip > 0 ? Math.max(0.08, Math.abs(1 - P.kedip * 2)) : 1;
      bagian.mata.setAttribute("transform", "translate(0 " + -60 * (1 - buka) + ") scale(1 " + buka + ")");
      var r = -a * Math.PI / 180, c = Math.cos(r), s = Math.sin(r);
      bagian.bola.setAttribute("transform", "translate(" + 2 * (P.lihat[0] * c - P.lihat[1] * s) + " " + 2 * (P.lihat[0] * s + P.lihat[1] * c) + ")");
    }

    function wajah(n) {
      ["mata", "senang", "tidur"].forEach(function (k) { bagian[k].style.display = k === n ? "" : "none"; });
    }

    function kata(t, tanya) {
      teks.textContent = t;
      teks.classList.toggle("an-tanya", !!tanya);
    }

    // jalan memutar satu gerak; berhenti bila adegannya sudah diganti.
    function jalan(ms, f, e) {
      var no = kerja;
      e = e || halus;
      return new Promise(function (ok, batal) {
        var lalu = null, k = 0;
        function langkah(t) {
          if (no !== kerja) { batal(no); return; }
          if (lalu !== null) k = Math.min(1, k + Math.min(60, t - lalu) * cepat / ms);
          lalu = t;
          f(e(k), k);
          gambar();
          if (k < 1) requestAnimationFrame(langkah);
          else ok();
        }
        requestAnimationFrame(langkah);
      });
    }

    async function pindah(x, y, balik, ms) {
      var a = { x: P.x, y: P.y, miring: P.miring, balik: P.balik };
      var jarak = Math.hypot(x - a.x, y - a.y), m = G.miring(x, y), tinggi = (10 + jarak * 0.14) * Math.sqrt(G.skala);
      P.lihat = jarak ? [(x - a.x) / jarak, (y - a.y) / jarak] : [0, 0];
      await jalan(ms || 300 + Math.min(260, jarak * 1.1 / G.skala), function (e, k) {
        P.x = a.x + (x - a.x) * e;
        P.y = a.y + (y - a.y) * e;
        P.miring = a.miring + (m - a.miring) * e;
        P.balik = a.balik + (balik - a.balik) * e;
        P.lompat = Math.sin(Math.PI * k) * tinggi;
        P.pipih = 1 + Math.sin(Math.PI * 2 * k) * 0.06;
      });
      P.pipih = 1;
      P.lompat = 0;
    }

    // arsir menghitamkan satu bulatan dengan coretan bolak-balik, lalu
    // memunculkan hurufnya di kotak.
    async function arsir(t, i, c, langsung) {
      var b = G.b(t, i, c), kk = G.k(t, i), r = G.r;
      var g = el("g", { transform: "translate(" + b[0] + " " + b[1] + ")" }, lapis);
      var kotak = el("g", { transform: "translate(" + kk[0] + " " + kk[1] + ")" }, lapis);
      if (G.luas) el("rect", { x: -18, y: -30.5, width: 36, height: 42, fill: "#fff" }, kotak);
      var huruf = el("text", { "text-anchor": "middle", "font-size": G.huruf, "font-weight": 800, fill: "var(--pensil)" }, kotak);
      huruf.textContent = c;
      var penuh = el("circle", { r: r, fill: G.isi, opacity: langsung ? 1 : 0 }, g);
      isian.push({ g: g, kotak: kotak, x: b[0], y: b[1] });
      if (langsung) return;
      kotak.style.display = "none";
      var d = "", n = 9, q = r * 0.8;
      for (var j = 0; j <= n; j++) {
        var v = -q + 2 * q * j / n, w = Math.sqrt(Math.max(0, q * q - v * v)) * (j % 2 ? 1 : -1);
        d += (j ? "L" : "M") + ((v + w) * 0.707).toFixed(2) + " " + ((v - w) * 0.707).toFixed(2);
      }
      var coret = el("path", { d: d, fill: "none", stroke: G.isi, "stroke-width": r * 0.34, "stroke-linecap": "round", "stroke-linejoin": "round" }, g);
      var L = coret.getTotalLength();
      coret.setAttribute("stroke-dasharray", L);
      P.lihat = [0, 0];
      await jalan(560, function (e, k) {
        coret.setAttribute("stroke-dashoffset", L * (1 - k));
        var p = coret.getPointAtLength(L * k);
        P.gx = p.x;
        P.gy = p.y;
        penuh.setAttribute("opacity", Math.max(0, k * 4 - 3));
      }, lurus);
      P.gx = P.gy = 0;
      coret.remove();
      kotak.style.display = "";
      jalan(260, function (e) { huruf.setAttribute("transform", "scale(" + (0.3 + 0.7 * e) + ")"); }, pegas).catch(abaikan);
    }

    // hapus membalik pensil dan menghapus semua huruf dari belakang.
    async function hapus() {
      var s = isian.reverse();
      isian = [];
      wajah("mata");
      for (var n = 0; n < s.length; n++) {
        await pindah(s[n].x, s[n].y, 1, n ? 130 : 480);
        serbuk(s[n]);
        await gosok(s[n]);
      }
    }

    function gosok(b) {
      return jalan(120, function (e, k) {
        P.gx = Math.sin(k * 12.6) * G.r * 0.5;
        b.g.setAttribute("opacity", 1 - k);
        b.kotak.setAttribute("opacity", 1 - k);
      }, lurus).then(function () { P.gx = 0; b.g.remove(); b.kotak.remove(); });
    }

    function serbuk(b) {
      var s = [0, 1, 2].map(function (j) { return el("circle", { cx: b.x, cy: b.y, r: G.r * (0.16 + 0.05 * j), fill: G.isi }, lapis); });
      jalan(420, function (e, k) {
        s.forEach(function (o, j) {
          o.setAttribute("cx", b.x + (j - 1) * G.r * 1.5 * k);
          o.setAttribute("cy", b.y + G.r * (3.4 * k * k - 0.9 * k));
          o.setAttribute("opacity", 1 - k);
        });
      }, lurus).then(function () { s.forEach(function (o) { o.remove(); }); }).catch(abaikan);
    }

    function lompat(tinggi, ms) {
      return jalan(ms, function (e, k) {
        P.lompat = Math.sin(Math.PI * k) * tinggi * G.skala;
        P.pipih = 1 + Math.sin(Math.PI * 2 * k) * 0.09;
      }, lurus);
    }

    // panggung menata ulang kisi: kata NALAR terisi dan pensil di luar layar.
    function panggung() {
      kerja++;
      clearInterval(kedip);
      G = lebar() ? LEBAR : HP;
      svg = wadah.querySelector(G.luas ? ".lg-lembar svg" : ".lg-kisi");
      if (G.luas) {
        // Panel sempit memotong kisi: hanya kata yang terlihat utuh yang ditulis.
        var s = svg.getBoundingClientRect(), p = wadah.getBoundingClientRect();
        var kolom = (p.right - s.left) / (44 * s.height / svg.viewBox.baseVal.height);
        G = Object.assign({}, LEBAR, { tempat: Math.max(1, Math.min(3, Math.floor((kolom + 1) / 6))) });
      }
      wadah.querySelectorAll("[data-lapis]").forEach(function (e) { e.remove(); });
      lapis = el("g", { "data-lapis": "" }, svg);
      badan = el("g", { "data-lapis": "", class: "an-pensil" }, svg);
      badan.innerHTML = PENSIL;
      bagian = {};
      badan.querySelectorAll("[data-p]").forEach(function (e) { bagian[e.getAttribute("data-p")] = e; });
      isian = [];
      P = { x: G.masuk[0], y: G.masuk[1], gx: 0, gy: 0, lompat: 0, miring: 20, balik: 0, pipih: 1, kedip: 0, lihat: [0, 0] };
      wajah("mata");
      gambar();
      "NALAR".split("").forEach(function (c, i) { arsir(0, i, c, true); });
      if (!diam.matches) kedip = setInterval(function () { jalan(150, function (e, k) { P.kedip = k < 1 ? k : 0; }, lurus).catch(abaikan); }, 2700);
    }

    async function menulis() {
      var r = G.b(0, 4, "R");
      kata("Pensilnya mau menulis apa?", true);
      await pindah(r[0], r[1], 0, 900);
      await jalan(400, abaikan);
      for (var t = 1; ; t++) {
        if (t >= G.tempat) { await hapus(); t = 0; }
        var w = KATA[urut++ % KATA.length];
        kata("Tebak katanya sebelum pensilnya selesai.", true);
        wajah("mata");
        for (var i = 0; i < w[0].length; i++) {
          var b = G.b(t, i, w[0][i]);
          await pindah(b[0], b[1], 0);
          await arsir(t, i, w[0][i]);
        }
        kata(w[1]);
        wajah("senang");
        await lompat(15, 330);
        await lompat(15, 330);
        P.pipih = 1;
        await jalan(2300, abaikan);
      }
    }

    async function tidur() {
      var j = G.b(0, 4, "J");
      kata("Pensilnya istirahat dulu.", true);
      wajah("tidur");
      P.x = j[0] - 40 * G.skala;
      P.y = j[1];
      P.miring = G.luas ? 90 : 84;
      gambar();
      while (!diam.matches) await jalan(2600, function (e, k) { P.pipih = 1 + Math.sin(Math.PI * 2 * k) * 0.025; }, lurus);
    }

    // atur: "tulis" atau "tidur". Memanggil dengan keadaan yang sama tidak
    // mengulang adegan.
    function atur(k, ulang) {
      if (keadaan === k && !ulang) return;
      keadaan = k;
      panggung();
      if (k === "tidur") { tidur().catch(abaikan); return; }
      if (diam.matches) {
        var r = G.b(0, 4, "R");
        P.x = r[0];
        P.y = r[1];
        P.miring = G.miring(P.x, P.y);
        gambar();
        kata("Tarik napas, lalu buang pelan-pelan.");
        return;
      }
      menulis().catch(abaikan);
    }

    // giliran: pensil melompat, lalu lingkaran dari ujungnya menutup layar.
    // Selesai saat layar tertutup; hasilnya fungsi untuk membuka lagi.
    async function giliran() {
      if (diam.matches || document.hidden) return abaikan;
      kerja++;
      clearInterval(kedip);
      wajah("senang");
      P.kedip = P.gx = P.gy = P.balik = 0;
      await lompat(26, 280);
      await lompat(26, 280);
      var k = svg.getBoundingClientRect(), z = k.height / svg.viewBox.baseVal.height, x = k.left + P.x * z, y = k.top + P.y * z;
      var tutup = document.createElement("div"), o = document.createElement("div"), pesan = document.createElement("p");
      tutup.className = "an-tutup";
      tutup.setAttribute("aria-hidden", "true");
      o.className = "an-buka";
      o.style.left = x + "px";
      o.style.top = y + "px";
      pesan.innerHTML = "<b>Giliranmu</b>Selamat mengerjakan.";
      tutup.appendChild(o);
      document.body.appendChild(tutup);
      var besar = Math.hypot(Math.max(x, window.innerWidth - x), Math.max(y, window.innerHeight - y)) / 10 + 1;
      // Lapisan ini tidak boleh tertinggal walau geraknya terputus.
      setTimeout(function () { tutup.remove(); }, 4000);
      await jalan(560, function (e) { o.style.transform = "scale(" + (0.6 + besar * e * e) + ")"; });
      tutup.appendChild(pesan);
      return function () {
        setTimeout(function () {
          tutup.classList.add("an-pudar");
          setTimeout(function () { tutup.remove(); }, 260);
        }, 700);
      };
    }

    // lebar: CSS sedang menampilkan kisi lembar jawaban, bukan kisi nama.
    function lebar() { return wadah.querySelector(".lg-lembar").offsetParent !== null; }
    function ulang() { atur(keadaan, true); }
    function ukuran() { if (keadaan && lebar() !== !!G.luas) ulang(); }
    window.addEventListener("resize", ukuran);
    diam.addListener(ulang);

    return {
      atur: atur,
      laju: function (n) { cepat = n; },
      giliran: giliran,
      henti: function () {
        kerja++;
        clearInterval(kedip);
        window.removeEventListener("resize", ukuran);
        diam.removeListener(ulang);
      },
    };
  }

  window.NalarAntre = { buka: buka };
})();
