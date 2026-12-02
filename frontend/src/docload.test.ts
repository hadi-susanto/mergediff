import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { undo, undoDepth } from "@codemirror/commands";
import { EditorState } from "@codemirror/state";
import { editableHistory, loadSpecs } from "./docload.ts";

describe("loadSpecs", () => {
  it("replaces the text and starts the undo history afresh", () => {
    let state = EditorState.create({ doc: "old\n", extensions: [editableHistory()] });
    const type = (insert: string) => {
      state = state.update({ changes: { from: state.doc.length, insert }, userEvent: "input.type" }).state;
    };
    type("edit");
    assert.equal(undoDepth(state), 1);
    for (const spec of loadSpecs(state.doc, "new\ntext\n")) state = state.update(spec).state;
    assert.equal(state.doc.toString(), "new\ntext\n");
    assert.equal(undoDepth(state), 0, "the old file's edits are gone");
    assert.equal(undo({ state, dispatch: (tr) => (state = tr.state) }), false, "nothing to undo");

    type("!");
    assert.equal(undoDepth(state), 1, "history works again");
    undo({ state, dispatch: (tr) => (state = tr.state) });
    assert.equal(state.doc.toString(), "new\ntext\n", "undo stops at the loaded text");
  });
});
