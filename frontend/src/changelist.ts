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
import { foldGroup, type GroupItem } from "./filelist-core.ts";
import { FileList, groupHeader, renderPath, type Column } from "./filelist.ts";
import { makeFilterBar, type FilterBar } from "./filterbar.ts";
import { listNav, selectPath } from "./listnav.ts";
import { filterToList, listEsc } from "./listwindow.ts";
import { rowCopy } from "./rowcopy.ts";
import { errorMessage } from "./util.ts";
import {
  BADGES,
  STATUS_NAMES,
  SHOW_CHIPS,
  blockedReason,
  emptyText,
  groupTags,
  linesCell,
  rowTooltip,
  showItems,
  showRows,
  type ShowFilter,
  type ShowRow,
} from "./show-core.ts";

const COLUMNS: Column<ShowRow>[] = [
  {
    key: "badge",
    title: "",
    width: "44px",
    render(row, cell) {
      cell.replaceChildren(
        el(
          "span",
          `badge st-${row.change.status}`,
          BADGES[row.change.status] ?? "",
        ),
      );
    },
  },
  {
    key: "file",
    title: "File",
    width: "minmax(0, 1fr)",
    render(row, cell, nameOnly) {
      renderPath(cell, row.path, nameOnly);
      cell.title = rowTooltip(row.change);
      if (row.change.status === "renamed")
        cell.append(el("span", "rename-from mono", `← ${row.change.oldPath}`));
    },
  },
  {
    key: "lines",
    title: "Lines",
    width: "minmax(120px, 200px)",
    render(row, cell) {
      const c = linesCell(row.change);
      if ("label" in c) {
        cell.replaceChildren(el("span", "lines-label mono", c.label));
        return;
      }
      const parts: HTMLElement[] = [];
      if (c.added !== undefined)
        parts.push(el("span", "lines-added mono", `+${c.added}`));
      if (c.deleted !== undefined)
        parts.push(el("span", "lines-deleted mono", `−${c.deleted}`));
      cell.replaceChildren(...parts);
    },
  },
  {
    key: "status",
    title: "Status",
    width: "120px",
    render(row, cell) {
      const s = row.change.status;
      cell.replaceChildren(el("span", `tag st-${s}`, STATUS_NAMES[s] ?? s));
    },
  },
];

function renderGroup(g: GroupItem, cell: HTMLElement): void {
  cell.replaceChildren(
    ...groupHeader(g),
    ...groupTags(g.counts).map((t) => el("span", `tag st-${t.status}`, t.text)),
  );
}

/** A new filter: everything, not grouped. */
export function newShowFilter(): ShowFilter {
  return { text: "", chip: "all", grouped: false, collapsed: new Set() };
}

export interface ChangeListOptions {
  /** The filter state; the caller keeps it (the Log window across commits). */
  filter: ShowFilter;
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

export interface ChangeList {
  bar: FilterBar;
  list: FileList<ShowRow>;
  /** Shows a commit's files; null clears the list. */
  setChanges(changes: FileChange[] | null): void;
  /** The rows shown (all of them, before the filter); null before setChanges. */
  rows(): ShowRow[] | null;
  /** Shows a message in place of the rows. */
  message(text: string): void;
  /** Opens the next (1) or previous (-1) file that can be opened (F7). */
  step(dir: 1 | -1): void;
  /** Selects the file at path, when it is shown. */
  selectPath(path: string): void;
  /** Focuses and selects the filter text (Ctrl/Cmd+F). */
  find(): void;
  /** Esc: clears the filter, then calls close. */
  cancel(close: () => void): () => void;
  copyDefault(): void;
  copyMenu(): void;
}

/** Builds the filter bar and file list; the caller places bar.root and list.root. */
export function makeChangeList(o: ChangeListOptions): ChangeList {
  const filter = o.filter;
  let rows: ShowRow[] | null = null;

  const show = () => {
    if (!rows) return;
    const view = showItems(rows, filter);
    bar.update(view.chipCounts, filter.chip);
    if (view.items.length > 0) list.setItems(view.items);
    else if (rows.length === 0 && o.noneText) list.showMessage(o.noneText);
    else
      list.showMessage(
        emptyText(rows.length, filter.text !== "" || filter.chip !== "all"),
      );
    navChanged();
  };

  const bar = makeFilterBar(filter, SHOW_CHIPS, show);
  bar.input.value = filter.text;
  const copy = rowCopy<ShowRow>({
    choices: o.rowCopyChoices,
    copy: o.copy,
    filter: bar.input,
  });
  const list = new FileList<ShowRow>({
    columns: COLUMNS,
    renderGroup,
    toggleGroup(dir, collapse) {
      filter.collapsed = foldGroup(filter.collapsed, dir, collapse);
      show();
    },
    blocked: blockedReason,
    open: (row) => {
      o.setHint();
      o.open(row.path).catch((err) =>
        showError(`Could not open ${row.path}: ${errorMessage(err)}`),
      );
    },
    refused: (row, reason) =>
      o.setHint(`${row.path} cannot be opened: ${reason}`),
    selected: () => {
      o.setHint();
      copy.close();
    },
    afterName: copy.afterName,
    scrolled: copy.close,
  });
  copy.attach(list);
  const send = o.sendNavOrder;
  const navChanged = send
    ? listNav(list, { blocked: blockedReason, send })
    : () => {};
  filterToList(bar.input, () => list.focus());

  return {
    bar,
    list,
    setChanges(changes) {
      rows = changes ? showRows(changes) : null;
      if (rows) show();
      else list.showMessage("");
    },
    rows: () => rows,
    message: (text) => list.showMessage(text),
    step(dir) {
      const i = list.find(dir, (row) => blockedReason(row) === null);
      if (i >= 0 && list.select(i)) list.openCurrent();
    },
    selectPath: (path) => selectPath(list, path),
    find() {
      bar.input.focus();
      bar.input.select();
    },
    cancel: (close) =>
      listEsc({
        input: bar.input,
        filter,
        show,
        focus: () => list.focus(),
        close,
      }),
    copyDefault: copy.copyDefault,
    copyMenu: copy.copyMenu,
  };
}
