import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { filterToList, unsavedEntriesText } from "./listwindow.ts";

describe("unsavedEntriesText", () => {
  it("names one file, or lists several", () => {
    assert.equal(unsavedEntriesText(["a/b.txt"]), "a/b.txt has unsaved edits.\n\nClose anyway and discard them?");
    assert.equal(
      unsavedEntriesText(["a.txt", "b.txt"]),
      "2 files have unsaved edits:\na.txt\nb.txt\n\nClose anyway and discard all of them?",
    );
  });
});

describe("filterToList", () => {
  function press(key: string, isComposing = false): { focused: boolean; prevented: boolean } {
    const input = new EventTarget();
    let focused = false;
    filterToList(input, () => (focused = true));
    const e = new Event("keydown", { cancelable: true });
    Object.defineProperties(e, { key: { value: key }, isComposing: { value: isComposing } });
    input.dispatchEvent(e);
    return { focused, prevented: e.defaultPrevented };
  }

  it("moves to the list on ↓ or Enter", () => {
    assert.deepEqual(press("ArrowDown"), { focused: true, prevented: true });
    assert.deepEqual(press("Enter"), { focused: true, prevented: true });
  });

  it("leaves other keys and an Enter that ends an IME composition to the input", () => {
    assert.deepEqual(press("a"), { focused: false, prevented: false });
    assert.deepEqual(press("Enter", true), { focused: false, prevented: false });
  });
});
