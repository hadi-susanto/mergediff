// The status columns of the file lists that show a change per file (the
// directory comparison, a commit's files): the badge letter, the Lines
// column and the Status tag, and the status tags on a directory header.

import { el } from "./dom.ts";
import type { GroupItem } from "./filelist-core.ts";
import { groupHeader, type Column } from "./filelist.ts";

/** Each status's name (the Status tag) and badge letter. */
const STATUSES: Record<string, { name: string; badge: string }> = {
  modified: { name: "Modified", badge: "M" },
  added: { name: "Added", badge: "A" },
  deleted: { name: "Deleted", badge: "D" },
  renamed: { name: "Renamed", badge: "R" },
  unchanged: { name: "Unchanged", badge: "" },
  error: { name: "Error", badge: "!" },
};

/** What the Lines column shows: line counts, or a label (muted) instead. */
export type LinesCell = { label: string } | { added?: number; deleted?: number };

/** Fills a Lines cell: "+3 −1", or the label. */
export function renderLines(cell: HTMLElement, c: LinesCell): void {
  if ("label" in c) {
    cell.replaceChildren(el("span", "lines-label mono", c.label));
    return;
  }
  const parts: HTMLElement[] = [];
  if (c.added !== undefined) parts.push(el("span", "lines-added mono", `+${c.added}`));
  if (c.deleted !== undefined) parts.push(el("span", "lines-deleted mono", `−${c.deleted}`));
  cell.replaceChildren(...parts);
}

/** The badge column: the status's letter, nothing for unchanged. */
export function badgeColumn<T>(status: (row: T) => string): Column<T> {
  return {
    key: "badge",
    title: "",
    width: "44px",
    render(row, cell) {
      const s = status(row);
      const letter = STATUSES[s]?.badge ?? "";
      cell.replaceChildren(letter ? el("span", `badge st-${s}`, letter) : "");
    },
  };
}

/** The Lines column; title, when given, is the cell's tooltip. */
export function linesColumn<T>(lines: (row: T) => LinesCell, title?: (row: T, c: LinesCell) => string): Column<T> {
  return {
    key: "lines",
    title: "Lines",
    width: "minmax(120px, 200px)",
    render(row, cell) {
      const c = lines(row);
      if (title) cell.title = title(row, c);
      renderLines(cell, c);
    },
  };
}

/** The Status column: the status's name as a tag. */
export function statusColumn<T>(status: (row: T) => string): Column<T> {
  return {
    key: "status",
    title: "Status",
    width: "120px",
    render(row, cell) {
      const s = status(row);
      cell.replaceChildren(el("span", `tag st-${s}`, STATUSES[s]?.name ?? s));
    },
  };
}

/** Status tags on a directory header in order, e.g. "1 modified", "2 added". */
export function groupTags(
  counts: ReadonlyMap<string, number>,
  order: readonly string[],
): { status: string; text: string }[] {
  const out: { status: string; text: string }[] = [];
  for (const status of order) {
    const n = counts.get(status) ?? 0;
    if (n > 0) out.push({ status, text: `${n} ${status === "error" ? (n === 1 ? "error" : "errors") : status}` });
  }
  return out;
}

/** Renders a directory header with its status tags in order. */
export function statusGroup(order: readonly string[]): (g: GroupItem, cell: HTMLElement) => void {
  return (g, cell) =>
    cell.replaceChildren(
      ...groupHeader(g),
      ...groupTags(g.counts, order).map((t) => el("span", `tag st-${t.status}`, t.text)),
    );
}
