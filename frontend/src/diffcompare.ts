// The comparison behind a two-pane diff (diffview.ts): the chunks shown,
// their line and character highlights, comparing again as the user types
// (recompare.ts) and the chunk-aligned scroll sync.

import type { Text } from "@codemirror/state";
import type { EditorView } from "@codemirror/view";
import { diffSegments, lineIndexCount } from "./alignment.ts";
import {
  charMarkSet,
  diffClass,
  diffLineMarks,
  diffSummary,
  lineOffset,
  setCharMarks,
  setDiffMarks,
  type CharMarkInput,
  type DiffSide,
} from "./highlight.ts";
import { sliceLines, splitLines, type CharPair, type CharSpan, type MergeChunk } from "./model.ts";
import { browserClock, Recompare } from "./recompare.ts";
import { ScrollSync } from "./scrollsync.ts";
import { errorMessage } from "./util.ts";

/** The status once automatic comparing stopped. */
export const MANUAL_HINT = "Large diff: press F5 to compare";

const SIDES: readonly DiffSide[] = ["left", "right"];

export interface ComparisonOptions {
  /** Compares the two texts again; editable kinds only. */
  compare?(left: string, right: string): Promise<MergeChunk[]>;
  /** The character differences of each pair, in one call. */
  charDiffs(pairs: CharPair[]): Promise<CharSpan[][]>;
  status(text: string): void;
  /** A comparison is shown: the right-pane first lines of its changes. */
  shown(starts: number[]): void;
  /** What the panes show of the comparison changed (shown, or stale after an edit): redraw the connectors. */
  redraw?(): void;
}

export class Comparison {
  /** The chunks last shown. */
  chunks: MergeChunk[] = [];
  /** The panes show a comparison of their texts (no edit since). */
  compared = false;
  /** Bumps on every comparison or edit; stale async work checks it. */
  private generation = 0;
  private views: readonly EditorView[] = [];
  private sync: ScrollSync | null = null;
  private readonly recompare: Recompare;
  private readonly o: ComparisonOptions;

  constructor(o: ComparisonOptions) {
    this.o = o;
    this.recompare = new Recompare(
      () => this.compareNow(),
      browserClock,
      () => o.status(MANUAL_HINT),
    );
  }

  /**
   * Starts scroll sync over the panes once they exist. Without a current
   * comparison the panes scroll proportionally as a whole.
   */
  attach(views: readonly EditorView[]): void {
    this.views = views;
    const sync = new ScrollSync(views, () =>
      this.compared && this.chunks.length > 0
        ? diffSegments(this.chunks)
        : [
            [
              { start: 0, end: lineIndexCount(views[0].state.doc) },
              { start: 0, end: lineIndexCount(views[1].state.doc) },
            ],
          ],
    );
    this.sync = sync;
    window.addEventListener("resize", () => sync.alignTo(1));
  }

  /**
   * A pane was edited: the highlights stay (they map through the edit)
   * until the texts are compared again; meanwhile the panes scroll
   * proportionally.
   */
  edited(): void {
    this.compared = false;
    this.generation++;
    this.sync?.invalidate();
    this.o.redraw?.();
    this.recompare.edited();
    if (this.recompare.manual) this.o.status(MANUAL_HINT);
  }

  /** Compares now (Refresh, F5, Load); resolves once it is shown. */
  now(): Promise<void> {
    return this.recompare.now();
  }

  private async compareNow(): Promise<void> {
    if (!this.o.compare) return;
    const docs = this.views.map((v) => v.state.doc);
    let next: MergeChunk[];
    try {
      next = await this.o.compare(docs[0].toString(), docs[1].toString());
    } catch (err) {
      this.o.status(`Could not compare the texts: ${errorMessage(err)}`);
      return;
    }
    // Typed into while comparing: these chunks describe older text, and
    // the edit has asked for another comparison.
    if (this.views.some((v, i) => v.state.doc !== docs[i])) return;
    this.show(next);
    if (this.recompare.manual) this.o.status(`${diffSummary(this.chunks)} · ${MANUAL_HINT}`);
  }

  /** Shows chunks as the panes' comparison; returns the summary it puts in the status bar. */
  show(next: MergeChunk[]): string {
    const views = this.views;
    this.chunks = next;
    this.compared = true;
    const gen = ++this.generation;
    SIDES.forEach((side, i) => {
      views[i].dispatch({ effects: setDiffMarks.of(diffLineMarks(views[i].state.doc, next, side)) });
    });
    this.o.shown(next.filter((c) => c.kind !== "unchanged").map((c) => c.remote.start));
    this.sync?.invalidate();
    this.sync?.alignTo(1);
    this.o.redraw?.();
    paintCharMarks(next, views[0].state.doc, views[1].state.doc, this.o.charDiffs)
      .then(([l, r]) => {
        if (gen !== this.generation) return; // edited or compared again meanwhile
        views[0].dispatch({ effects: setCharMarks.of(l) });
        views[1].dispatch({ effects: setCharMarks.of(r) });
      })
      // Only logged: character highlights are cosmetic; the line diff stands.
      .catch((err) => console.error("character diff failed", err));
    const summary = diffSummary(next);
    this.o.status(summary);
    return summary;
  }
}

/** Character marks for a diff: deleted spans on the left, inserted on the right. */
async function paintCharMarks(
  chunks: readonly MergeChunk[],
  leftDoc: Text,
  rightDoc: Text,
  charDiffs: ComparisonOptions["charDiffs"],
) {
  const leftLines = splitLines(leftDoc.toString());
  const rightLines = splitLines(rightDoc.toString());
  const modified = chunks.filter((c) => c.kind !== "unchanged" && diffClass(c) === "modified");
  // One call for the comparison, not one per chunk.
  const results =
    modified.length === 0
      ? []
      : await charDiffs(
          modified.map((c) => ({ left: sliceLines(leftLines, c.local), right: sliceLines(rightLines, c.remote) })),
        );
  const inputs = (doc: Text, kind: CharSpan["kind"]): CharMarkInput[] =>
    modified.map((c, i) => ({
      offset: lineOffset(doc, (kind === "delete" ? c.local : c.remote).start),
      spans: results[i] ?? [],
      kind,
      cls: "md-char-modified",
    }));
  return [charMarkSet(inputs(leftDoc, "delete")), charMarkSet(inputs(rightDoc, "insert"))] as const;
}
