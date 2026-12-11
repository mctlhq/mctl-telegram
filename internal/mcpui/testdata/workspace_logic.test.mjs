import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import vm from "node:vm";

// Loads workspace.html's script into a stub DOM and exercises its pure
// helpers: attention ordering, host style filtering and own-message
// detection. Fixtures use the synthetic personas Alice, Bob, Carol and Dana.
const html = readFileSync(new URL("../workspace.html", import.meta.url), "utf8");
const script = html.match(/<script>([\s\S]*?)<\/script>/)[1];

function load() {
  const properties = new Map();
  const documentElement = {
    dataset: {},
    style: {
      setProperty(name, value) { properties.set(name, value); },
      removeProperty(name) { properties.delete(name); },
    },
  };
  const elements = new Map();
  const document = {
    documentElement,
    getElementById(id) {
      if (!elements.has(id)) elements.set(id, { disabled: true, hidden: false, addEventListener() {} });
      return elements.get(id);
    },
    querySelectorAll: () => [],
    querySelector: () => null,
  };
  const window = { parent: { postMessage() {} }, addEventListener() {} };
  const context = vm.createContext({
    document, window, setTimeout() { return 0; }, clearTimeout() {},
    ResizeObserver: class { observe() {} disconnect() {} },
  });
  vm.runInContext(script, context);
  return { context, properties, documentElement };
}

test("needs attention puts mentions first, then unread, then recency, and skips muted and archived chats", () => {
  const { context } = load();
  const dialogs = [
    { id: "user:8511", title: "Alice", unread_count: 3, last_message_date: "2026-11-25T09:10:00Z" },
    { id: "user:4302", title: "Bob", unread_count: 3, last_message_date: "2026-11-25T09:30:00Z" },
    { id: "user:4303", title: "Carol", unread_count: 0, last_message_date: "2026-11-25T09:40:00Z" },
    { id: "channel:8522", title: "Design team", unread_count: 1, unread_mentions_count: 2, last_message_date: "2026-11-25T08:00:00Z" },
    { id: "chat:10", title: "Weekend hike", unread_count: 14, last_message_date: "2026-11-25T07:00:00Z" },
    { id: "channel:8521", title: "Release notes", unread_count: 1284, unread_mentions_count: 5, muted: true },
    { id: "channel:8524", title: "Book club", unread_count: 40, archived: true },
  ];
  assert.deepEqual(context.needsAttention(dialogs).map(row => row.title),
    ["Design team", "Weekend hike", "Bob", "Alice"]);
});

test("host styles accept only MCP Apps variable families with plain values", () => {
  const { context, properties } = load();
  context.applyStyles({ variables: {
    "--color-text-primary": "#141413",
    "--font-sans": "\"Inter\", system-ui, sans-serif",
    "--border-radius-md": "8px",
    "--t-bg": "#000000",
    "--bg": "#000000",
    "--h": "120",
    "--color-background-primary": "url(\"x.test/a.png\")",
    "--color-background-secondary": "u\\72l(\"x.test/a.png\")",
    "--color-background-tertiary": "image-set(\"x.test/a.png\" 1x)",
    "--color-text-secondary": "red; --t-fg: blue",
    "--color-text-info": 42,
  } });
  assert.deepEqual([...properties.keys()].sort(),
    ["--border-radius-md", "--color-text-primary", "--font-sans"]);
});

test("new host styles replace the old ones and a bare theme change clears them", () => {
  const { context, properties, documentElement } = load();
  context.applyContext({ theme: "light", styles: { variables: {
    "--color-text-primary": "#141413", "--color-text-info": "#c6613f",
  } } });
  assert.equal(documentElement.dataset.theme, "light");
  context.applyContext({ theme: "light", styles: { variables: { "--color-text-primary": "#000000" } } });
  assert.deepEqual([...properties.entries()], [["--color-text-primary", "#000000"]]);
  context.applyContext({ theme: "light" });
  assert.equal(properties.size, 1, "the same theme without styles keeps the host colours");
  context.applyContext({ theme: "dark" });
  assert.equal(documentElement.dataset.theme, "dark");
  assert.equal(properties.size, 0, "a theme change without styles must fall back to the app tokens");
});

test("own messages match the account's unique @username only", () => {
  const { context } = load();
  const dana = { telegram_id: 8531, username: "dana_tg", display_name: "Dana",
    connected_account: { username: "dana_tg", display_name: "Dana", connected_at: "2026-11-01T00:00:00Z" } };
  assert.equal(context.isOwnMessage({ from: "@dana_tg" }, dana), true);
  assert.equal(context.isOwnMessage({ from: "Dana" }, dana), false, "a copied display name is not the account");
  assert.equal(context.isOwnMessage({ from: "@alice" }, dana), false);
  assert.equal(context.isOwnMessage({ from: "" }, dana), false);
  const noHandle = { telegram_id: 8531, display_name: "Dana" };
  assert.equal(context.isOwnMessage({ from: "Dana" }, noHandle), false, "no username means no own bubbles");
  assert.equal(context.isOwnMessage({ from: "@dana_tg" }, undefined), false);
});
