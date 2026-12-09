// A commit's changed files: the filter bar (chips, group by directory) and
// the file list, with opening, the row copy menu and the keys that act on
// them. Shared by the Show window and the Log window's right panel; the
// caller owns the filter state (so it can outlive one commit's list) and
// says where opening goes.

import type { NavRow } from "../bindings/github.com/hadi-susanto/mergediff/internal/gui/models";
import type { CopyChoice } from "../bindings/github.com/hadi-susanto/mergediff/internal/session/models";
import type { FileChange } from "../bindings/github.com/hadi-susanto/mergediff/internal/session/history/models";
import { showError } from "./dialogs.ts";
import { el } from "./dom.ts";
import type { ListFilter } from "./filelist-core.ts";
import { renderPath, type Column } from "./filelist.ts";
import { selectPath } from "./listnav.ts";
import { makeListPanel, type ListPanel } from "./listwindow.ts";
import { badgeColumn, linesColumn, statusColumn, statusGroup } from "./statuscols.ts";
import { errorMessage } from "./util.ts";
import {
  SHOW_CHIPS,
  blockedReason,
  emptyText,
  linesCell,
  rowTooltip,
  showGroupKey,
  showRows,
  type ShowRow,
} from "./show-core.ts";

const COLUMNS: Column<ShowRow>[] = [
  badgeColumn((row) => row.change.status),
  {
    key: "file",
    title: "File",
    width: "minmax(0, 1fr)",
    render(row, cell, nameOnly) {
      renderPath(cell, row.path, nameOnly);
      cell.title = rowTooltip(row.change);
      if (row.change.status === "renamed") cell.append(el("span", "rename-from mono", `← ${row.change.oldPath}`));
    },
  },
  linesColumn((row) => linesCell(row.change)),
  statusColumn((row) => row.change.status),
];

/** The order of a directory header's status tags. */
const SHOW_STATUS_ORDER = ["modified", "renamed", "added", "deleted"];

export interface ChangeListOptions {
  /** The filter state; the caller keeps it (the Log window across commits). */
  filter: ListFilter;
  /** Opens a file in its own window. */
  open(path: string): Promise<void>;
  /** The ways to copy the path of the file at path. */
  rowCopyChoices(path: string): Promise<CopyChoice[]>;
  copy(text: string): Promise<void>;
  /** Writes the status bar's hint; no text: the window's default hint. */
  setHint(text?: string): void;
  /** Sends the files in the list's order, for file windows' next file (Show only). */
  sendNavOrder?(rows: NavRow[]): Promise<void>;
  /** The empty list's text when nothing is listed at all (default "No file changed"). */
  noneText?: string;
}

export interface ChangeList extends ListPanel<ShowRow> {
  /** Shows a commit's files; null clears the list. */
  setChanges(changes: FileChange[] | null): void;
  /** Shows a message in place of the rows. */
  message(text: string): void;
  /** Selects the file at path, when it is shown. */
  selectPath(path: string): void;
}

/** Builds the filter bar and file list; the caller places bar.root and list.root. */
export function makeChangeList(o: ChangeListOptions): ChangeList {
  const panel = makeListPanel<ShowRow>({
    filter: o.filter,
    chips: SHOW_CHIPS,
    columns: COLUMNS,
    renderGroup: statusGroup(SHOW_STATUS_ORDER),
    groupKey: showGroupKey,
    emptyText: (total, filtered) => (total === 0 && o.noneText ? o.noneText : emptyText(total, filtered)),
    blocked: blockedReason,
    open: (row) => o.open(row.path).catch((err) => showError(`Could not open ${row.path}: ${errorMessage(err)}`)),
    setHint: o.setHint,
    rowCopyChoices: o.rowCopyChoices,
    copy: o.copy,
    sendNavOrder: o.sendNavOrder,
  });
  return {
    ...panel,
    setChanges: (changes) => panel.setRows(changes ? showRows(changes) : null),
    message: (text) => panel.list.showMessage(text),
    selectPath: (path) => selectPath(panel.list, path),
  };
}
