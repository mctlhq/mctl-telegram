// prepaint.js resolves the stored theme before the first paint.
(function () {
  // The native return-focus target disappears when the header switches layout.
  if (window.matchMedia) window.matchMedia('(max-width: 960px)').addEventListener?.('change', function () {
    var menu = document.getElementById('mx-apps');
    if (!menu || !menu.hidePopover || !menu.matches(':popover-open')) return;
    menu.hidePopover();
    var buttons = document.querySelectorAll('[popovertarget="mx-apps"]');
    Array.from(buttons).find(function (button) { return button.getClientRects().length; })?.focus();
  });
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
