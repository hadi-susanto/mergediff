import { ChangeSet, Text } from "@codemirror/state";
import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { initialResult } from "./chunks.ts";
import type { MergeChunk } from "./model.ts";
import { landing, landingLast, mapLines, step, targets } from "./nav.ts";

describe("step", () => {
  const starts = [10, 20, 30];
  it("finds the next start strictly after pos", () => {
    assert.equal(step(starts, 0, 1), 0);
    assert.equal(step(starts, 10, 1), 1); // on a chunk: go to the following one
    assert.equal(step(starts, 15, 1), 1);
    assert.equal(step(starts, 30, 1), -1);
  });
  it("finds the previous start strictly before pos", () => {
    assert.equal(step(starts, 35, -1), 2);
    assert.equal(step(starts, 30, -1), 1);
    assert.equal(step(starts, 25, -1), 1); // inside a chunk: go to its start
    assert.equal(step(starts, 10, -1), -1);
  });
  it("handles no chunks", () => {
    assert.equal(step([], 5, 1), -1);
    assert.equal(step([], 5, -1), -1);
  });
});

describe("targets", () => {
  const r = (start: number, end: number) => ({ start, end });
  const chunks: MergeChunk[] = [
    { kind: "local", base: r(0, 1), local: r(0, 1), remote: r(0, 1) },
    { kind: "unchanged", base: r(1, 2), local: r(1, 2), remote: r(1, 2) },
    { kind: "conflict", base: r(2, 3), local: r(2, 3), remote: r(2, 3) },
    { kind: "unchanged", base: r(3, 4), local: r(3, 4), remote: r(3, 4) },
    { kind: "conflict", base: r(4, 5), local: r(4, 5), remote: r(4, 5) },
  ];
  const { tracked } = initialResult(chunks, "a\nb\nc\nd\ne\n", "A\nb\nC\nd\nE\n", "a\nb\nX\nd\nY\n", false);

  it("changes are every tracked chunk", () => {
    assert.deepEqual(targets(tracked, "change"), [0, 1, 2]);
  });
  it("conflicts are the unresolved conflict chunks", () => {
    assert.deepEqual(targets(tracked, "conflict"), [1, 2]);
    const resolved = tracked.map((t, i) =>
      i === 1 ? { ...t, local: "applied" as const, remote: "ignored" as const } : t,
    );
    assert.deepEqual(targets(resolved, "conflict"), [2]);
  });
});

describe("landing", () => {
  const r = (start: number, end: number) => ({ start, end });
  const chunk = (kind: MergeChunk["kind"], line: number): MergeChunk => ({
    kind,
    base: r(line, line + 1),
    local: r(line, line + 1),
    remote: r(line, line + 1),
  });
  const base = "a\nb\nc\nd\ne\n";
  const track = (chunks: MergeChunk[]) =>
    initialResult(chunks, base, "A\nb\nC\nd\nE\n", "a\nB\nX\nd\nY\n", false).tracked;

  it("is the first unresolved conflict, after non-conflicting chunks", () => {
    const tracked = track([
      chunk("local", 0),
      chunk("remote", 1),
      chunk("conflict", 2),
      chunk("unchanged", 3),
      chunk("conflict", 4),
    ]);
    assert.equal(landing(tracked), 2);
  });
  it("is the first change when no conflict is left", () => {
    const tracked = track([chunk("local", 0), chunk("unchanged", 1), chunk("conflict", 2), chunk("unchanged", 3)]);
    const resolved = tracked.map((t) =>
      t.chunk.kind === "conflict" ? { ...t, local: "applied" as const, remote: "ignored" as const } : t,
    );
    assert.equal(landing(resolved), 0);
  });
  it("lands on a chunk at line 0", () => {
    assert.equal(landing(track([chunk("conflict", 0), chunk("unchanged", 1)])), 0);
  });
  it("is -1 without changes", () => {
    assert.equal(landing(track([{ kind: "unchanged", base: r(0, 5), local: r(0, 5), remote: r(0, 5) }])), -1);
    assert.equal(landing([]), -1);
  });
});

describe("landingLast", () => {
  const r = (start: number, end: number) => ({ start, end });
  const chunk = (kind: MergeChunk["kind"], line: number): MergeChunk => ({
    kind,
    base: r(line, line + 1),
    local: r(line, line + 1),
    remote: r(line, line + 1),
  });
  const track = (chunks: MergeChunk[]) =>
    initialResult(chunks, "a\nb\nc\nd\ne\n", "A\nb\nC\nd\nE\n", "a\nB\nX\nd\nY\n", false).tracked;

  it("is the last unresolved conflict, before non-conflicting chunks", () => {
    assert.equal(landingLast(track([chunk("conflict", 0), chunk("conflict", 2), chunk("local", 4)])), 1);
  });
  it("is the last change without conflicts", () => {
    assert.equal(landingLast(track([chunk("local", 0), chunk("remote", 2)])), 1);
  });
  it("is -1 without changes", () => {
    assert.equal(landingLast([]), -1);
  });
});

describe("mapLines", () => {
  const doc = Text.of(["a", "b", "c", "d", "e"]);
  const through = (spec: { from: number; to?: number; insert?: string }) => {
    const changes = ChangeSet.of(spec, doc.length);
    return mapLines([1, 3], doc, changes.apply(doc), changes);
  };
  it("lines move with text inserted above them", () => {
    assert.deepEqual(through({ from: 0, insert: "new\nnew\n" }), [3, 5]);
  });
  it("text typed inside a line keeps it in place", () => {
    assert.deepEqual(through({ from: doc.line(2).from + 1, insert: "xyz" }), [1, 3]);
  });
  it("deleted lines above pull them up", () => {
    assert.deepEqual(through({ from: 0, to: doc.line(2).from }), [0, 2]);
  });
  it("lines whose text is deleted run together, kept once", () => {
    assert.deepEqual(through({ from: doc.line(2).from, to: doc.line(5).from }), [1]);
  });
});
