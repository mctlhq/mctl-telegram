/* @mctlhq/css 0.29.0 — apps-menu.js. */
// The Apps menu in the shared bar (.mx-head). The menu itself is a native
// popover and opens without this file; this adds what the browser leaves out:
// it closes when the page keeps the bar (a link to the page already open, Back)
// or when Tab leaves it, and keyboard focus survives the breakpoint that swaps
// the Apps button for the menu button.
//
// A classic script with no dependencies. Load it once per page, deferred, or
// import it for its side effect. It looks the bar up on every event, so it
// works for a bar rendered later, and does nothing outside a browser.
(function () {
  if (typeof document === 'undefined' || window.mxAppsMenu) return;
  window.mxAppsMenu = true;

  // The width at which ecosystem.css swaps the two buttons.
  var NARROW = '(max-width: 960px)';
  var BUTTON = '.mx-head [popovertarget]';
  var APPS = BUTTON + ', .mx-head .mx-picker *';
  var NAV = APPS + ', .mx-head .mx-links > *';

  function matches(target, selector) {
    return target instanceof Element && target.matches(selector);
  }

  function close() {
    document.querySelectorAll('.mx-head .mx-picker').forEach(function (menu) {
      if (menu.hidePopover && menu.matches(':popover-open')) menu.hidePopover();
    });
  }

  // Capture: a router may stop the event before it bubbles up here.
  document.addEventListener(
    'click',
    function (event) {
      if (event.target instanceof Element && event.target.closest('.mx-head .mx-picker a')) close();
    },
    true,
  );
  window.addEventListener('popstate', close);

  // Crossing the breakpoint hides the control in use, menu open or not. The
  // browser may drop focus from it before the query reports the change, so
  // remember it. Losing focus while still on screen is a real move away. The
  // button can also take focus before this script runs.
  var navFocused = matches(document.activeElement, NAV);
  document.addEventListener('focusin', function (event) {
    navFocused = matches(event.target, NAV);
    // Native light dismissal covers Escape and pointer clicks, but not Tab.
    if (!matches(event.target, APPS)) close();
  });
  document.addEventListener('focusout', function (event) {
    if (event.target instanceof Element && event.target.getClientRects().length) navFocused = false;
  });

  var narrow = window.matchMedia && window.matchMedia(NARROW);
  if (!narrow || !narrow.addEventListener) return;
  narrow.addEventListener('change', function () {
    var hadFocus = navFocused;
    close();
    if (!hadFocus) return;
    var button = Array.from(document.querySelectorAll(BUTTON)).find(function (item) {
      return item.getClientRects().length;
    });
    if (button) button.focus({ preventScroll: true });
  });
})();
