import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { history, undo } from "@codemirror/commands";
import { replaceAll, search, SearchQuery, setSearchQuery } from "@codemirror/search";
import { EditorState, type TransactionSpec } from "@codemirror/state";
import type { EditorView } from "@codemirror/view";
import { chunkField, chunkTracking, initialResult } from "./chunks.ts";
import type { MergeChunk } from "./model.ts";

// Replace all in the merge Result is an ordinary transaction: chunk ranges
// map through it like typing, and one undo reverts all of it.

const r = (start: number, end: number) => ({ start, end });
const base = "a\nfoo\nb\nfoo\nc\n";
const local = "a\nx\nb\nfoo\nc\n";
const remote = "a\nfoo\nb\ny\nc\n";
const chunks: MergeChunk[] = [
  { kind: "unchanged", base: r(0, 1), local: r(0, 1), remote: r(0, 1) },
  { kind: "local", base: r(1, 2), local: r(1, 2), remote: r(1, 2) },
  { kind: "unchanged", base: r(2, 3), local: r(2, 3), remote: r(2, 3) },
  { kind: "remote", base: r(3, 4), local: r(3, 4), remote: r(3, 4) },
  { kind: "unchanged", base: r(4, 5), local: r(4, 5), remote: r(4, 5) },
];

/** Enough of an EditorView for search commands: state and dispatch. */
function fakeView(state: EditorState) {
  const view = {
    state,
    dispatch(...specs: TransactionSpec[]) {
      view.state = view.state.update(...specs).state;
    },
  };
  return view;
}

function resultEditor() {
  const init = initialResult(chunks, base, local, remote, false);
  const state = EditorState.create({
    doc: init.doc,
    extensions: [history(), EditorState.lineSeparator.of("\n"), search(), chunkTracking(init.tracked)],
  });
  return fakeView(state);
}

describe("replace all in the merge Result", () => {
  it("keeps chunk ranges on their text", () => {
    const view = resultEditor();
    view.dispatch({ effects: setSearchQuery.of(new SearchQuery({ search: "foo", replace: "longer bar" })) });
    assert.ok(replaceAll(view as unknown as EditorView));
    assert.equal(view.state.doc.toString(), "a\nlonger bar\nb\nlonger bar\nc\n");
    const texts = view.state.field(chunkField).map((t) => view.state.sliceDoc(t.from, t.to));
    assert.deepEqual(texts, ["longer bar\n", "longer bar\n"]);
  });

  it("is one undo step", () => {
    const view = resultEditor();
    view.dispatch({ effects: setSearchQuery.of(new SearchQuery({ search: "foo", replace: "z" })) });
    assert.ok(replaceAll(view as unknown as EditorView));
    assert.ok(undo({ state: view.state, dispatch: (tr) => (view.state = tr.state) }));
    assert.equal(view.state.doc.toString(), base);
    const texts = view.state.field(chunkField).map((t) => view.state.sliceDoc(t.from, t.to));
    assert.deepEqual(texts, ["foo\n", "foo\n"]);
  });

  it("is refused in a read-only pane", () => {
    const view = fakeView(
      EditorState.create({ doc: base, extensions: [search(), EditorState.readOnly.of(true)] }),
    );
    view.dispatch({ effects: setSearchQuery.of(new SearchQuery({ search: "foo", replace: "z" })) });
    assert.equal(replaceAll(view as unknown as EditorView), false);
    assert.equal(view.state.doc.toString(), base);
  });
});
