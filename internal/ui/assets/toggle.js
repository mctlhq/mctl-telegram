// prepaint.js resolves the stored theme before the first paint.
(function () {
  function focusDirectoryTrigger() {
    var buttons = document.querySelectorAll('[popovertarget="mx-apps"]');
    Array.from(buttons).find(function (button) { return button.getClientRects().length; })?.focus();
  }
  // A hidden button can blur before the breakpoint event arrives.
  document.addEventListener('focusout', function (event) {
    var target = event.target;
    if (event.relatedTarget || !(target instanceof HTMLElement) || target.getClientRects().length) return;
    if (target.matches('.mx-head [popovertarget="mx-apps"], .mx-links > a')) focusDirectoryTrigger();
  });
  window.matchMedia?.('(max-width: 960px)')?.addEventListener?.('change', function () {
    var menu = document.getElementById('mx-apps');
    if (!menu || !menu.hidePopover || !menu.matches(':popover-open')) return;
    var restore = menu.contains(document.activeElement) || document.activeElement?.matches('[popovertarget="mx-apps"]');
    menu.hidePopover();
    if (restore) focusDirectoryTrigger();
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
