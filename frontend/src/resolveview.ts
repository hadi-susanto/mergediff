// Conflicts window (mergediff resolve): every conflicted file of the
// repository with its status on each side, like the JetBrains Conflicts
// dialog. Files are resolved with Accept Yours / Accept Theirs (several at
// once) or merged in a window of their own. The logic lives in
// resolve-core.ts; this file builds the DOM.

import type { Operation } from "../bindings/github.com/hadi-susanto/mergediff/internal/gitconflict/models";
import type { NavRow } from "../bindings/github.com/hadi-susanto/mergediff/internal/gui/models";
import type { CopyChoice } from "../bindings/github.com/hadi-susanto/mergediff/internal/session/models";
import type { MergeCounts } from "../bindings/github.com/hadi-susanto/mergediff/internal/session/conflicts/models";
import { confirmDialog, showError } from "./dialogs.ts";
import { foldGroup, middleEllipsis, type GroupItem } from "./filelist-core.ts";
import { FileList, groupHeader, renderPath, type Column } from "./filelist.ts";
import { makeFilterBar } from "./filterbar.ts";
import { installShortcuts } from "./keys.ts";
import { listNav, selectPath } from "./listnav.ts";
import { rowCopy } from "./rowcopy.ts";
import {
  actionsFor,
  banner,
  canShowChanges,
  confirmText,
  describe,
  EDITED_NOTE,
  groupSummary,
  Latest,
  mergeBlocked,
  PathCache,
  pillText,
  RESOLVE_CHIPS,
  resolveItems,
  stateClass,
  stateText,
  statusText,
  type ConflictRow,
  type ResolveFilter,
  type Side,
  unsavedText,
} from "./resolve-core.ts";
import { el } from "./dom.ts";
import { SELECT_DELAY_MS } from "./log-core.ts";
import { errorMessage, EXIT_ERROR, EXIT_OK } from "./util.ts";
import { filterToList, listClose, listEsc } from "./listwindow.ts";

/** The rows and operation the backend reports (session.ConflictList). */
export interface ConflictListData {
  operation: Operation;
  rows: ConflictRow[] | null;
  unresolved: number;
  /** Paths open in merge windows. */
  open: string[] | null;
}

/** What the conflicts view needs from the backend and the window. */
export interface ResolveBackend {
  conflicts(): Promise<ConflictListData>;
  accept(paths: string[], side: Side): Promise<ConflictListData>;
  counts(path: string): Promise<MergeCounts>;
  /** Those of paths edited since Git stopped. */
  edited(paths: string[]): Promise<string[]>;
  openMerge(path: string): Promise<void>;
  showChanges(path: string): Promise<void>;
  /** The ways to copy the path of the conflicted file at path (Backend.RowCopyChoices). */
  rowCopyChoices(path: string): Promise<CopyChoice[]>;
  /** The files in the order the list shows them, for merge windows' F7 at the ends. */
  setNavOrder(rows: NavRow[]): Promise<void>;
  /** Calls handler with the path a merge window switched to. */
  onChildSwitched(handler: (path: string) => void): void;
  /** Files open in merge windows with unsaved edits. */
  unsavedMerges(): Promise<string[]>;
  /** Files open in merge or Show changes windows from the list. */
  openChildren(): Promise<string[]>;
  copy(text: string): Promise<void>;
  /** Calls handler when a merge window opens or closes. */
  onChanged(handler: () => void): void;
  /** Routes the window's close button to handler. */
  guardClose(handler: () => void): void;
  quit(code: number): void;
}

export interface ResolveViewOptions {
  /** The repository's top-level directory. */
  repo: string;
  version: string;
  backend: ResolveBackend;
}

const HINT = "Double-click or Enter to merge · Ctrl+Shift+Y yours · Ctrl+Shift+T theirs";

function tag(cls: string, text: string): HTMLSpanElement {
  return el("span", `tag ${cls}`, text);
}

function columns(op: Operation): Column<ConflictRow>[] {
  return [
    {
      key: "file",
      title: "File",
      width: "minmax(0, 1fr)",
      render: (row, cell, nameOnly) => renderPath(cell, row.path, nameOnly),
    },
    {
      key: "yours",
      title: "Yours",
      subtitle: op.yoursLabel,
      width: "150px",
      render: (row, cell) => cell.replaceChildren(tag(`st-${row.yours}`, statusText(row.yours))),
    },
    {
      key: "theirs",
      title: "Theirs",
      subtitle: op.theirsLabel,
      width: "150px",
      render: (row, cell) => cell.replaceChildren(tag(`st-${row.theirs}`, statusText(row.theirs))),
    },
    {
      key: "state",
      title: "State",
      width: "150px",
      render: (row, cell) => cell.replaceChildren(tag(stateClass(row), stateText(row))),
    },
  ];
}

function renderGroup(g: GroupItem, cell: HTMLElement): void {
  const s = groupSummary(g.counts, g.size);
  cell.replaceChildren(...groupHeader(g), el("span", s.done ? "fl-group-summary fl-group-done" : "fl-group-summary", s.text));
}

/** The operation bar: the sentence (names in bold) and the pill. */
function renderOperation(host: HTMLElement, pill: HTMLElement, op: Operation, unresolved: number, total: number): void {
  const sentence = el("div", "op-sentence");
  for (const p of op.sentence ?? []) {
    sentence.appendChild(p.strong ? el("strong", "", p.text) : document.createTextNode(p.text));
  }
  host.replaceChildren(sentence);
  const t = pillText(unresolved, total);
  pill.textContent = t.text;
  pill.classList.toggle("conflict-pill-done", t.done);
}

/** Builds the conflicts window into the page (index.html's toolbar, panes and status bar). */
export function renderResolveView(o: ResolveViewOptions): void {
  const statusLeft = document.getElementById("status-left")!;
  const statusRight = document.getElementById("status-right")!;
  const setHint = (text = HINT) => (statusLeft.textContent = text);
  setHint();
  statusRight.textContent = `${o.repo} · mergediff ${o.version}`;
  statusRight.title = o.repo;

  const opHost = document.getElementById("toolbar-left")!;
  opHost.parentElement?.classList.add("toolbar-operation");
  const pill = el("span", "conflict-pill");
  pill.setAttribute("role", "status");
  document.getElementById("toolbar-right")!.appendChild(pill);

  const filter: ResolveFilter = { text: "", chip: "all", grouped: false, collapsed: new Set() };
  let rows: ConflictRow[] = [];
  /** Paths open in a merge window: they cannot be accepted. */
  let locked = new Set<string>();
  /** Conflict counts by path, for the description; reset on every refresh. */
  const counts = new PathCache<MergeCounts>();
  /** Whether a path was edited since Git stopped, by path; reset on every refresh. */
  const edited = new PathCache<boolean>();
  /** The panel's details are asked for after the selection rests (a held ↓ asks for one row). */
  let detailsTimer: number | undefined;
  let list: FileList<ConflictRow> | null = null;
  /** Sends the list's order to the backend (listnav.ts); set with the list. */
  let navChanged: (() => void) | null = null;
  let busy = false;
  /** Conflicts() and Accept replies: only the newest request's is shown. */
  const latest = new Latest();

  // Side panel.
  const side = el("aside", "resolve-side");
  const mergeBtn = el("button", "btn btn-primary resolve-btn", "Merge…");
  const yoursBtn = el("button", "btn resolve-btn", "Accept Yours");
  const theirsBtn = el("button", "btn resolve-btn", "Accept Theirs");
  const selLabel = el("div", "resolve-selected-label", "Selected:");
  const selPath = el("div", "resolve-selected-path mono");
  const desc = el("div", "resolve-desc");
  desc.setAttribute("role", "status");
  const warn = el("div", "resolve-warning", EDITED_NOTE);
  warn.setAttribute("role", "alert");
  warn.hidden = true;
  const changesBtn = el("button", "link-btn", "Show changes");
  changesBtn.title = "Compare base with the side that kept the file";
  const closeBtn = el("button", "btn resolve-btn", "Close");
  side.append(mergeBtn, yoursBtn, theirsBtn, selLabel, selPath, desc, warn, changesBtn, el("div", "resolve-spacer"), closeBtn);

  // All-resolved banner: the command that finishes the operation.
  const bannerEl = el("div", "resolve-banner");
  bannerEl.setAttribute("role", "status");
  const bannerText = el("span", "resolve-banner-text");
  const bannerCmd = el("code", "resolve-banner-cmd mono");
  const copyBtn = el("button", "btn", "Copy");
  copyBtn.title = "Copy the command";
  bannerEl.append(bannerText, bannerCmd, copyBtn);
  bannerEl.hidden = true;

  const selected = (): ConflictRow[] => list?.selectedRows() ?? [];

  const updatePanel = () => {
    const sel = selected();
    const a = actionsFor(sel, locked);
    for (const [btn, st] of [
      [mergeBtn, a.merge],
      [yoursBtn, a.yours],
      [theirsBtn, a.theirs],
    ] as const) {
      btn.textContent = st.label;
      btn.disabled = busy || !st.enabled;
      btn.title = st.title;
    }
    selLabel.hidden = sel.length !== 1;
    selPath.textContent = sel.length === 1 ? sel[0].path : "";
    const one = sel.length === 1 ? sel[0] : undefined;
    desc.textContent = describe(sel, one ? counts.get(one.path) : undefined, locked);
    changesBtn.hidden = !canShowChanges(sel);
    warn.hidden = !(one && !one.resolved && edited.get(one.path));
    clearTimeout(detailsTimer);
    if (one && !one.resolved) detailsTimer = window.setTimeout(askDetails, SELECT_DELAY_MS);
  };

  /** Asks for the selected file's details the panel lacks (once per file per refresh). */
  const askDetails = () => {
    const sel = selected();
    const one = sel.length === 1 && !sel[0].resolved ? sel[0] : undefined;
    if (!one) return;
    const path = one.path;
    const stillSelected = () => {
      const now = selected();
      return now.length === 1 && now[0].path === path ? now : null;
    };
    if (one.state !== "submodule") {
      edited.ask(
        path,
        (p) => o.backend.edited([p]).then((e) => e.includes(p)),
        (isEdited) => {
          if (stillSelected()) warn.hidden = !isEdited;
        },
        // Only logged: the panel lacks the note, and Accept asks anyway (confirmText).
        (err) => console.error("checking for edits failed", err),
      );
    }
    if (one.state === "conflict") {
      counts.ask(
        path,
        (p) => o.backend.counts(p),
        (n) => {
          const now = stillSelected();
          if (now) desc.textContent = describe(now, n, locked);
        },
        // Only logged: the description then lacks the counts (cosmetic).
        (err) => console.error("counting conflicts failed", err),
      );
    }
  };

  const show = () => {
    if (!list) return;
    const view = resolveItems(rows, filter);
    bar.update(view.chipCounts, filter.chip);
    if (view.items.length > 0) list.setItems(view.items);
    else list.showMessage(rows.length === 0 ? "No conflicts" : "No files match the filter");
    navChanged?.();
    updatePanel();
  };

  const apply = (data: ConflictListData) => {
    rows = data.rows ?? [];
    locked = new Set(data.open ?? []);
    counts.reset();
    edited.reset();
    renderOperation(opHost, pill, data.operation, data.unresolved, rows.length);
    const b = banner(data.unresolved, rows.length, data.operation.next);
    bannerEl.hidden = b === null;
    if (b) {
      bannerText.textContent = b.text;
      bannerCmd.textContent = b.command;
    }
    if (!list) list = makeList(data.operation);
    show();
  };

  const makeList = (op: Operation): FileList<ConflictRow> => {
    const l = new FileList<ConflictRow>({
      columns: columns(op),
      renderGroup,
      toggleGroup(dir, collapse) {
        filter.collapsed = foldGroup(filter.collapsed, dir, collapse);
        show();
      },
      blocked: mergeBlocked,
      open: (row) => {
        setHint();
        o.backend.openMerge(row.path).catch((err) => {
          showError(`Could not open ${row.path}: ${errorMessage(err)}`);
          refresh();
        });
      },
      refused: (row, reason) => setHint(`${row.path} cannot be merged: ${reason}`),
      selected: () => {
        setHint();
        copy.close();
        updatePanel();
      },
      afterName: copy.afterName,
      scrolled: copy.close,
      multi: true,
      rowClass: (row) => (row.resolved ? "fl-faded" : locked.has(row.path) ? "fl-locked" : ""),
    });
    panes.insertBefore(l.root, side);
    copy.attach(l);
    navChanged = listNav(l, { blocked: mergeBlocked, send: o.backend.setNavOrder });
    o.backend.onChildSwitched((path) => selectPath(l, path));
    return l;
  };

  const refresh = () => {
    const ticket = latest.begin();
    o.backend
      .conflicts()
      .then((data) => {
        if (latest.current(ticket)) apply(data);
      })
      .catch((err) => {
        if (latest.current(ticket)) showError(`Could not read the conflicts: ${errorMessage(err)}`);
      });
  };

  const accept = async (s: Side) => {
    const a = actionsFor(selected(), locked);
    const st = s === "yours" ? a.yours : a.theirs;
    if (busy || !st.enabled) return;
    const paths = a.targets.map((r) => r.path);
    busy = true;
    updatePanel();
    try {
      // Not knowing whether a file was edited asks, as an edited file does.
      const touched = await o.backend.edited(paths).catch((err) => {
        console.error("checking for edits failed", err);
        return null;
      });
      const question = confirmText(paths.length, s, touched === null ? null : touched.length);
      if (question !== null && !(await confirmDialog(question, st.label, "Cancel"))) return;
      const ticket = latest.begin();
      const data = await o.backend.accept(paths, s);
      // A refresh asked for meanwhile may have read Git before the accept
      // finished: read it again rather than trust either reply.
      if (latest.current(ticket)) apply(data);
      else refresh();
    } catch (err) {
      showError(`Could not resolve ${paths.length === 1 ? paths[0] : `${paths.length} files`}: ${errorMessage(err)}`);
      refresh();
    } finally {
      busy = false;
      updatePanel();
      list?.focus();
    }
  };

  yoursBtn.addEventListener("click", () => void accept("yours"));
  theirsBtn.addEventListener("click", () => void accept("theirs"));
  mergeBtn.addEventListener("click", () => list?.openCurrent());
  changesBtn.addEventListener("click", () => {
    const sel = selected();
    if (!canShowChanges(sel)) return;
    o.backend.showChanges(sel[0].path).catch((err) => showError(`Could not show the changes of ${sel[0].path}: ${errorMessage(err)}`));
  });
  copyBtn.addEventListener("click", () => {
    o.backend
      .copy(bannerCmd.textContent ?? "")
      .then(() => setHint(`Copied: ${bannerCmd.textContent}`))
      .catch((err) => showError(`Could not copy: ${errorMessage(err)}`));
  });

  /** Closes the window, asking first while windows opened from it are open. */
  const close = listClose({
    unsaved: o.backend.unsavedMerges,
    question: unsavedText,
    open: o.backend.openChildren,
    focus: () => list?.focus(),
    quit: () => o.backend.quit(EXIT_OK),
  });
  closeBtn.addEventListener("click", () => void close());

  const bar = makeFilterBar(filter, RESOLVE_CHIPS, show);
  const copy = rowCopy<ConflictRow>({ choices: o.backend.rowCopyChoices, copy: o.backend.copy, filter: bar.input });
  filterToList(bar.input, () => list?.focus());

  const panes = document.getElementById("panes")!;
  panes.classList.add("panes-resolve");
  panes.append(bar.root, bannerEl, side);

  installShortcuts({
    copyDefault: copy.copyDefault,
    copyMenu: copy.copyMenu,
    acceptYours: () => void accept("yours"),
    acceptTheirs: () => void accept("theirs"),
    refresh,
    find: () => {
      bar.input.focus();
      bar.input.select();
    },
    // Esc clears the filter first; with an empty filter it closes the window.
    cancel: listEsc({ input: bar.input, filter, show, focus: () => list?.focus(), close: () => void close() }),
  });
  o.backend.onChanged(refresh);
  o.backend.guardClose(() => void close());

  // The first load takes a ticket too: an F5 or a child's save answered
  // first must not be overwritten by this older reply.
  const first = latest.begin();
  o.backend
    .conflicts()
    .then((data) => {
      if (latest.current(first)) apply(data);
      list?.focus();
    })
    .catch((err) => {
      if (latest.current(first)) showError(`Could not read the conflicts: ${errorMessage(err)}`, () => o.backend.quit(EXIT_ERROR));
    });

  // The repository path in the status bar, shortened in the middle when long.
  const fitRepo = () => {
    const room = Math.max(20, Math.floor(statusRight.parentElement!.clientWidth / 2 / 7) - 20);
    statusRight.textContent = `${middleEllipsis(o.repo, room)} · mergediff ${o.version}`;
  };
  fitRepo();
  window.addEventListener("resize", fitRepo);
}
