// The connectors of a two-pane diff (diffview.ts): filled bands from each
// changed chunk's lines in the left pane to its place in the right one,
// drawn in the right pane's line-number gutter, under the numbers.

import type { EditorView } from "@codemirror/view";
import { ConnectorLayer, type Connector, type Frame } from "./connectorlayer.ts";
import type { Span } from "./connectors.ts";
import type { Band } from "./highlight.ts";
import { lineTop } from "./scrollsync.ts";
import { plural } from "./util.ts";

const SVG = "http://www.w3.org/2000/svg";

/** The right pane's class that gives its line-number gutter room for the bands (styles.css). */
export const CONNECTED_PANE = "pane-connected";

/**
 * Adds the connector layer between two panes of a diff. `bands` gives the
 * bands to draw now: none while the panes' texts are not the compared ones
 * (after an edit), so a band never points at stale lines.
 *
 * The SVG becomes a child of the right editor's `.cm-gutters`: that element
 * is opaque and sticky, so text scrolled sideways never shows under it, and
 * CodeMirror only adds and removes its own `.cm-gutter` children. A pane's
 * numbers paint over it (`.pane-connected .cm-gutter`, styles.css). It
 * scrolls with the document, so its coordinates start at the top of the
 * gutters, and only the part inside the scroller is drawn.
 *
 * Also adds a visually hidden status, "N connectors" ("1 connector"), after the editor: the
 * end-to-end tests read it, as nothing else of the SVG is exposed.
 */
export function addDiffConnectors(left: EditorView, right: EditorView, bands: () => readonly Band[]): ConnectorLayer {
  const gutters = right.dom.querySelector<HTMLElement>(".cm-gutters");
  if (!gutters) throw new Error("the right pane has no gutter to draw connectors in"); // a programmer error

  const svg = document.createElementNS(SVG, "svg");
  svg.classList.add("gutter-connectors");
  gutters.prepend(svg);

  const count = document.createElement("div");
  count.className = "connector-count";
  count.setAttribute("role", "status");
  count.setAttribute("aria-live", "off");
  right.dom.after(count);

  const frame = (): Frame => {
    const box = gutters.getBoundingClientRect();
    const scroller = right.scrollDOM.getBoundingClientRect();
    return {
      top: box.top,
      width: box.width,
      height: box.height,
      visible: { top: scroller.top - box.top, bottom: scroller.bottom - box.top },
    };
  };

  const connectors = (f: Frame): Connector[] => {
    const leftOffset = left.documentTop - f.top;
    const rightOffset = right.documentTop - f.top;
    return bands().map((b) => {
      const l: Span = { top: leftOffset + lineTop(left, b.left.start), bottom: leftOffset + lineTop(left, b.left.end) };
      const r: Span = {
        top: rightOffset + lineTop(right, b.right.start),
        bottom: rightOffset + lineTop(right, b.right.end),
      };
      return { left: l, right: r, cls: `md-conn md-${b.kind}` };
    });
  };

  const layer = new ConnectorLayer({
    views: [left, right],
    observe: [gutters],
    svg,
    frame,
    connectors,
    drawn: () => {
      count.textContent = plural(bands().length, "connector");
    },
  });
  layer.schedule(); // the status reads "0 connectors" from the start, even before a comparison
  return layer;
}
