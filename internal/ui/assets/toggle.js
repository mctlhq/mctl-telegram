// prepaint.js resolves the stored theme before the first paint.
(function () {
  // Native popovers light-dismiss on pointer clicks and Escape, but not Tab.
  document.addEventListener('focusin', function (event) {
    var menu = document.getElementById('mx-apps');
    if (!menu || !menu.hidePopover || menu.contains(event.target)) return;
    if (event.target.popoverTargetElement === menu) return;
    if (menu.matches(':popover-open')) menu.hidePopover();
  });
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
