// Copy MCP URL button.
var copyBtn = document.getElementById('copy-mcp-url');
// Optional guide events only. The sign-in and account pages never load this file.
var guideEvents = (function () {
  var noop = function () {};
  var path = location.pathname;
  var page = { '/': 'home', '/docs': 'docs', '/docs/claude': 'claude', '/docs/chatgpt': 'chatgpt' }[path];
  if (!page || !copyBtn || location.origin !== 'https://tg.mctl.ai') return function () { return noop; };
  var key = '__Host-mctl_tg_guide=';
  var source = 'unknown';
  try {
    var ref = new URL(document.referrer);
    if (ref.origin !== location.origin && /^https?:$/.test(ref.protocol)) {
      // Exact search domains from https://www.google.com/supported_domains.
      // Do not match lookalikes, arbitrary subdomains or URL parameters.
      var suffixes = (
        'ad ae al am as at az ba be bf bg bi bj bs bt by ca cat cd cf cg ch ci cl cm cn co.ao co.bw ' +
        'co.ck co.cr co.id co.il co.in co.jp co.ke co.kr co.ls co.ma co.mz co.nz co.th co.tz co.ug ' +
        'co.uk co.uz co.ve co.vi co.za co.zm co.zw com com.af com.ag com.ar com.au com.bd com.bh ' +
        'com.bn com.bo com.br com.bz com.co com.cu com.cy com.do com.ec com.eg com.et com.fj com.gh ' +
        'com.gi com.gt com.hk com.jm com.kh com.kw com.lb com.ly com.mm com.mt com.mx com.my com.na ' +
        'com.ng com.ni com.np com.om com.pa com.pe com.pg com.ph com.pk com.pr com.py com.qa com.sa ' +
        'com.sb com.sg com.sl com.sv com.tj com.tr com.tw com.ua com.uy com.vc com.vn cv cz de dj dk ' +
        'dm dz ee es fi fm fr ga ge gg gl gm gr gy hn hr ht hu ie im iq is it je jo kg ki kz la li lk ' +
        'lt lu lv md me mg mk ml mn mu mv mw ne nl no nr nu pl pn ps pt ro rs ru rw sc se sh si sk sm ' +
        'sn so sr st td tg tl tm tn to tt vu ws'
      ).split(' ');
      var host = ref.hostname.replace(/\.$/, '').replace(/^www\./, '');
      source = host.startsWith('google.') && suffixes.includes(host.slice(7)) ? 'google' : 'other';
    }
  } catch (_) { /* Missing or suppressed referrer. */ }

  var panel = document.createElement('p');
  panel.className = 'meta';
  var label = document.createElement('label');
  var toggle = document.createElement('input');
  toggle.type = 'checkbox';
  toggle.id = 'guide-consent';
  toggle.autocomplete = 'off';
  label.append(toggle, ' Share guide views, copy actions and setup links for 30 minutes. If I sign up in this browser, save the guide and source category with my account. ');
  var details = document.createElement('a');
  details.href = '/privacy#website-analytics';
  details.textContent = 'Privacy';
  var note = document.createElement('span');
  note.setAttribute('role', 'status');
  panel.append(label, details, note);
  var target = copyBtn.closest('.mx-hero-actions') || copyBtn.parentElement;
  target.after(panel);

  function current() {
    var items = document.cookie.split(/;\s*/).filter(function (c) { return c.indexOf(key) === 0; });
    if (items.length !== 1) return '';
    var value = items[0].slice(key.length);
    return /^(home|docs|claude|chatgpt)\.(google|other|unknown)\.[a-f0-9]{32}$/.test(value) ? value : '';
  }
  var view;
  var timer;
  function active(choice) {
    try { return !!choice && toggle.checked && choice === current(); }
    catch (_) { return false; }
  }
  function payload(defaults, event, choice) {
    return { website: defaults.website, hostname: location.hostname, url: path,
      name: 'guide-' + event, data: { guide: page, source: choice.split('.')[1] } };
  }

  // Umami swallows transport failures. Use its before-send hook (after
  // opt-out checks) to obtain an acknowledgement for the guide view only.
  // Return null to suppress the SDK's duplicate send. All other events,
  // including standard page views, retain the default transport.
  window.mctlBeforeSend = function (type, data) {
    var attempt = view;
    if (!attempt || !data || data !== attempt.payload) return data;
    if (!active(attempt.choice)) return null;
    var session = window.umami.getSession();
    var headers = { 'Content-Type': 'application/json',
      'x-umami-website-id': data.website, 'x-umami-hostname': location.hostname };
    if (session.cache) headers['x-umami-cache'] = session.cache;
    attempt.receipt = window.fetch('https://stats.mctl.ai/api/send', {
      method: 'POST', headers: headers, credentials: 'omit', keepalive: true,
      referrerPolicy: 'no-referrer', signal: AbortSignal.timeout(5000),
      body: JSON.stringify({ type: type, payload: data })
    }).then(async function (response) {
      return response.ok && !(await response.json()).disabled;
    }).catch(function () { return false; });
    return null;
  };
  async function sendView(attempt) {
    try {
      await window.umami.track(function (defaults) {
        attempt.payload = payload(defaults, 'view', attempt.choice);
        return attempt.payload;
      });
      if (await attempt.receipt && active(attempt.choice) && view === attempt) return true;
    } catch (_) { /* Retry on the next sync if consent is still current. */ }
    if (view === attempt) view = null;
    return false;
  }
  function sync() {
    clearTimeout(timer);
    try {
      var choice = current();
      toggle.checked = !!choice;
      if (!choice) { view = null; return; }
      timer = setTimeout(sync, 15000);
      if (document.hidden || !window.umami) return;
      if (!view || view.choice !== choice) {
        view = { choice: choice };
        view.ready = sendView(view);
      }
      return view;
    } catch (_) { toggle.checked = false; }
  }
  async function send(event, attempt) {
    try {
      if (!attempt || !await attempt.ready || attempt !== view || !active(attempt.choice)) return;
      await window.umami.track(function (defaults) { return payload(defaults, event, attempt.choice); });
    } catch (_) { /* Optional analytics never blocks setup. */ }
  }
  toggle.addEventListener('change', function () {
    var enabled = toggle.checked;
    var choice = '';
    var ok = false;
    try {
      if (enabled) choice = page + '.' + source + '.' + window.crypto.randomUUID().replace(/-/g, '');
      document.cookie = key + choice + '; Path=/; Secure; SameSite=Lax; Max-Age=' + (enabled ? 1800 : 0);
      ok = current() === choice;
    } catch (_) { /* Report blocked storage to the user. */ }
    sync();
    note.textContent = ok ? (enabled ? '' : ' Future guide tracking is off. Saved registrations are unchanged.') :
      ' Could not update your choice. Check your browser cookies.';
  });
  window.addEventListener('load', sync);
  window.addEventListener('pageshow', sync);
  window.addEventListener('focus', sync);
  document.addEventListener('visibilitychange', sync);
  function trackSetupLink(e) {
    if (e.type === 'auxclick' && e.button !== 1) return;
    var link = e.target.closest && e.target.closest('a');
    if (!link || !e.isTrusted) return;
    if (link.origin === 'https://claude.ai') send('open-claude', sync());
    if (link.origin === 'https://chatgpt.com') send('open-chatgpt', sync());
  }
  document.addEventListener('click', trackSetupLink);
  document.addEventListener('auxclick', trackSetupLink);
  sync();
  // Capture the choice before the async clipboard operation. Recheck it
  // after completion, even when another tab has changed it in between.
  return function () {
    var attempt = sync();
    return function (event) { send(event, attempt); };
  };
})();

if (copyBtn) {
  var label = copyBtn.textContent;
  var restoreLabel;
  function flash(text) {
    clearTimeout(restoreLabel);
    copyBtn.textContent = text;
    restoreLabel = setTimeout(function () { copyBtn.textContent = label; }, 2000);
  }
  function selectURL() {
    var range = document.createRange();
    range.selectNodeContents(copyBtn.parentNode.querySelector('code'));
    var selection = window.getSelection();
    if (selection) {
      selection.removeAllRanges();
      selection.addRange(range);
    }
    flash('Press copy');
  }
  copyBtn.addEventListener('click', function () {
    var record = guideEvents();
    function manual() { selectURL(); record('manual-intent'); }
    if (!navigator.clipboard) return manual();
    navigator.clipboard.writeText(copyBtn.dataset.url).then(function () {
      flash('Copied!');
      record('copy');
    }).catch(manual);
  });
}

// Usage line refresh: once a minute while the tab is visible, re-read
// /api/stats (same origin, allowed by connect-src 'self') and rewrite the
// two values in place. Any failure leaves the server-rendered numbers as
// they are. Grouping matches ui.FormatCount ("57,339"); tool calls are shown
// in full thousands, as ui.FormatCompact does ("176k").
var strip = document.getElementById('stats');
if (strip && window.fetch) {
  var fmt = function (n) { return String(n).replace(/\B(?=(\d{3})+(?!\d))/g, ','); };
  var compact = function (n) { return n >= 1000 ? Math.floor(n / 1000) + 'k' : String(n); };
  var refresh = function () {
    if (document.visibilityState === 'hidden') return;
    fetch('/api/stats', { cache: 'no-store', credentials: 'omit' }).then(function (r) {
      if (!r.ok) return null;
      return r.json();
    }).then(function (s) {
      if (!s) return;
      var els = strip.querySelectorAll('[data-stat]');
      for (var i = 0; i < els.length; i++) {
        var key = els[i].getAttribute('data-stat');
        var v = s[key];
        if (typeof v === 'number') els[i].textContent = key === 'tool_calls_total' ? compact(v) : fmt(v);
      }
    }).catch(function () {});
  };
  setInterval(refresh, 60000);
  document.addEventListener('visibilitychange', function () {
    if (document.visibilityState === 'visible') refresh();
  });
}

// Connect tabs. Without this script every panel is visible under its own
// heading. With it the headings become a tablist: click, arrow keys, and the
// old anchors (#claude, #connect, #chatgpt) pick the tab.
(function () {
  var root = document.getElementById('connect-tabs');
  if (!root) return;
  var list = root.querySelector('[role="tablist"]');
  var tabs = Array.prototype.slice.call(root.querySelectorAll('[role="tab"]'));
  if (!list || !tabs.length) return;
  var ids = { claude: 'panel-claude', code: 'panel-code', chatgpt: 'chatgpt', other: 'panel-other' };
  var hashes = { claude: 'claude', connect: 'other', chatgpt: 'chatgpt', code: 'code', other: 'other' };
  var show = function (name, focus) {
    tabs.forEach(function (t) {
      var on = t.getAttribute('data-tab') === name;
      t.setAttribute('aria-selected', on ? 'true' : 'false');
      t.tabIndex = on ? 0 : -1;
      if (on && focus) t.focus();
      document.getElementById(ids[t.getAttribute('data-tab')]).hidden = !on;
    });
  };
  root.classList.add('js-tabs');
  list.hidden = false;
  tabs.forEach(function (t, i) {
    t.addEventListener('click', function () { show(t.getAttribute('data-tab')); });
    t.addEventListener('keydown', function (e) {
      var d = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : 0;
      if (!d) return;
      e.preventDefault();
      show(tabs[(i + d + tabs.length) % tabs.length].getAttribute('data-tab'), true);
    });
  });
  var fromHash = function () {
    var name = hashes[(location.hash || '').replace('#', '')];
    return name || null;
  };
  window.addEventListener('hashchange', function () { var n = fromHash(); if (n) show(n); });
  show(fromHash() || 'claude');
})();
