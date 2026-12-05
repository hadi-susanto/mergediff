// Show window (mergediff show): one Git commit. The header (subject, refs,
// author, date, message) sits in the toolbar, below it the files the commit
// changed, in the list the directory diff uses. Opening a file shows it
// before and after the commit in a read-only diff window (Backend.OpenCommitFile).

import type { NavRow } from "../bindings/github.com/hadi-susanto/mergediff/internal/gui/models";
import type {
  CommitView,
  CopyChoice,
  FileChange,
} from "../bindings/github.com/hadi-susanto/mergediff/internal/session/models";
import { showError } from "./dialogs.ts";
import { el } from "./dom.ts";
import { foldGroup, type GroupItem } from "./filelist-core.ts";
import { FileList, groupHeader, renderPath, type Column } from "./filelist.ts";
import { makeFilterBar } from "./filterbar.ts";
import { installShortcuts } from "./keys.ts";
import { listNav, selectPath } from "./listnav.ts";
import { filterToList, listClose, listEsc } from "./listwindow.ts";
import { showNotice } from "./notice.ts";
import { rowCopy } from "./rowcopy.ts";
import {
  BADGES,
  STATUS_NAMES,
  SHOW_CHIPS,
  blockedReason,
  bodyPreview,
  emptyText,
  groupTags,
  linesCell,
  messageBody,
  parentLabel,
  refLabel,
  rowTooltip,
  showItems,
  showRows,
  statsText,
  type ShowFilter,
  type ShowRow,
} from "./show-core.ts";
import { EXIT_ERROR, EXIT_OK } from "./util.ts";

/** What the Show window needs from the backend and the window. */
export interface ShowBackend {
  commit(): Promise<CommitView>;
  /** The files the commit changed against its parent number parent (0-based). */
  changes(parent: number): Promise<FileChange[]>;
  open(parent: number, path: string): Promise<void>;
  /** The ways to copy the path of the file at path (Backend.RowCopyChoices). */
  rowCopyChoices(path: string): Promise<CopyChoice[]>;
  copy(text: string): Promise<void>;
  /** The files in the order the list shows them, for file windows' F7 at the ends. */
  setNavOrder(rows: NavRow[]): Promise<void>;
  /** Calls handler with the path a file window switched to. */
  onChildSwitched(handler: (path: string) => void): void;
  /** Files open in child windows. */
  openChildren(): Promise<string[]>;
  /** Routes the window's close button to handler. */
  guardClose(handler: () => void): void;
  quit(code: number): void;
}

export interface ShowViewOptions {
  version: string;
  backend: ShowBackend;
}

const HINT =
  "Double-click or Enter to open the file diff · F7 / Shift+F7 next / previous file";
const COPIED_MS = 1500;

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

/** The date as the viewer reads it; the author's own offset is the tooltip. */
function dateText(iso: string): string {
  const d = new Date(iso);
  return Number.isNaN(d.getTime())
    ? iso
    : d.toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });
}

/** The header: subject, refs, meta line, message and, for a merge, the parent picker. */
function renderHeader(
  c: CommitView,
  o: ShowViewOptions,
  parentChosen: (i: number) => void,
): HTMLElement {
  const head = el("div", "show-head");

  // A heading, so the subject and the refs are one accessible name.
  const title = el("h1", "show-title");
  title.append(el("span", "show-subject", c.subject));
  if (c.merge) title.append(el("span", "tag show-merge", "Merge"));
  for (const r of c.refs ?? [])
    title.append(el("span", `ref ref-${r.kind}`, refLabel(r)));
  head.append(title);

  const meta = el("div", "show-meta");
  const hash = el("span", "mono show-hash", c.short);
  hash.title = c.hash;
  const copy = el("button", "show-copy", "⧉");
  copy.type = "button";
  copy.title = "Copy the commit hash";
  copy.setAttribute("aria-label", "Copy the commit hash");
  copy.addEventListener("click", () => {
    o.backend
      .copy(c.hash)
      .then(() => showNotice(copy, `Copied: ${c.hash}`, COPIED_MS))
      .catch((err) => showError(`Could not copy: ${err}`));
  });
  const date = el("span", "", dateText(c.date));
  date.title = c.date;
  meta.append(hash, copy, " · ", c.author, " · ", date);
  if (c.merge) meta.append(` · ${c.parents?.length ?? 0} parents`);
  head.append(meta);

  const body = messageBody(c.message);
  if (body) {
    const preview = bodyPreview(body);
    const text = el("div", "show-body", preview.text);
    head.append(text);
    if (preview.more) {
      const toggle = el("button", "show-toggle", "Show full message ▸");
      toggle.type = "button";
      toggle.setAttribute("aria-expanded", "false");
      toggle.addEventListener("click", () => {
        const open = toggle.getAttribute("aria-expanded") !== "true";
        toggle.setAttribute("aria-expanded", String(open));
        toggle.textContent = open
          ? "Hide full message ▾"
          : "Show full message ▸";
        text.textContent = open ? body : preview.text;
      });
      head.append(toggle);
    }
  }

  if (c.merge && (c.parents?.length ?? 0) > 1)
    head.append(parentPicker(c, parentChosen));
  return head;
}

/** "Changes against" with one segment per parent (a radio group, ← / → move). */
function parentPicker(c: CommitView, chosen: (i: number) => void): HTMLElement {
  const row = el("div", "show-against");
  row.append(el("span", "show-against-label", "Changes against"));
  const group = el("div", "seg");
  group.setAttribute("role", "radiogroup");
  group.setAttribute("aria-label", "Changes against");
  const buttons = (c.parents ?? []).map((p, i) => {
    const b = el("button", "seg-item", parentLabel(i, p));
    b.type = "button";
    b.setAttribute("role", "radio");
    b.addEventListener("click", () => pick(i));
    group.append(b);
    return b;
  });
  const pick = (i: number) => {
    buttons.forEach((b, j) => {
      b.classList.toggle("seg-active", i === j);
      b.setAttribute("aria-checked", String(i === j));
      b.tabIndex = i === j ? 0 : -1;
    });
    chosen(i);
  };
  group.addEventListener("keydown", (e) => {
    const at = buttons.indexOf(document.activeElement as HTMLButtonElement);
    const step =
      e.key === "ArrowRight" || e.key === "ArrowDown"
        ? 1
        : e.key === "ArrowLeft" || e.key === "ArrowUp"
          ? -1
          : 0;
    if (at < 0 || !step) return;
    e.preventDefault();
    const next = (at + step + buttons.length) % buttons.length;
    pick(next);
    buttons[next].focus();
  });
  row.append(group);
  buttons.forEach((b, j) => {
    b.classList.toggle("seg-active", j === 0);
    b.setAttribute("aria-checked", String(j === 0));
    b.tabIndex = j === 0 ? 0 : -1;
  });
  return row;
}

/** Builds the Show window into the page (index.html's toolbar, panes and status bar). */
export function renderShowView(o: ShowViewOptions): void {
  const statusLeft = document.getElementById("status-left")!;
  const statusRight = document.getElementById("status-right")!;
  const setHint = (text = HINT) => (statusLeft.textContent = text);
  setHint();
  statusRight.textContent = `mergediff ${o.version}`;

  const filter: ShowFilter = {
    text: "",
    chip: "all",
    grouped: false,
    collapsed: new Set(),
  };
  let rows: ShowRow[] | null = null; // null until the first list is loaded
  let parent = 0; // the parent the list compares with
  let ticket = 0; // a list that arrives after another parent was chosen is dropped

  const show = () => {
    if (!rows) return;
    const view = showItems(rows, filter);
    bar.update(view.chipCounts, filter.chip);
    if (view.items.length > 0) list.setItems(view.items);
    else
      list.showMessage(
        emptyText(rows.length, filter.text !== "" || filter.chip !== "all"),
      );
    navChanged();
  };

  const bar = makeFilterBar(filter, SHOW_CHIPS, show);
  const copy = rowCopy<ShowRow>({
    choices: o.backend.rowCopyChoices,
    copy: o.backend.copy,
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
      setHint();
      o.backend
        .open(parent, row.path)
        .catch((err) => showError(`Could not open ${row.path}: ${err}`));
    },
    refused: (row, reason) =>
      setHint(`${row.path} cannot be opened: ${reason}`),
    selected: () => {
      setHint();
      copy.close();
    },
    afterName: copy.afterName,
    scrolled: copy.close,
  });
  copy.attach(list);
  const navChanged = listNav(list, {
    blocked: blockedReason,
    send: o.backend.setNavOrder,
  });
  o.backend.onChildSwitched((path) => selectPath(list, path));
  filterToList(bar.input, () => list.focus());

  const loadChanges = async (): Promise<void> => {
    const mine = ++ticket;
    let changes: FileChange[];
    try {
      changes = await o.backend.changes(parent);
    } catch (err) {
      if (mine === ticket) showError(`Could not list the files: ${err}`);
      return;
    }
    if (mine !== ticket) return;
    rows = showRows(changes);
    statusRight.textContent = `${statsText(rows)} · mergediff ${o.version}`;
    show();
  };

  const panes = document.getElementById("panes")!;
  panes.classList.add("panes-dir");
  panes.append(bar.root, list.root);

  const step = (dir: 1 | -1) => {
    const i = list.find(dir, (row) => blockedReason(row) === null);
    if (i >= 0 && list.select(i)) list.openCurrent();
  };
  // Nothing in this window can be unsaved; closing it closes the file windows
  // it opened, so ask first while one is open.
  const close = listClose({
    unsaved: async () => [],
    question: () => "",
    open: o.backend.openChildren,
    focus: () => list.focus(),
    quit: () => o.backend.quit(EXIT_OK),
  });
  o.backend.guardClose(() => void close());

  installShortcuts({
    copyDefault: copy.copyDefault,
    copyMenu: copy.copyMenu,
    // F7 opens a window: a held key opens one, not one per file.
    next: (repeat) => {
      if (!repeat) step(1);
    },
    prev: (repeat) => {
      if (!repeat) step(-1);
    },
    find: () => {
      bar.input.focus();
      bar.input.select();
    },
    cancel: listEsc({
      input: bar.input,
      filter,
      show,
      focus: () => list.focus(),
      close: () => void close(),
    }),
  });

  const toolbar = document.getElementById("toolbar")!;
  toolbar.classList.add("toolbar-show");
  o.backend
    .commit()
    .then((c) => {
      document.getElementById("toolbar-left")!.replaceChildren(
        renderHeader(c, o, (i) => {
          parent = i;
          void loadChanges();
        }),
      );
      void loadChanges().then(() => list.focus());
    })
    .catch((err) =>
      showError(`Could not read the commit: ${err}`, () =>
        o.backend.quit(EXIT_ERROR),
      ),
    );
}
