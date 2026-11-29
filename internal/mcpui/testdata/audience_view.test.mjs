import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { setImmediate } from "node:timers/promises";
import vm from "node:vm";

const html = readFileSync(new URL("../audience.html", import.meta.url), "utf8");
const script = html.match(/<script>([\s\S]*?)<\/script>/)[1];

function node() {
  const listeners = {};
  return {
    children: [], style: {}, dataset: {}, textContent: "", className: "", title: "",
    value: "3", disabled: true, hidden: false, listeners,
    append(...items) { this.children.push(...items); },
    replaceChildren(...items) { this.children = items; },
    addEventListener(type, fn) { listeners[type] = fn; },
  };
}

function text(element) {
  return [element.textContent, ...element.children.map(text)].join(" ");
}

async function start(serverTools = true) {
  const sent = [];
  const elements = new Map();
  const document = {
    documentElement: node(),
    getElementById(id) {
      if (!elements.has(id)) elements.set(id, node());
      return elements.get(id);
    },
    createElement: node,
    querySelector: () => node(),
  };
  const parent = { postMessage(message) { sent.push(message); } };
  let receive;
  const window = { parent, addEventListener(type, fn) { if (type === "message") receive = fn; } };
  vm.runInNewContext(script, {
    document, window, setTimeout, clearTimeout, Intl,
    ResizeObserver: class { observe() {} disconnect() {} },
  });
  const deliver = (data, source = parent) => receive({ source, data: { jsonrpc: "2.0", ...data } });
  deliver({ id: sent[0].id, result: {
    protocolVersion: "2026-01-26", hostCapabilities: serverTools ? { serverTools: {} } : {}, hostContext: {},
  } });
  await setImmediate();
  const get = id => document.getElementById(id);
  const result = params => deliver({ method: "ui/notifications/tool-result", params });
  return { sent, get, deliver, result };
}

const report = {
  unit: "completed sign-ins", suppressed_below: 5, collection_started_at: "2030-02-10T08:00:00Z",
  months: [
    { month: "2030-01", status: "not_collected", partial: false, country: null, language: null },
    { month: "2030-02", status: "collected", partial: true,
      country: [{ value: "ME", count: 6 }, { value: "suppressed", count: 2 }],
      language: [{ value: "ru", count: 8 }] },
  ],
};

test("draws the latest collected month", async () => {
  const view = await start();
  view.result({ structuredContent: report });
  assert.equal(view.get("report").hidden, false);
  assert.equal(view.get("total").textContent, "8");
  assert.match(view.get("total-note").textContent, /2030-02 \(partial month\)/);
  const countries = text(view.get("countries"));
  assert.match(countries, /Montenegro \(ME\)/);
  assert.match(countries, /Values below 5, merged/);
  assert.match(countries, /75%/);
  assert.match(text(view.get("languages")), /Russian \(ru\)/);
});

test("a month before collection is not shown as zero", async () => {
  const view = await start();
  view.result({ structuredContent: report });
  view.get("month").value = "2030-01";
  view.get("month").listeners.change();
  assert.equal(view.get("total").textContent, "Not collected");
  assert.equal(view.get("panels").hidden, true);
  assert.match(text(view.get("months")), /Not collected —/);
});

for (const [name, params] of [
  ["a tool error", { isError: true }],
  ["a result without months", { structuredContent: {} }],
]) {
  test(`${name} hides the figures`, async () => {
    const view = await start();
    view.result({ structuredContent: report });
    view.result(params);
    assert.equal(view.get("report").hidden, true);
    assert.equal(view.get("status").textContent, "The report could not be read.");
  });
}

test("the range control names the length of the drawn report", async () => {
  const view = await start();
  view.result({ structuredContent: report });
  assert.equal(view.get("range").value, "2");
  assert.deepEqual(view.get("range").children.map(option => option.value), ["2", "3", "6", "12", "25"]);
  view.get("refresh").listeners.click();
  assert.equal(view.sent.at(-1).params.arguments.months, 2);
});

test("refresh calls the report tool and shows a refused call as an error", async () => {
  const view = await start();
  view.result({ structuredContent: report });
  view.get("range").value = "12";
  const done = view.get("refresh").listeners.click();
  const call = view.sent.at(-1);
  assert.equal(call.method, "tools/call");
  assert.equal(call.params.name, "get_connect_audience_report");
  assert.equal(call.params.arguments.months, 12);
  view.deliver({ id: call.id, result: { isError: true } });
  await done;
  assert.equal(view.get("report").hidden, true);
  assert.equal(view.get("refresh").disabled, false);
});

test("without server tools the controls stay disabled", async () => {
  const view = await start(false);
  assert.equal(view.get("refresh").disabled, true);
  assert.equal(view.get("range").disabled, true);
});

test("messages from another window are ignored", async () => {
  const view = await start();
  view.deliver({ method: "ui/notifications/tool-result", params: { structuredContent: report } }, {});
  assert.notEqual(view.get("total").textContent, "8");
});
