// Behaviour the list windows (directory diff, Conflicts, Show, Log,
// Compare) share: the list panel (filter bar and file list), the filter
// box's keys, Esc (clear the filter, then close), closing the list, which
// closes its child windows after asking when one has unsaved edits or is
// open at all, the status bar and F7's held-key guard.

import type { NavRow } from "../bindings/github.com/hadi-susanto/mergediff/internal/gui/models";
import type { CopyChoice } from "../bindings/github.com/hadi-susanto/mergediff/internal/session/models";
import { mayCloseList } from "./closeflow.ts";
import { confirmDialog } from "./dialogs.ts";
import {
  applyListFilter,
  foldGroup,
  type Chip,
  type GroupItem,
  type ListFilter,
  type ListView,
} from "./filelist-core.ts";
import { FileList, type Column } from "./filelist.ts";
import { makeFilterBar, type FilterBar } from "./filterbar.ts";
import { listNav, selectPath } from "./listnav.ts";
import { rowCopy } from "./rowcopy.ts";

/** The question before closing a directory list whose diff windows have unsaved edits. */
export function unsavedEntriesText(paths: readonly string[]): string {
  if (paths.length === 1) return `${paths[0]} has unsaved edits.\n\nClose anyway and discard them?`;
  return `${paths.length} files have unsaved edits:\n${paths.join("\n")}\n\nClose anyway and discard all of them?`;
}

export interface ListCloseOptions {
  /** The child windows with unsaved edits (Backend.UnsavedEntries / UnsavedMerges); none without. */
  unsaved?(): Promise<string[]>;
  /** The question for those paths. */
  question?(paths: readonly string[]): string;
  /** The files open in child windows (Backend.OpenChildren). */
  open(): Promise<string[]>;
  /** Back to the list when the user keeps it open. */
  focus(): void;
  /** Closes the window (Backend.Quit). */
  quit(): void;
}

/**
 * Returns the list's close flow (Esc, Close, the window's close button):
 * asks first while a child window has unsaved edits, or else while one is
 * open (closing the list closes it too), and when the backend cannot tell
 * (mayCloseList); one at a time, and not while a dialog is open.
 */
export function listClose(o: ListCloseOptions): () => Promise<void> {
  let closing = false;
  return async () => {
    if (closing || document.querySelector("dialog[open]")) return;
    closing = true;
    try {
      const ok = await mayCloseList({
        unsaved: o.unsaved ?? (async () => []),
        question: o.question ?? (() => ""),
        open: o.open,
        confirm: (q) => confirmDialog(q, "Close", "Keep open"),
      });
      if (ok) o.quit();
      else o.focus();
    } finally {
      closing = false;
    }
  };
}

/** ↓ or Enter in the filter box moves to the list (not an Enter that ends an IME composition). */
export function filterToList(input: Pick<HTMLInputElement, "addEventListener">, focus: () => void): void {
  input.addEventListener("keydown", (e) => {
    if ((e.key === "ArrowDown" || e.key === "Enter") && !e.isComposing) {
      e.preventDefault();
      focus();
    }
  });
}

export interface ListEscOptions {
  input: HTMLInputElement;
  filter: { text: string };
  /** Shows the list again (filter changed). */
  show(): void;
  focus(): void;
  close(): void;
}

/** The Esc shortcut: clears the filter first; with an empty filter, closes. */
export function listEsc(o: ListEscOptions): () => void {
  return () => {
    if (o.filter.text) {
      o.input.value = "";
      o.filter.text = "";
      o.show();
      o.focus();
    } else {
      o.close();
    }
  };
}

export interface ListPanelOptions<T extends { path: string }> {
  /** The filter state the bar edits; the caller keeps it (the Log window across commits). */
  filter: ListFilter;
  chips: readonly Chip<T>[];
  columns: Column<T>[];
  renderGroup(g: GroupItem, cell: HTMLElement): void;
  /** Group headers count their rows by this key. */
  groupKey(row: T): string;
  /** The rows the filter applies to (default: all; the directory view drops unchanged files). */
  base?(rows: readonly T[]): readonly T[];
  /** The empty list's text: total rows listed at all, and whether the filter is narrowed. */
  emptyText(total: number, filtered: boolean): string;
  /** Why a row cannot be opened, or null. */
  blocked(row: T): string | null;
  open(row: T): void;
  /** The hint's verb for a row that cannot be opened: "opened" (default), "merged". */
  verb?: string;
  /** Writes the status bar's hint; no text: the window's default hint. */
  setHint(text?: string): void;
  rowCopyChoices(path: string): Promise<CopyChoice[]>;
  copy(text: string): Promise<void>;
  multi?: boolean;
  rowClass?(row: T): string;
  /** After the selection moved (the hint and the copy menu are handled). */
  selected?(): void;
  /** After each show, with what it showed (extra counts, a side panel). */
  shown?(view: ListView<T>): void;
  /** Sends the files in the list's order, for file windows' next file. */
  sendNavOrder?(rows: NavRow[]): Promise<void>;
  /** Calls handler with the path a file window opened from the list switched to. */
  onChildSwitched?(handler: (path: string) => void): void;
}

export interface ListPanel<T extends { path: string }> {
  bar: FilterBar;
  list: FileList<T>;
  /** Lists rows (sorted by path). */
  setRows(rows: T[]): void;
  /** The rows listed (before the filter); null before setRows. */
  rows(): T[] | null;
  /** Shows the rows again (after the filter or a row changed). */
  show(): void;
  /** Sends the list's order again (what can be opened changed). */
  navChanged(): void;
  /** Opens the next (1) or previous (-1) row that can be opened (F7). */
  step(dir: 1 | -1): void;
  /** Focuses and selects the filter text (Ctrl/Cmd+F). */
  find(): void;
  /** Esc: clears the filter, then calls close. */
  cancel(close: () => void): () => void;
  copyDefault(): void;
  copyMenu(): void;
}

/**
 * A list window's filter bar and file list: filtering and grouping, the
 * empty text, opening and refusing rows, the row copy menu, the next-file
 * order, and the keys that act on them. The caller places bar.root and
 * list.root.
 */
export function makeListPanel<T extends { path: string }>(o: ListPanelOptions<T>): ListPanel<T> {
  const filter = o.filter;
  let rows: T[] | null = null;

  const show = () => {
    if (!rows) return;
    const view = applyListFilter(o.base ? o.base(rows) : rows, o.chips, filter, o.groupKey);
    bar.update(view.chipCounts, filter.chip);
    if (view.items.length > 0) list.setItems(view.items);
    else list.showMessage(o.emptyText(rows.length, filter.text !== "" || filter.chip !== "all"));
    navChanged();
    o.shown?.(view);
  };

  const bar = makeFilterBar(filter, o.chips, show);
  bar.input.value = filter.text;
  const copy = rowCopy<T>({ choices: o.rowCopyChoices, copy: o.copy, filter: bar.input });
  const list = new FileList<T>({
    columns: o.columns,
    renderGroup: o.renderGroup,
    toggleGroup(dir, collapse) {
      filter.collapsed = foldGroup(filter.collapsed, dir, collapse);
      show();
    },
    blocked: o.blocked,
    open: (row) => {
      o.setHint();
      o.open(row);
    },
    refused: (row, reason) => o.setHint(`${row.path} cannot be ${o.verb ?? "opened"}: ${reason}`),
    selected: () => {
      o.setHint();
      copy.close();
      o.selected?.();
    },
    afterName: copy.afterName,
    scrolled: copy.close,
    multi: o.multi,
    rowClass: o.rowClass,
  });
  copy.attach(list);
  const send = o.sendNavOrder;
  const navChanged = send ? listNav(list, { blocked: o.blocked, send }) : () => {};
  o.onChildSwitched?.((path) => selectPath(list, path));
  filterToList(bar.input, () => list.focus());

  return {
    bar,
    list,
    setRows(next) {
      rows = next;
      show();
    },
    rows: () => rows,
    show,
    navChanged,
    step(dir) {
      const i = list.find(dir, (row) => o.blocked(row) === null);
      if (i >= 0 && list.select(i)) list.openCurrent();
    },
    find() {
      bar.input.focus();
      bar.input.select();
    },
    cancel: (close) => listEsc({ input: bar.input, filter, show, focus: () => list.focus(), close }),
    copyDefault: copy.copyDefault,
    copyMenu: copy.copyMenu,
  };
}

export interface StatusBar {
  /** The left part: text, or with none the window's hint. */
  setHint(text?: string): void;
  /** The right part: text (counts, a path) before "mergediff <version>"; title its tooltip. */
  setRight(text: string, title?: string): void;
}

/** A list window's status bar: the hint on the left, the version at the right end. */
export function statusBar(version: string, hint: string): StatusBar {
  const left = document.getElementById("status-left")!;
  const right = document.getElementById("status-right")!;
  const bar: StatusBar = {
    setHint: (text = hint) => (left.textContent = text),
    setRight(text, title) {
      right.textContent = text ? `${text} · mergediff ${version}` : `mergediff ${version}`;
      if (title !== undefined) right.title = title;
    },
  };
  bar.setHint();
  bar.setRight("");
  return bar;
}

/**
 * F7 / Shift+F7 in a list window open the next / previous file's window:
 * a held key opens one, not one per file.
 */
export function stepKeys(step: (dir: 1 | -1) => void): { next(repeat: boolean): void; prev(repeat: boolean): void } {
  return {
    next: (repeat) => {
      if (!repeat) step(1);
    },
    prev: (repeat) => {
      if (!repeat) step(-1);
    },
  };
}
