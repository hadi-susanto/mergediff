import { EditorState, RangeSetBuilder, StateEffect, StateField, type Range, type Text } from "@codemirror/state";
import { Decoration, EditorView, type DecorationSet } from "@codemirror/view";
import { chunkField, isResolved, type Tracked } from "./chunks.ts";
import {
  sliceLines,
  splitLines,
  type CharPair,
  type CharSpan,
  type LineRange,
  type MergeChunk,
  type Side,
} from "./model.ts";
import { plural } from "./util.ts";

/** Line change category, used as a CSS class suffix. */
export type ChangeClass = "added" | "deleted" | "modified" | "conflict";

/** One decoration to place: whole lines, or a gap marker between lines. */
export interface LineMark {
  /** 1-based CodeMirror line number. */
  line: number;
  /** CSS classes. */
  cls: string;
}

/**
 * Line marks for a range of 0-based line indexes. Chunk line indexes refer
 * to the text split after each "\n"; CodeMirror line numbers are 1-based, so
 * index i is CodeMirror line i+1. An empty range gets a gap marker above the
 * line that follows it (or below the last line).
 */
function rangeMarks(range: LineRange, lineCount: number, cls: string): LineMark[] {
  if (range.end > range.start) {
    const marks: LineMark[] = [];
    for (let i = range.start; i < range.end; i++) marks.push({ line: i + 1, cls: `md-line ${cls}` });
    return marks;
  }
  if (range.start + 1 <= lineCount) return [{ line: range.start + 1, cls: `md-gap-above ${cls}` }];
  return [{ line: lineCount, cls: `md-gap-below ${cls}` }];
}

/** Builds line decorations, merging the classes of marks on the same line. */
function buildDecorations(doc: Text, marks: LineMark[]): DecorationSet {
  const byLine = new Map<number, string>();
  for (const mark of marks) {
    const prev = byLine.get(mark.line);
    byLine.set(mark.line, prev ? `${prev} ${mark.cls}` : mark.cls);
  }
  const builder = new RangeSetBuilder<Decoration>();
  for (const line of [...byLine.keys()].sort((a, b) => a - b)) {
    const from = doc.line(line).from;
    builder.add(from, from, Decoration.line({ class: byLine.get(line)! }));
  }
  return builder.finish();
}

// --- two-way diff -----------------------------------------------------------

/** Which file of a two-way diff a pane shows. */
export type DiffSide = "left" | "right";

/**
 * Classifies a diff chunk (LEFT is the chunk's local range, RIGHT its remote
 * range): lines only on the right are added, lines only on the left deleted,
 * otherwise modified.
 */
export function diffClass(chunk: MergeChunk): Exclude<ChangeClass, "conflict"> {
  if (chunk.local.end === chunk.local.start) return "added";
  if (chunk.remote.end === chunk.remote.start) return "deleted";
  return "modified";
}

/** Status-bar summary of a two-way diff. */
export function diffSummary(chunks: readonly MergeChunk[]): string {
  const counts = { added: 0, deleted: 0, modified: 0 };
  for (const c of chunks) if (c.kind !== "unchanged") counts[diffClass(c)]++;
  const changes = counts.added + counts.deleted + counts.modified;
  if (changes === 0) return "No differences";
  const word = changes === 1 ? "change" : "changes";
  return `${changes} ${word} · ${counts.modified} modified · ${counts.added} added · ${counts.deleted} deleted`;
}

/** Line decorations for one side of a two-way diff. */
export function diffLineMarks(doc: Text, chunks: readonly MergeChunk[], side: DiffSide): DecorationSet {
  const marks = chunks
    .filter((c) => c.kind !== "unchanged")
    .flatMap((c) => rangeMarks(side === "left" ? c.local : c.remote, doc.lines, `md-${diffClass(c)}`));
  return buildDecorations(doc, marks);
}

/** A band joining a changed chunk's lines on the left to its place on the right. */
export interface Band {
  kind: Exclude<ChangeClass, "conflict">;
  /** 0-based line indexes in the left text; empty (start = end) for an added chunk. */
  left: LineRange;
  /** The same in the right text; empty for a deleted chunk. */
  right: LineRange;
}

/** The bands of a two-way diff: one per changed chunk, in order. */
export function diffBands(chunks: readonly MergeChunk[]): Band[] {
  return chunks
    .filter((c) => c.kind !== "unchanged")
    .map((c) => ({ kind: diffClass(c), left: c.local, right: c.remote }));
}

/**
 * The bands to show: those of the comparison shown, none once an edit made
 * it stale (they would point at lines that moved), until the next comparison.
 */
export function shownBands(compared: boolean, chunks: readonly MergeChunk[]): Band[] {
  return compared ? diffBands(chunks) : [];
}

/** Replaces a diff pane's line highlights. */
export const setDiffMarks = StateEffect.define<DecorationSet>();

/**
 * Line highlights of a diff pane. An edit maps them, so they stay on their
 * lines until the next comparison (about 300 ms later) replaces them.
 */
export const diffMarks = StateField.define<DecorationSet>({
  create: () => Decoration.none,
  update(value, tr) {
    for (const e of tr.effects) if (e.is(setDiffMarks)) return e.value;
    return value.map(tr.changes);
  },
  provide: (field) => EditorView.decorations.from(field),
});

// --- three-way merge --------------------------------------------------------

/** Whether a chunk changes this side relative to base. */
export function changedOn(chunk: MergeChunk, side: Side): boolean {
  return chunk.kind === side || chunk.kind === "both" || chunk.kind === "conflict";
}

/**
 * Colour class of a chunk as seen from one side: conflicts are red;
 * otherwise added (base had no lines), deleted (side has no lines) or
 * modified.
 */
export function sideClass(chunk: MergeChunk, side: Side): ChangeClass {
  if (chunk.kind === "conflict") return "conflict";
  if (chunk.base.end === chunk.base.start) return "added";
  if (chunk[side].end === chunk[side].start) return "deleted";
  return "modified";
}

function stateClass(t: Tracked): string {
  return isResolved(t) ? " md-resolved" : "";
}

/** Decorations for the Local or Remote pane: the chunks that side changed. */
export function sideDecorations(doc: Text, tracked: readonly Tracked[], side: Side): DecorationSet {
  const marks = tracked
    .filter((t) => changedOn(t.chunk, side))
    .flatMap((t) => rangeMarks(t.chunk[side], doc.lines, `md-${sideClass(t.chunk, side)}${stateClass(t)}`));
  return buildDecorations(doc, marks);
}

/** Decorations for the Result pane, following the tracked chunk ranges. */
export function resultDecorations(state: EditorState): DecorationSet {
  const doc = state.doc;
  const marks: LineMark[] = [];
  for (const t of state.field(chunkField)) {
    const side: Side = t.chunk.kind === "remote" ? "remote" : "local";
    const cls = `md-${sideClass(t.chunk, side)}${stateClass(t)}`;
    if (t.to > t.from) {
      const first = doc.lineAt(t.from).number;
      const last = doc.lineAt(t.to - 1).number;
      for (let n = first; n <= last; n++) marks.push({ line: n, cls: `md-line ${cls}` });
    } else {
      marks.push({ line: doc.lineAt(t.from).number, cls: `md-gap-above ${cls}` });
    }
  }
  return buildDecorations(doc, marks);
}

/** Result-pane extension: decorations recomputed when chunks or text change. */
export const resultHighlight = EditorView.decorations.compute(["doc", chunkField], resultDecorations);

// --- character-level marks ---------------------------------------------------

/** Replaces a pane's character marks (they arrive asynchronously). */
export const setCharMarks = StateEffect.define<DecorationSet>();

/** Character-level highlights of one pane; edits map them until replaced. */
export const charMarks = StateField.define<DecorationSet>({
  create: () => Decoration.none,
  update(value, tr) {
    for (const e of tr.effects) if (e.is(setCharMarks)) return e.value;
    return value.map(tr.changes);
  },
  provide: (field) => EditorView.decorations.from(field),
});

/** A changed text inside a document: where it starts and its spans. */
export interface CharMarkInput {
  /** Offset of the chunk text's first character in the document. */
  offset: number;
  spans: readonly CharSpan[];
  kind: CharSpan["kind"];
  cls: string;
}

/** Builds mark decorations for the spans of the given kind. */
export function charMarkSet(inputs: readonly CharMarkInput[]): DecorationSet {
  const ranges: Range<Decoration>[] = [];
  for (const input of inputs) {
    for (const s of input.spans) {
      if (s.kind !== input.kind || s.end <= s.start) continue;
      ranges.push(
        Decoration.mark({ class: `md-char ${input.cls}` }).range(input.offset + s.start, input.offset + s.end),
      );
    }
  }
  return Decoration.set(ranges, true);
}

/** Document offset where 0-based line index `line` starts. */
export function lineOffset(doc: Text, line: number): number {
  return line < doc.lines ? doc.line(line + 1).from : doc.length;
}

/** A merge window's status: "N changes · N non-conflicting · N conflicts", or "No changes". */
export function mergeSummary(chunks: readonly MergeChunk[]): string {
  const conflicts = chunks.filter((c) => c.kind === "conflict").length;
  const nonConflicting = chunks.filter((c) => c.kind === "local" || c.kind === "remote" || c.kind === "both").length;
  const changes = nonConflicting + conflicts;
  if (changes === 0) return "No changes";
  return `${plural(changes, "change")} · ${nonConflicting} non-conflicting · ${plural(conflicts, "conflict")}`;
}

/**
 * The character marks of a merge's side pane (doc): the characters that
 * side changed relative to base, for chunks with lines on both; null when
 * there are none. One charDiffs call for the pane, not one per chunk.
 */
export async function sideCharMarks(
  doc: Text,
  side: Side,
  tracked: readonly Tracked[],
  base: string,
  text: string,
  charDiffs: (pairs: CharPair[]) => Promise<CharSpan[][]>,
): Promise<DecorationSet | null> {
  const marked = tracked.filter(
    (t) => changedOn(t.chunk, side) && sideClass(t.chunk, side) !== "added" && sideClass(t.chunk, side) !== "deleted",
  );
  if (marked.length === 0) return null;
  const baseLines = splitLines(base);
  const sideLines = splitLines(text);
  const results = await charDiffs(
    marked.map((t) => ({ left: sliceLines(baseLines, t.chunk.base), right: sliceLines(sideLines, t.chunk[side]) })),
  );
  return charMarkSet(
    marked.map((t, i) => ({
      offset: lineOffset(doc, t.chunk[side].start),
      spans: results[i] ?? [],
      kind: "insert",
      cls: `md-char-${sideClass(t.chunk, side)}`,
    })),
  );
}
