// Run with node --test internal/ui/assets/guide.test.cjs. No live requests.
const test = require('node:test');
const assert = require('node:assert/strict');
const { readFileSync } = require('node:fs');
const { join } = require('node:path');
const vm = require('node:vm');
const source = readFileSync(join(__dirname, 'landing.js'), 'utf8');

function browser(origin = 'https://tg.mctl.ai') {
  const events = [];
  const element = () => ({
    append() {}, setAttribute() {}, after() {},
    addEventListener(type, handler) { this[type] = handler; }
  });
  const button = { ...element(), dataset: { url: origin + '/mcp' }, closest: element };
  let toggle;
  const document = {
    cookie: '', referrer: 'https://www.google.com/search?q=private',
    getElementById: id => id === 'copy-mcp-url' ? button : null,
    createElement(tag) { return tag === 'input' ? (toggle = element()) : element(); },
    addEventListener() {}
  };
  const window = {
    crypto: require("node:crypto").webcrypto,
    umami: { track(f) { events.push(f({ website: 'test', url: '/?private' })); } },
    addEventListener() {}
  };
  const navigator = { clipboard: { writeText: async () => {} } };
  vm.runInNewContext(source, { document, window, navigator, URL, location: new URL('/docs/claude', origin),
    setTimeout() {}, clearTimeout() {} });
  const tick = () => new Promise(resolve => setImmediate(resolve));
  return { events, document, navigator, toggle, window, async copy() { button.click(); await tick(); },
    change(on) { toggle.checked = on; toggle.change(); } };
}

test('guide events require consent and carry only bounded setup details', async () => {
  const b = browser();
  await b.copy();
  assert.deepEqual(b.events, []);
  b.change(true);
  assert.match(b.document.cookie, /^__Host-mctl_tg_guide=claude\.google\.[a-f0-9]{32}; Path=\/; Secure; SameSite=Lax; Max-Age=1800$/);
  await b.copy();
  b.change(false);
  await b.copy();
  assert.deepEqual(b.events.map(e => e.name), ['guide-view', 'guide-copy']);
  assert.equal(b.events[1].data.source, 'google');
  assert.equal(b.events[1].url, '/docs/claude');
  assert(!JSON.stringify(b.events).includes('private'));
});

test('a different tab withdrawing during the clipboard operation cancels the event', async () => {
  const b = browser();
  b.change(true);
  b.navigator.clipboard.writeText = async () => { b.document.cookie = ''; };
  await b.copy();
  assert.deepEqual(b.events.map(e => e.name), ['guide-view']);
});

test('preview and blocked cookie storage keep copying usable without events', async () => {
  const preview = browser('https://tg-preview.mctl.ai');
  assert.equal(preview.toggle, undefined);
  await preview.copy();
  assert.deepEqual(preview.events, []);
  const b = browser();
  Object.defineProperty(b.document, 'cookie', { get() { throw Error('blocked'); }, set() { throw Error('blocked'); } });
  b.change(true);
  await b.copy();
  assert.deepEqual(b.events, []);
});

test('a late tracker records one view before the first copy, independent of clock skew', async () => {
  const b = browser();
  const tracker = b.window.umami;
  delete b.window.umami;
  b.change(true);
  assert.deepEqual(b.events, []);
  b.window.umami = tracker;
  await b.copy();
  assert.deepEqual(b.events.map(e => e.name), ['guide-view', 'guide-copy']);
  b.document.cookie = '';
  await b.copy();
  assert.equal(b.events.length, 2);
  assert.equal(b.toggle.checked, false);
});
