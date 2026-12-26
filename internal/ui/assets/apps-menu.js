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
  // By class: an account control in the bar may open a popover of its own.
  var BUTTON = '.mx-head :is(.mx-wide, .mx-menu)[popovertarget]';
  // The panel itself can take focus too, to be scrolled from the keyboard.
  var APPS = BUTTON + ', .mx-head .mx-picker, .mx-head .mx-picker *';
  var NAV = APPS + ', .mx-head .mx-links > *';

  function matches(target, selector) {
    return target instanceof Element && target.matches(selector);
  }

  function openMenus() {
    return Array.from(document.querySelectorAll('.mx-head .mx-picker')).filter(function (menu) {
      return menu.hidePopover && menu.matches(':popover-open');
    });
  }

  function close() {
    openMenus().forEach(function (menu) {
      menu.hidePopover();
    });
  }

  // ecosystem.css pins the bar while the menu is in use, once this says that it
  // fits. A bar taller than the window must scroll, or its end stays out of
  // reach. The bar can grow at any time, so its size is watched from first use.
  var bar = null;
  var sizes = window.ResizeObserver && new ResizeObserver(fit);
  function fit() {
    if (bar) bar.toggleAttribute('data-mx-fits', bar.offsetHeight <= window.innerHeight);
  }
  function watch(target) {
    var head = target.closest('.mx-head');
    if (head !== bar) {
      bar = head;
      if (sizes) {
        sizes.disconnect();
        sizes.observe(head, { box: 'border-box' });
      }
    }
    fit();
  }
  // Safari does not focus a button on click, so focus alone is not enough.
  document.addEventListener(
    'toggle',
    function (event) {
      if (matches(event.target, '.mx-head .mx-picker')) watch(event.target);
    },
    true,
  );

  // Capture: a router may stop the event before it bubbles up here. A middle
  // click opens the link in a new tab and arrives as auxclick; a right click
  // does too, and only opens the browser's own menu.
  function follow(event) {
    if (event.button === 2 || !(event.target instanceof Element)) return;
    if (event.target.closest('.mx-head .mx-picker a')) close();
  }
  document.addEventListener('click', follow, true);
  document.addEventListener('auxclick', follow, true);
  window.addEventListener('popstate', close);
  window.addEventListener('resize', fit);

  var narrow = window.matchMedia && window.matchMedia(NARROW);
  var wasNarrow = narrow && narrow.matches;
  function crossing() {
    return narrow && narrow.matches !== wasNarrow;
  }

  // Crossing the breakpoint hides the control in use, menu open or not. The
  // browser may drop focus from it before the query reports the change, so
  // remember it. Losing focus at any other time is a real move away. The
  // button can also take focus, or open the menu, before this script runs.
  var inUse = matches(document.activeElement, NAV) ? document.activeElement : null;
  openMenus()
    .concat(inUse || [])
    .forEach(watch);
  document.addEventListener('focusin', function (event) {
    inUse = matches(event.target, NAV) ? event.target : null;
    if (inUse) watch(inUse);
    // Native light dismissal covers Escape and pointer clicks, but not Tab.
    if (!matches(event.target, APPS)) close();
  });
  // Tab can also leave the page for the browser's own controls. No focusin
  // follows then, unlike a switch to another window, which keeps the menu open.
  var tabbing = false;
  document.addEventListener(
    'keydown',
    function (event) {
      tabbing = event.key === 'Tab' && !event.ctrlKey && !event.metaKey && !event.altKey;
    },
    true,
  );
  document.addEventListener(
    'keyup',
    function () {
      tabbing = false;
    },
    true,
  );
  document.addEventListener('focusout', function (event) {
    var visible = event.target instanceof Element && event.target.getClientRects().length;
    if (visible || !crossing()) inUse = null;
    if (tabbing && !event.relatedTarget && matches(event.target, APPS)) close();
    tabbing = false;
  });

  if (!narrow || !narrow.addEventListener) return;
  narrow.addEventListener('change', function () {
    wasNarrow = narrow.matches;
    var from = inUse;
    close();
    // A control that is still visible keeps its focus, and one that a render
    // has removed no longer counts.
    if (!from || !from.isConnected || from.getClientRects().length) return;
    var button = Array.from(document.querySelectorAll(BUTTON)).find(function (item) {
      return item.getClientRects().length;
    });
    if (!button) return;
    button.focus({ preventScroll: true });
    watch(button);
    // A pinned bar already shows the button; otherwise the page has to move.
    var box = button.getBoundingClientRect();
    if (button.matches(':focus-visible') && (box.top < 0 || box.bottom > window.innerHeight)) {
      button.scrollIntoView({ block: 'nearest' });
    }
  });
})();
