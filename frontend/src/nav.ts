// Previous / next chunk lookup. DOM-free so it runs under node --test.

import type { ChangeDesc, Text } from "@codemirror/state";
import { EditorView } from "@codemirror/view";
import { isResolved, type Tracked } from "./chunks.ts";

export type Direction = 1 | -1;

/**
 * In ascending starts, returns the index of the first start after pos
 * (dir 1) or the last start before pos (dir -1), or -1 if there is none.
 * Being exactly at a start counts as being on that chunk, so stepping moves
 * to its neighbour.
 */
export function step(starts: readonly number[], pos: number, dir: Direction): number {
  if (dir === 1) {
    for (let i = 0; i < starts.length; i++) if (starts[i] > pos) return i;
    return -1;
  }
  for (let i = starts.length - 1; i >= 0; i--) if (starts[i] < pos) return i;
  return -1;
}

/** Indexes (into tracked) of the chunks a navigation kind visits. */
export function targets(tracked: readonly Tracked[], kind: "change" | "conflict"): number[] {
  const out: number[] = [];
  tracked.forEach((t, i) => {
    if (kind === "change" || (t.chunk.kind === "conflict" && !isResolved(t))) out.push(i);
  });
  return out;
}

/**
 * Index (into tracked) of the chunk a merge window opens on: the first
 * unresolved conflict, else the first change, or -1 when there is none.
 */
export function landing(tracked: readonly Tracked[]): number {
  return targets(tracked, "conflict")[0] ?? targets(tracked, "change")[0] ?? -1;
}

/**
 * Index of the chunk a merge window opens on when coming back from the
 * list's next file (Shift+F7): the last unresolved conflict, else the last
 * change, or -1.
 */
export function landingLast(tracked: readonly Tracked[]): number {
  return targets(tracked, "conflict").at(-1) ?? targets(tracked, "change").at(-1) ?? -1;
}

/**
 * Maps ascending 0-based line numbers of before through changes (which
 * turn before into after): each follows the start of its line, so F7 keeps
 * finding a change's first line while the pane is edited. Lines that run
 * together (their text deleted) are kept once.
 */
export function mapLines(lines: readonly number[], before: Text, after: Text, changes: ChangeDesc): number[] {
  const out: number[] = [];
  for (const l of lines) {
    const from = before.line(Math.min(l, before.lines - 1) + 1).from;
    const n = after.lineAt(changes.mapPos(from, 1)).number - 1;
    if (out.length === 0 || out[out.length - 1] !== n) out.push(n);
  }
  return out;
}

/** Puts the caret at pos in view and scrolls it to the centre. */
export function caretTo(view: EditorView, pos: number): void {
  view.dispatch({ selection: { anchor: pos }, effects: EditorView.scrollIntoView(pos, { y: "center" }) });
}
