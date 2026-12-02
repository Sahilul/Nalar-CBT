// csrf.js: menyisipkan token CSRF (dari <meta name="csrf-token">) ke semua
// form POST dan fetch non-GET same-origin di area admin. Server menolak
// permintaan mengubah data tanpa token (authmw.CSRF).
(function () {
  "use strict";

  var meta = document.querySelector('meta[name="csrf-token"]');
  var token = meta ? meta.getAttribute("content") || "" : "";
  if (!token) return;

  function sameOrigin(url) {
    try { return new URL(url, location.href).origin === location.origin; } catch (e) { return false; }
  }

  // Form biasa: tambahkan input _csrf bila belum ada.
  document.addEventListener("submit", function (e) {
    var f = e.target;
    if (!f || f.tagName !== "FORM") return;
    if ((f.getAttribute("method") || "get").toLowerCase() !== "post") return;
    if (!sameOrigin(f.action)) return;
    var inp = f.querySelector('input[name="_csrf"]');
    if (!inp) {
      inp = document.createElement("input");
      inp.type = "hidden";
      inp.name = "_csrf";
      f.appendChild(inp);
    }
    if (!inp.value) inp.value = token;
  }, true);

  // fetch: tambahkan header X-CSRF-Token.
  var orig = window.fetch;
  if (!orig) return;
  window.fetch = function (input, init) {
    init = init || {};
    var method = (init.method || (input && input.method) || "GET").toUpperCase();
    var url = typeof input === "string" ? input : (input && input.url) || "";
    if (method !== "GET" && method !== "HEAD" && sameOrigin(url)) {
      var h = new Headers(init.headers || (input && input.headers) || {});
      if (!h.get("X-CSRF-Token")) h.set("X-CSRF-Token", token);
      init.headers = h;
    }
    return orig.call(this, input, init);
  };
})();
