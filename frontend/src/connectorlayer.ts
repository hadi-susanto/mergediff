import type { EditorView } from "@codemirror/view";
import { connectorPath, isVisible, type Span } from "./connectors.ts";

const SVG = "http://www.w3.org/2000/svg";

/** One filled band: its two ends in the layer's coordinates, and its CSS classes. */
export interface Connector {
  /** The left end, a span of the pane on the left. */
  left: Span;
  /** The right end, a span of the pane on the right. */
  right: Span;
  /** CSS classes of the path (`md-conn md-added` …). */
  cls: string;
}

/** What a layer draws into, measured afresh for every redraw. */
export interface Frame {
  /** Screen y of the layer's top: the origin of its coordinates. */
  top: number;
  /** Width and height of the SVG's box (its viewBox). */
  width: number;
  height: number;
  /** The part of the layer that is on screen, in the layer's coordinates. */
  visible: Span;
}

export interface LayerOptions {
  /** The panes the bands join; the layer redraws when either scrolls or resizes. */
  views: readonly EditorView[];
  /** Elements besides the panes whose size changes the frame (it redraws too). */
  observe?: readonly Element[];
  svg: SVGSVGElement;
  frame(): Frame;
  /** The bands to draw now. */
  connectors(frame: Frame): Connector[];
  /** Called after each redraw. */
  drawn?(): void;
}

/**
 * Filled bands between two panes, drawn into an SVG: a strip's body (the
 * merge window) or the right pane's gutter (a 2-way diff). It redraws, at
 * most once per animation frame, when either pane scrolls or resizes and
 * when asked to (`schedule`). What to draw, and where, is the owner's.
 */
export class ConnectorLayer {
  private frame = 0;

  constructor(private readonly o: LayerOptions) {
    for (const view of o.views) {
      view.scrollDOM.addEventListener("scroll", () => this.schedule(), { passive: true });
      new ResizeObserver(() => this.schedule()).observe(view.dom);
    }
    for (const el of o.observe ?? []) new ResizeObserver(() => this.schedule()).observe(el);
  }

  /** Redraws on the next animation frame (at most once per frame). */
  schedule(): void {
    if (this.frame) return;
    this.frame = requestAnimationFrame(() => {
      this.frame = 0;
      this.draw();
    });
  }

  private draw(): void {
    const frame = this.o.frame();
    const paths: SVGPathElement[] = [];
    for (const c of this.o.connectors(frame)) {
      if (!isVisible(c.left, c.right, frame.visible.bottom, frame.visible.top)) continue;
      const path = document.createElementNS(SVG, "path");
      path.setAttribute("d", connectorPath(frame.width, c.left, c.right, true));
      path.setAttribute("class", c.cls);
      paths.push(path);
    }
    this.o.svg.setAttribute("viewBox", `0 0 ${frame.width} ${frame.height}`);
    this.o.svg.replaceChildren(...paths);
    this.o.drawn?.();
  }
}
