// prepaint.js resolves the stored theme before the first paint.
(function () {
  var root = document.documentElement;
  var modes = document.querySelectorAll('[data-mx-theme]');
  function sync() {
    modes.forEach(function (button) {
      button.setAttribute('aria-pressed', String(root.dataset.theme === button.dataset.mxTheme));
    });
  }
  modes.forEach(function (button) {
    button.addEventListener('click', function () {
      root.dataset.theme = button.dataset.mxTheme;
      try { localStorage.setItem('mctl-theme', root.dataset.theme); } catch (e) {}
      sync();
    });
  });
  sync();
})();
