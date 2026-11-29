// Light or dark for the community pages (home, about, author pages, contribute, 404). Light is the
// default; the choice is remembered. Loaded in <head> without defer so the class is set before the
// first paint, which means no flash of the wrong theme. The app pages ignore it.
(function () {
  var d = document.documentElement;
  try { if (localStorage.getItem("lc-theme") === "dark") d.classList.add("dark"); } catch (e) {}
  function sync() {
    var b = document.querySelector(".theme-toggle");
    if (b) { b.setAttribute("aria-pressed", String(d.classList.contains("dark"))); b.hidden = !document.body.classList.contains("lux"); }
  }
  document.addEventListener("DOMContentLoaded", sync);
  document.addEventListener("click", function (e) {
    var b = e.target.closest && e.target.closest(".theme-toggle");
    if (!b) return;
    var dark = d.classList.toggle("dark");
    try { localStorage.setItem("lc-theme", dark ? "dark" : "light"); } catch (err) {}
    sync();
    document.dispatchEvent(new CustomEvent("lc-theme"));
  });
})();
