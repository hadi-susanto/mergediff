import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { EditorState, Text } from "@codemirror/state";
import { Decoration } from "@codemirror/view";
import {
  charMarks,
  diffBands,
  diffLineMarks,
  diffMarks,
  diffSummary,
  mergeSummary,
  setCharMarks,
  setDiffMarks,
  shownBands,
} from "./highlight.ts";
import type { MergeChunk } from "./model.ts";

const r = (start: number, end: number) => ({ start, end });
const chunk = (kind: MergeChunk["kind"], l: [number, number], rr: [number, number]): MergeChunk => ({
  kind,
  base: r(...l),
  local: r(...l),
  remote: r(...rr),
});

describe("diffSummary", () => {
  it("counts modified, added and deleted changes", () => {
    const chunks = [
      chunk("unchanged", [0, 1], [0, 1]),
      chunk("remote", [1, 2], [1, 3]), // modified
      chunk("remote", [2, 2], [3, 4]), // added
      chunk("remote", [2, 4], [4, 4]), // deleted
    ];
    assert.equal(diffSummary(chunks), "3 changes · 1 modified · 1 added · 1 deleted");
    assert.equal(diffSummary([chunk("remote", [0, 1], [0, 2])]), "1 change · 1 modified · 0 added · 0 deleted");
    assert.equal(diffSummary([]), "No differences");
    assert.equal(diffSummary([chunk("unchanged", [0, 3], [0, 3])]), "No differences");
  });
});

describe("diffBands", () => {
  it("makes one band per changed chunk, by kind", () => {
    const chunks = [
      chunk("unchanged", [0, 4], [0, 4]),
      chunk("remote", [4, 6], [4, 7]), // modified
      chunk("unchanged", [6, 8], [7, 9]),
      chunk("remote", [8, 10], [9, 9]), // deleted
      chunk("remote", [14, 14], [13, 16]), // added
    ];
    assert.deepEqual(diffBands(chunks), [
      { kind: "modified", left: r(4, 6), right: r(4, 7) },
      { kind: "deleted", left: r(8, 10), right: r(9, 9) },
      { kind: "added", left: r(14, 14), right: r(13, 16) },
    ]);
  });

  it("keeps a chunk at line 0 and one at the end of the document", () => {
    const bands = diffBands([chunk("remote", [0, 0], [0, 2]), chunk("remote", [5, 7], [7, 7])]);
    assert.deepEqual(bands, [
      { kind: "added", left: r(0, 0), right: r(0, 2) },
      { kind: "deleted", left: r(5, 7), right: r(7, 7) },
    ]);
  });

  it("has none without changes", () => {
    assert.deepEqual(diffBands([]), []);
    assert.deepEqual(diffBands([chunk("unchanged", [0, 3], [0, 3])]), []);
  });
});

describe("shownBands", () => {
  const chunks = [chunk("remote", [1, 2], [1, 3])];

  it("shows the bands of the comparison shown", () => {
    assert.equal(shownBands(true, chunks).length, 1);
  });

  it("shows none once an edit made the comparison stale", () => {
    assert.deepEqual(shownBands(false, chunks), []);
  });
});

describe("scratch highlights", () => {
  const doc = "a\nb\nc\n";
  const chunks = [
    chunk("unchanged", [0, 1], [0, 1]),
    chunk("remote", [1, 2], [1, 2]),
    chunk("unchanged", [2, 3], [2, 3]),
  ];

  it("line marks are set by an effect and mapped through an edit", () => {
    let state = EditorState.create({ doc, extensions: [diffMarks] });
    const marks = diffLineMarks(Text.of(doc.split("\n")), chunks, "right");
    state = state.update({ effects: setDiffMarks.of(marks) }).state;
    assert.equal(state.field(diffMarks).size, 1);
    state = state.update({ selection: { anchor: 1 } }).state;
    assert.equal(state.field(diffMarks).size, 1, "selection changes keep them");
    const before = state.field(diffMarks).iter().from;
    state = state.update({ changes: { from: 0, insert: "x\n" } }).state;
    assert.equal(state.field(diffMarks).size, 1, "kept");
    assert.equal(state.field(diffMarks).iter().from, before + 2, "moved with its line");
  });

  it("character marks are mapped through an edit", () => {
    const mark = Decoration.mark({ class: "x" }).range(2, 3);
    let state = EditorState.create({ doc, extensions: [charMarks] }).update({
      effects: setCharMarks.of(Decoration.set([mark])),
    }).state;
    state = state.update({ changes: { from: 0, insert: "x" } }).state;
    assert.equal(state.field(charMarks).size, 1);
    assert.equal(state.field(charMarks).iter().from, 3);
  });
});

describe("mergeSummary", () => {
  it("counts changes, non-conflicting ones and conflicts", () => {
    const chunks = [
      chunk("unchanged", [0, 1], [0, 1]),
      chunk("local", [1, 2], [1, 1]),
      chunk("both", [2, 3], [1, 2]),
      chunk("conflict", [3, 4], [2, 3]),
    ];
    assert.equal(mergeSummary(chunks), "3 changes · 2 non-conflicting · 1 conflict");
  });

  it("says when there is nothing", () => {
    assert.equal(mergeSummary([chunk("unchanged", [0, 1], [0, 1])]), "No changes");
  });
});
