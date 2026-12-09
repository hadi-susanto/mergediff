import type { EditorView } from "@codemirror/view";
import { isResolved, type Tracked } from "./chunks.ts";
import { ConnectorLayer, type Connector, type Frame } from "./connectorlayer.ts";
import { isVisible, type Span } from "./connectors.ts";
import { changedOn, sideClass } from "./highlight.ts";
import type { Side } from "./model.ts";
import { lineTop } from "./scrollsync.ts";

export type ChunkAction = "apply" | "ignore";

const SVG = "http://www.w3.org/2000/svg";

/**
 * The strip between a side pane and the Result pane. It draws a connector
 * from every chunk that side changed to the chunk's place in the result
 * (a ConnectorLayer), and apply / ignore buttons next to the first line of
 * each chunk whose side is still pending. It redraws when either pane
 * scrolls or resizes, and when the chunks change.
 */
export class ButtonStrip {
  readonly root: HTMLElement;
  private readonly body: HTMLElement;
  private readonly buttons: HTMLElement;
  private readonly layer: ConnectorLayer;
  private tracked: readonly Tracked[] = [];
  /** The button groups the last redraw found room for, placed once it is drawn. */
  private shown: { index: number; top: number; height: number }[] = [];
  // Button groups by chunk index, kept across draws: rebuilding them every
  // frame lost a click whose press and release straddled a redraw, and
  // the focus of a button reached with Tab.
  private readonly groups = new Map<number, HTMLElement>();

  constructor(
    private readonly side: Side,
    private readonly sideView: EditorView,
    private readonly resultView: EditorView,
    private readonly onAction: (index: number, side: Side, action: ChunkAction) => void,
  ) {
    this.root = document.createElement("div");
    this.root.className = `strip strip-${side}`;
    const spacer = document.createElement("div");
    spacer.className = "pane-header strip-header";
    this.body = document.createElement("div");
    this.body.className = "strip-body";
    const svg = document.createElementNS(SVG, "svg");
    svg.classList.add("strip-connectors");
    this.buttons = document.createElement("div");
    this.buttons.className = "strip-button-layer";
    this.body.append(svg, this.buttons);
    this.root.append(spacer, this.body);

    this.layer = new ConnectorLayer({
      views: [sideView, resultView],
      svg,
      frame: () => {
        const height = this.body.clientHeight;
        return {
          top: this.body.getBoundingClientRect().top,
          width: this.body.clientWidth,
          height,
          visible: { top: 0, bottom: height },
        };
      },
      connectors: (frame) => this.connectors(frame),
      drawn: () => this.placeGroups(this.shown),
    });
  }

  /** Sets the chunks to draw and redraws. */
  update(tracked: readonly Tracked[]): void {
    this.tracked = tracked;
    this.schedule();
  }

  /** Redraws on the next animation frame (at most once per frame). */
  schedule(): void {
    this.layer.schedule();
  }

  /** The connectors of the chunks this side changed, and (in `shown`) where their buttons go. */
  private connectors(frame: Frame): Connector[] {
    const side = this.sideView;
    const result = this.resultView;
    const sideOffset = side.documentTop - frame.top;
    const resultOffset = result.documentTop - frame.top;
    const rdoc = result.state.doc;

    const out: Connector[] = [];
    this.shown = [];
    this.tracked.forEach((t, index) => {
      if (!changedOn(t.chunk, this.side)) return;
      const range = t.chunk[this.side];
      const s: Span = {
        top: sideOffset + lineTop(side, range.start),
        bottom: sideOffset + lineTop(side, range.end),
      };
      const rTop = result.lineBlockAt(t.from).top;
      const r: Span = {
        top: resultOffset + rTop,
        bottom: resultOffset + (t.to > t.from ? result.lineBlockAt(Math.min(t.to - 1, rdoc.length)).bottom : rTop),
      };
      if (!isVisible(s, r, frame.height)) return;

      const cls = `md-conn md-${sideClass(t.chunk, this.side)}${isResolved(t) ? " md-resolved" : ""}`;
      // The local strip has its side pane on the left, the remote strip on the right.
      out.push(this.side === "local" ? { left: s, right: r, cls } : { left: r, right: s, cls });

      if (t[this.side] === "pending" && s.top + 1 >= 0 && s.top <= frame.height) {
        const block = side.lineBlockAt(side.state.doc.line(Math.min(range.start + 1, side.state.doc.lines)).from);
        this.shown.push({ index, top: s.top, height: block.height });
      }
    });
    return out;
  }

  /**
   * Shows the button groups of shown (in chunk order), reusing those
   * already in place: only groups that appear or disappear are added or
   * removed, so a button keeps its focus and an ongoing click.
   */
  private placeGroups(shown: readonly { index: number; top: number; height: number }[]): void {
    const keep = new Set(shown.map((g) => g.index));
    for (const [index, g] of this.groups) {
      if (!keep.has(index)) {
        g.remove();
        this.groups.delete(index);
      }
    }
    // DOM order follows chunk order (Tab order, and the e2e scripts' "#n").
    let prev: Element | null = null;
    for (const { index, top, height } of shown) {
      let g = this.groups.get(index);
      if (!g) {
        g = this.group(index);
        this.groups.set(index, g);
      }
      g.style.top = `${top}px`;
      g.style.height = `${height}px`;
      const want = prev ? prev.nextElementSibling : this.buttons.firstElementChild;
      if (want !== g) this.buttons.insertBefore(g, want);
      prev = g;
    }
  }

  private group(index: number): HTMLElement {
    const g = document.createElement("div");
    g.className = "strip-buttons";
    const ignore = this.button("×", "Ignore this change", () => this.onAction(index, this.side, "ignore"));
    const apply =
      this.side === "local"
        ? this.button("»", "Apply this change to the result", () => this.onAction(index, this.side, "apply"))
        : this.button("«", "Apply this change to the result", () => this.onAction(index, this.side, "apply"));
    // Apply points at the Result pane: "× »" on the left strip, "« ×" on the right.
    if (this.side === "local") g.append(ignore, apply);
    else g.append(apply, ignore);
    return g;
  }

  private button(label: string, title: string, onClick: () => void): HTMLButtonElement {
    const b = document.createElement("button");
    b.className = "strip-btn";
    b.textContent = label;
    b.title = title;
    b.setAttribute("aria-label", title);
    b.addEventListener("click", onClick);
    return b;
  }
}
