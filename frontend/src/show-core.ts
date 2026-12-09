// DOM-free logic of the Show window (showview.ts, mergediff show): the rows,
// their status labels and Lines column, the filter chips, the header's texts.

import type { FileChange, ParentView } from "../bindings/github.com/hadi-susanto/mergediff/internal/session/history/models";
import {
  chipCounts,
  filterRows,
  flatItems,
  groupItems,
  type Chip,
  type ListItem,
} from "./filelist-core.ts";
import { num } from "./filterbar.ts";

/** A row of the list: path is the file's path in the commit (the list's key). */
export interface ShowRow {
  path: string;
  change: FileChange;
}

export function showRows(changes: readonly FileChange[]): ShowRow[] {
  return changes.map((change) => ({ path: change.path, change }));
}

export const STATUS_NAMES: Record<string, string> = {
  modified: "Modified",
  added: "Added",
  deleted: "Deleted",
  renamed: "Renamed",
};
export const BADGES: Record<string, string> = {
  modified: "M",
  added: "A",
  deleted: "D",
  renamed: "R",
};

/** Why a row cannot be opened, or null. */
export function blockedReason(row: ShowRow): string | null {
  return row.change.blocked || null;
}

/** What the Lines column shows: line counts, or a label (muted) instead. */
export type LinesCell =
  { label: string } | { added?: number; deleted?: number };

/** Mode strings tell a type change (file, symlink, submodule) from a chmod. */
function typeOf(mode: string): string {
  return mode.slice(0, 3);
}

export function linesCell(c: FileChange): LinesCell {
  if (
    c.blocked === "binary" ||
    c.blocked === "symlink" ||
    c.blocked === "submodule"
  )
    return { label: c.blocked };
  if (c.added < 0) return { label: "binary" };
  if (c.modeOnly) {
    return {
      label:
        typeOf(c.oldMode) !== typeOf(c.mode)
          ? "type change"
          : `mode ${c.oldMode} → ${c.mode}`,
    };
  }
  if (c.status === "added") return { added: c.added };
  if (c.status === "deleted") return { deleted: c.deleted };
  return {
    added: c.added > 0 || c.deleted === 0 ? c.added : undefined,
    deleted: c.deleted > 0 || c.added === 0 ? c.deleted : undefined,
  };
}

/** The tooltip of a row: both paths and the similarity of a rename. */
export function rowTooltip(c: FileChange): string {
  if (c.status !== "renamed") return c.path;
  return `${c.path}\n← ${c.oldPath} (${c.score}% similar)`;
}

/** The filter chips: "All changes" keeps every row shown. */
export const SHOW_CHIPS: Chip<ShowRow>[] = [
  { id: "all", label: "All changes", keep: () => true },
  {
    id: "modified",
    label: "Modified",
    keep: (r) => r.change.status === "modified",
  },
  { id: "added", label: "Added", keep: (r) => r.change.status === "added" },
  {
    id: "deleted",
    label: "Deleted",
    keep: (r) => r.change.status === "deleted",
  },
  {
    id: "renamed",
    label: "Renamed",
    keep: (r) => r.change.status === "renamed",
  },
];

/** What the filter bar is set to. */
export interface ShowFilter {
  text: string;
  chip: string;
  grouped: boolean;
  /** Collapsed group directories (Group by directory). */
  collapsed: ReadonlySet<string>;
}

export interface ShowItems {
  items: ListItem<ShowRow>[];
  /** Rows each chip keeps, after the text filter. */
  chipCounts: Map<string, number>;
}

/** Applies the text filter, the chip and grouping to the rows (sorted by path). */
export function showItems(rows: readonly ShowRow[], f: ShowFilter): ShowItems {
  const matched = filterRows(rows, f.text);
  const chip = SHOW_CHIPS.find((c) => c.id === f.chip) ?? SHOW_CHIPS[0];
  const shown = matched.filter((r) => chip.keep(r));
  const items = f.grouped
    ? groupItems(shown, (r) => r.change.status, f.collapsed)
    : flatItems(shown);
  return { items, chipCounts: chipCounts(matched, SHOW_CHIPS) };
}

/** Status tags on a directory header, e.g. "1 modified", "2 added". */
export function groupTags(
  counts: ReadonlyMap<string, number>,
): { status: string; text: string }[] {
  const out: { status: string; text: string }[] = [];
  for (const status of ["modified", "renamed", "added", "deleted"]) {
    const n = counts.get(status) ?? 0;
    if (n > 0) out.push({ status, text: `${n} ${status}` });
  }
  return out;
}

/** Status bar counts: "9 files · +153 −338" (binary files add no lines). */
export function statsText(rows: readonly ShowRow[]): string {
  let added = 0;
  let deleted = 0;
  for (const r of rows) {
    if (r.change.added > 0) added += r.change.added;
    if (r.change.deleted > 0) deleted += r.change.deleted;
  }
  const files = `${num(rows.length)} ${rows.length === 1 ? "file" : "files"}`;
  return rows.length === 0
    ? files
    : `${files} · +${num(added)} −${num(deleted)}`;
}

/** The text of the empty list. */
export function emptyText(total: number, filtered: boolean): string {
  if (total === 0) return "No file changed";
  return filtered ? "No files match the filter" : "No file changed";
}

/** A parent's segment of the "Changes against" control: "Parent 1 · 9f3e2a1 main". */
export function parentLabel(index: number, p: ParentView): string {
  const ref = (p.refs ?? []).find(
    (r) => r.kind === "head" || r.kind === "branch" || r.kind === "remote",
  );
  return `Parent ${index + 1} · ${p.short}${ref ? " " + ref.name : ""}`;
}

/** The message without its subject line and the blank lines after it. */
export function messageBody(message: string): string {
  const at = message.indexOf("\n");
  return at < 0
    ? ""
    : message
        .slice(at + 1)
        .replace(/^\s*\n/, "")
        .trimEnd();
}

/** The body as shown collapsed: its first lines, and whether more follow. */
export function bodyPreview(
  body: string,
  maxLines = 2,
): { text: string; more: boolean } {
  const lines = body.split("\n");
  if (lines.length <= maxLines) return { text: body, more: false };
  return { text: lines.slice(0, maxLines).join("\n"), more: true };
}

/** The title of a ref chip: "HEAD → main" for the branch HEAD points at. */
export function refLabel(r: { name: string; kind: string }): string {
  return r.kind === "head" && r.name !== "HEAD" ? `HEAD → ${r.name}` : r.name;
}

/** A commit and the parent (0-based) its files are compared with. */
export interface CommitSide {
  hash: string;
  parent: number;
}

/**
 * Whose files a commit file list holds (Show and Log windows). Opening or
 * copying a row uses the commit and parent the rows came from, never the
 * one just selected: until its files arrive (or after they failed) the
 * list holds nobody's, and a reply for an older request is dropped.
 */
export class ListedFiles {
  private ticket = 0;
  private wanted: CommitSide | null = null;
  private shown: CommitSide | null = null;

  /** Asks for hash's files against parent; returns the request's ticket. */
  want(hash: string, parent: number): number {
    this.wanted = { hash, parent };
    this.shown = null;
    return ++this.ticket;
  }

  /** Whether request t is still the latest. */
  current(t: number): boolean {
    return t === this.ticket;
  }

  /** The files of request t arrived: whether to show them (it is the latest); they are then the listed ones. */
  arrived(t: number): boolean {
    if (t !== this.ticket) return false;
    this.shown = this.wanted;
    return true;
  }

  /** The commit whose files were last asked for (whose header is shown), or null. */
  get wantedHash(): string | null {
    return this.wanted?.hash ?? null;
  }

  /** The commit and parent the listed rows belong to; null while loading or after a failure. */
  get listed(): CommitSide | null {
    return this.shown;
  }
}
