import assert from "node:assert/strict";
import { describe, it } from "node:test";
import {
  detectPlatform,
  escYields,
  keyAction,
  repeats,
  type Action,
  type KeyLike,
  type Platform,
  type PopupTarget,
} from "./keys.ts";

/** A key event from a spec like "Ctrl+Shift+a", "Cmd+Alt+f", "F3". */
function ev(spec: string): KeyLike {
  const parts = spec.split("+");
  const key = parts.pop()!;
  const has = (m: string) => parts.includes(m);
  return {
    key: key.length === 1 && has("Alt") ? "ƒ" : key, // macOS Option turns letters into symbols
    code: key.length === 1 ? `Key${key.toUpperCase()}` : key,
    ctrlKey: has("Ctrl"),
    metaKey: has("Cmd"),
    shiftKey: has("Shift"),
    altKey: has("Alt"),
  };
}

const table: Record<Platform, Record<string, Action>> = {
  other: {
    "Ctrl+s": "save",
    "Ctrl+Shift+a": "applyAll",
    "Ctrl+Shift+y": "acceptYours",
    "Ctrl+Shift+t": "acceptTheirs",
    F7: "next",
    "Shift+F7": "prev",
    Escape: "cancel",
    F5: "refresh",
    "Ctrl+Enter": "refresh",
    "Ctrl+f": "find",
    "Ctrl+h": "replace",
    "Ctrl+r": "replace",
    F3: "findNext",
    "Shift+F3": "findPrevious",
    "Ctrl+g": "goToLine",
    "Ctrl+Shift+c": "copyDefault",
    "Ctrl+Alt+Shift+c": "copyMenu",
  },
  mac: {
    "Cmd+s": "save",
    "Cmd+Shift+a": "applyAll",
    "Cmd+Shift+y": "acceptYours",
    "Cmd+Shift+t": "acceptTheirs",
    F7: "next",
    "Shift+F7": "prev",
    Escape: "cancel",
    F5: "refresh",
    "Cmd+Enter": "refresh",
    "Cmd+f": "find",
    "Cmd+r": "replace",
    "Cmd+Alt+f": "replace",
    "Cmd+g": "findNext",
    "Cmd+Shift+g": "findPrevious",
    "Cmd+l": "goToLine",
    "Cmd+Shift+c": "copyDefault",
    "Cmd+Alt+Shift+c": "copyMenu",
  },
};

describe("keyAction", () => {
  for (const platform of ["other", "mac"] as const) {
    it(`maps every ${platform} shortcut`, () => {
      for (const [spec, action] of Object.entries(table[platform])) {
        assert.equal(keyAction(ev(spec), platform), action, spec);
      }
    });

    it(`gives each ${platform} key one action (no collisions)`, () => {
      const seen = new Map<string, string>();
      for (const spec of Object.keys(table[platform])) {
        const e = ev(spec);
        const id = `${e.ctrlKey}${e.metaKey}${e.shiftKey}${e.altKey}${e.code}`;
        assert.ok(!seen.has(id), `${spec} collides with ${seen.get(id)}`);
        seen.set(id, spec);
      }
    });
  }

  it("follows each OS for the search keys", () => {
    assert.equal(keyAction(ev("Cmd+h"), "mac"), undefined, "Cmd+H is the system's Hide");
    assert.equal(keyAction(ev("Cmd+l"), "other"), undefined);
    assert.equal(keyAction(ev("Ctrl+g"), "mac"), undefined);
    assert.equal(keyAction(ev("Ctrl+f"), "mac"), undefined);
    assert.equal(keyAction(ev("Cmd+f"), "other"), undefined);
    assert.equal(keyAction(ev("F3"), "mac"), undefined);
  });

  it("ignores extra modifiers", () => {
    assert.equal(keyAction(ev("Ctrl+Alt+f"), "other"), undefined);
    assert.equal(keyAction(ev("Ctrl+Shift+g"), "other"), undefined);
    assert.equal(keyAction(ev("Ctrl+Shift+s"), "other"), undefined);
    assert.equal(keyAction(ev("Ctrl+x"), "other"), undefined);
  });

  it("leaves Ctrl/Cmd+C to the editor (copy the selection)", () => {
    assert.equal(keyAction(ev("Ctrl+c"), "other"), undefined);
    assert.equal(keyAction(ev("Cmd+c"), "mac"), undefined);
    assert.equal(keyAction(ev("Ctrl+Alt+c"), "other"), undefined);
    assert.equal(keyAction(ev("Cmd+Shift+c"), "other"), undefined, "Windows / Linux copy with Ctrl");
    assert.equal(keyAction(ev("Ctrl+Shift+c"), "mac"), undefined, "macOS copies with Cmd");
  });

  it("keeps the older shortcuts working with either modifier", () => {
    assert.equal(keyAction(ev("Cmd+s"), "other"), "save");
    assert.equal(keyAction(ev("Ctrl+s"), "mac"), "save");
  });

  it("reads upper-case letters (Caps Lock) as the letter", () => {
    assert.equal(keyAction({ ...ev("Ctrl+f"), key: "F" }, "other"), "find");
  });
});

describe("detectPlatform", () => {
  it("recognises macOS", () => {
    assert.equal(detectPlatform({ platform: "MacIntel" }), "mac");
    assert.equal(detectPlatform({ userAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 14_0)" }), "mac");
  });
  it("treats everything else as Windows / Linux", () => {
    assert.equal(detectPlatform({ platform: "Linux x86_64" }), "other");
    assert.equal(detectPlatform({ platform: "Win32" }), "other");
    assert.equal(detectPlatform({}), "other");
  });
});

describe("repeats", () => {
  it("a held key repeats moving on, nothing else", () => {
    const moving: Action[] = ["next", "prev", "findNext", "findPrevious"];
    for (const a of moving) assert.equal(repeats(a), true, a);
    const once: Action[] = [
      "save",
      "applyAll",
      "acceptYours",
      "acceptTheirs",
      "cancel",
      "refresh",
      "find",
      "replace",
      "goToLine",
      "copyDefault",
      "copyMenu",
    ];
    for (const a of once) assert.equal(repeats(a), false, a);
  });
});

describe("escYields", () => {
  // A fake element: the selectors it is inside of, and what its pane holds.
  const at = (inside: string[], paneHolds: string[] = []): PopupTarget => ({
    closest: (sel) => {
      if (!inside.some((c) => sel.includes(c))) return null;
      return { querySelector: (q: string) => (paneHolds.some((c) => q.includes(c)) ? {} : null) };
    },
  });

  it("yields in an open menu", () => {
    assert.equal(escYields(at([".lang-menu"])), true);
    assert.equal(escYields(at([".copy-menu"])), true);
  });
  it("yields in a pane whose search panel or go-to-line dialog is open", () => {
    assert.equal(escYields(at([".cm-editor"], [".cm-search"])), true);
    assert.equal(escYields(at([".cm-editor"], [".cm-dialog"])), true);
  });
  it("does not yield in another pane, or outside the panes", () => {
    assert.equal(escYields(at([".cm-editor"])), false);
    assert.equal(escYields(at([])), false);
    assert.equal(escYields(null), false);
    assert.equal(escYields({} as PopupTarget), false); // e.g. the window itself
  });
});
