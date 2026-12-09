// F7 / Shift+F7 in a two-pane diff (diffview.ts): the changes' first lines
// in the right pane, kept through its edits until the next comparison.

import { EditorView, type ViewUpdate } from "@codemirror/view";
import { lineOffset } from "./highlight.ts";
import { caretTo, mapLines, step, type Direction } from "./nav.ts";

export class ChangeNav {
  /** Right-pane first lines (0-based) of the changes. */
  private starts: number[] = [];
  /** The change last moved to, and the scroll position it left. */
  private visited = -1;
  private visitedScroll = -1;
  private view: EditorView | null = null;
  private readonly changed: (count: number) => void;

  /** changed is told the number of changes after each comparison. */
  constructor(changed: (count: number) => void) {
    this.changed = changed;
  }

  /** The right pane, once it exists. */
  attach(view: EditorView): void {
    this.view = view;
  }

  /** A comparison was shown: its changes' first lines. */
  set(starts: number[]): void {
    this.starts = starts;
    this.visited = -1;
    this.changed(starts.length);
  }

  /** An edit: the starts follow the right pane's edits. */
  edited(u: ViewUpdate): void {
    if (u.view === this.view) this.starts = mapLines(this.starts, u.startState.doc, u.state.doc, u.changes);
  }

  /**
   * Moves to the next / previous change; false when there is none. It
   * steps from the line at the middle of the right pane, or from the last
   * change visited if the user has not scrolled since.
   */
  move(dir: Direction): boolean {
    const view = this.view;
    if (!view) return false;
    const el = view.scrollDOM;
    let k: number;
    if (this.visited >= 0 && Math.abs(el.scrollTop - this.visitedScroll) < 1) {
      k = this.visited + dir;
      if (k < 0 || k >= this.starts.length) return false;
    } else {
      const middle = el.getBoundingClientRect().top + el.clientHeight / 2 - view.documentTop;
      const line = view.state.doc.lineAt(view.lineBlockAtHeight(middle).from).number - 1;
      k = step(this.starts, line, dir);
      if (k < 0) return false;
    }
    view.dispatch({ effects: EditorView.scrollIntoView(lineOffset(view.state.doc, this.starts[k]), { y: "center" }) });
    this.visit(k);
    return true;
  }

  /**
   * Opening (and Load) lands on the first change: the caret goes to it in
   * the right pane and it is scrolled to the centre, as F7 would; the next
   * F7 goes to the second change. focus: also focus the right pane. last:
   * the last change instead (came back from the list's next file).
   */
  land(focus: boolean, last = false): void {
    const view = this.view;
    if (!view) return;
    if (this.starts.length > 0) {
      const k = last ? this.starts.length - 1 : 0;
      caretTo(view, lineOffset(view.state.doc, this.starts[k]));
      this.visit(k);
    }
    if (focus) view.focus();
  }

  private visit(k: number): void {
    this.visited = k;
    const el = this.view!.scrollDOM;
    requestAnimationFrame(() => (this.visitedScroll = el.scrollTop));
  }
}
