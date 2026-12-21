import assert from "node:assert/strict";
import test from "node:test";
import { createInput } from "./input.ts";

function keyboardHarness(run) {
  const previousDocument = globalThis.document;
  const previousWindow = globalThis.window;
  const previousHTMLElement = globalThis.HTMLElement;
  const handlers = new Map();
  let poll;
  class FakeHTMLElement {
    constructor(tagName) { this.tagName = tagName; this.isContentEditable = false; }
  }
  globalThis.HTMLElement = FakeHTMLElement;
  globalThis.document = {
    addEventListener: (name, handler) => handlers.set(name, handler),
    removeEventListener: (name) => handlers.delete(name),
  };
  globalThis.window = {
    addEventListener: (name, handler) => handlers.set(`window:${name}`, handler),
    removeEventListener: (name) => handlers.delete(`window:${name}`),
    setInterval: (handler) => { poll = handler; return 1; },
    clearInterval: () => {},
  };
  const key = (type, keyName, target = null) => handlers.get(type)?.({
    key: keyName,
    code: keyName === " " ? "Space" : keyName,
    repeat: false,
    target,
  });
  try { run({ key, poll: () => poll?.(), FakeHTMLElement }); }
  finally {
    globalThis.document = previousDocument;
    globalThis.window = previousWindow;
    globalThis.HTMLElement = previousHTMLElement;
  }
}

test("keyboard taps between poll ticks emit once", () => {
  keyboardHarness(({ key, poll }) => {
    const actions = [];
    const input = createInput({ gamepad: false, onAction: (action) => actions.push(action) });
    key("keydown", "ArrowRight");
    key("keyup", "ArrowRight");
    poll();
    assert.deepEqual(actions, ["right"]);
    input.stop();
  });
});

test("keyboard events in typing controls stay suppressed", () => {
  keyboardHarness(({ key, poll, FakeHTMLElement }) => {
    const actions = [];
    const input = createInput({ gamepad: false, onAction: (action) => actions.push(action) });
    const target = new FakeHTMLElement("INPUT");
    key("keydown", "ArrowRight", target);
    key("keyup", "ArrowRight", target);
    poll();
    assert.deepEqual(actions, []);
    input.stop();
  });
});
