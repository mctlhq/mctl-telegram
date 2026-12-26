  // Mirror the system theme onto data-theme before paint, and follow it live:
  // the CDN sheets switch on that attribute. There is no theme switch, so a
  // previously stored mctl-theme is never read. The accent is the text color
  // (components.css) — never restore a stored mctl-accent, so a leftover
  // cyan/lime/lilac pick cannot override it.
  (function () {
    var root = document.documentElement;
    var dark = window.matchMedia('(prefers-color-scheme: dark)');
    function apply() {
      root.setAttribute('data-theme', dark.matches ? 'dark' : 'light');
    }
    apply();
    dark.addEventListener?.('change', apply);
    try {
      localStorage.removeItem('mctl-accent');
    } catch (e) {}
    root.removeAttribute('data-accent');
  })();
