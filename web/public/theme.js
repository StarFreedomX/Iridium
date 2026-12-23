// The theme before the first paint (a file, not inline: the page's CSP allows only its own scripts):
// ?theme=, then this device's choice, then the system's. The browser's bar (theme-color) in the
// page's paper, by the theme chosen rather than the system's (me.tsx applyTheme keeps it so).
(function () {
  var q = new URLSearchParams(location.search).get("theme");
  var s = null;
  try {
    // From the desktop app (?theme=): what was chosen there, kept here as this device's choice.
    if (q === "auto") localStorage.removeItem("theme");
    else if (q === "dark" || q === "light") localStorage.setItem("theme", q);
    s = localStorage.getItem("theme");
  } catch (e) {}
  var pick = q || s || "auto";
  var dark = pick === "dark" || (pick === "auto" && matchMedia("(prefers-color-scheme: dark)").matches);
  document.documentElement.dataset.theme = dark ? "dark" : "light";
  document.querySelectorAll('meta[name="theme-color"]').forEach(function (m) {
    m.removeAttribute("media");
    m.content = dark ? "#121212" : "#fdfdfd";
  });
})();
// The page opens on the home page: its files asked for with the page's first ones, not after them.
if (!/^#\/s\//.test(location.hash))
  ((document.querySelector('meta[name="home"]') || {}).content || "").split(" ").forEach(function (f) {
    if (!f) return;
    var l = document.createElement("link");
    l.rel = /\.css$/.test(f) ? "prefetch" : "modulepreload";
    l.href = f;
    document.head.appendChild(l);
  });
// Come to from another of our pages (the login page): that one's last picture stays over this page till it says it is
// whole (src/arrive.ts), a second and a half at most, then fades.
(function () {
  var root = document.documentElement, whole = false, go = null;
  addEventListener("ir-arrived", function () {
    whole = true;
    if (go) go();
  });
  addEventListener("pagereveal", function (e) {
    var turn = e.viewTransition;
    if (!turn) return;
    root.dataset.arriving = "";
    turn.finished.finally(function () { delete root.dataset.arriving; });
    turn.ready.then(function () {
      var fade = root.animate({ opacity: [1, 0] }, { duration: 280, easing: "ease", fill: "both", pseudoElement: "::view-transition-old(root)" });
      if (whole) return;
      fade.pause();
      go = function () { fade.play(); };
      setTimeout(go, 1500);
    }, function () {});
  });
})();
