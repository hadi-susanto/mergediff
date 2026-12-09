import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { unsavedEntriesText } from "./listwindow.ts";

describe("unsavedEntriesText", () => {
  it("names one file, or lists several", () => {
    assert.equal(unsavedEntriesText(["a/b.txt"]), "a/b.txt has unsaved edits.\n\nClose anyway and discard them?");
    assert.equal(
      unsavedEntriesText(["a.txt", "b.txt"]),
      "2 files have unsaved edits:\na.txt\nb.txt\n\nClose anyway and discard all of them?",
    );
  });
});
