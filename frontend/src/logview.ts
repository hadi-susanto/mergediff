// Log window (mergediff log): a range of Git history. The top bar names the
// range and counts it; the commit list (commitlist.ts) is on the left, the
// selected commit's header (commitpanel.ts) and files (changelist.ts) on
// the right. A file opens in a read-only diff window (Backend.OpenLogFile),
// a commit in a Show window of its own (Backend.OpenLogShow). Next file does
// not apply to the log's file windows: their list changes with the commit.

import type { CopyChoice } from "../bindings/github.com/hadi-susanto/mergediff/internal/session/models";
import type { CommitPage, CommitRow, CommitView, FileChange, LogInfo } from "../bindings/github.com/hadi-susanto/mergediff/internal/session/history/models";
import { makeChangeList } from "./changelist.ts";
import { newListFilter } from "./filelist-core.ts";
import { CommitList } from "./commitlist.ts";
import { renderCommitHeader } from "./commitpanel.ts";
import { copyControl, copyKeys } from "./copymenu.ts";
import { showError } from "./dialogs.ts";
import { el } from "./dom.ts";
import { installShortcuts } from "./keys.ts";
import { listClose } from "./listwindow.ts";
import {
  loadAllCount,
  PAGE_SIZE,
  SELECT_DELAY_MS,
  commitCopyChoices,
  filterCommits,
  filterNote,
  keepSelection,
  pillText,
  rangeText,
  wantsMore,
} from "./log-core.ts";
import { ListedFiles } from "./show-core.ts";
import { EXIT_ERROR, EXIT_OK, errorMessage } from "./util.ts";

/** What the Log window needs from the backend and the window. */
export interface LogBackend {
  info(): Promise<LogInfo>;
  commits(offset: number, n: number): Promise<CommitPage>;
  /** Waits for the number of commits in the range. */
  count(): Promise<number>;
  commit(hash: string): Promise<CommitView>;
  changes(hash: string, parent: number): Promise<FileChange[]>;
  openFile(hash: string, parent: number, path: string): Promise<void>;
  openCommit(hash: string): Promise<void>;
  rowCopyChoices(hash: string, path: string): Promise<CopyChoice[]>;
  refresh(): Promise<void>;
  copy(text: string): Promise<void>;
  openChildren(): Promise<string[]>;
  guardClose(handler: () => void): void;
  quit(code: number): void;
}

export interface LogViewOptions {
  version: string;
  backend: LogBackend;
}

const HINT =
  "↑/↓ commits · Tab to the files · Enter or double-click opens the file diff · double-click a commit (Ctrl+Enter) opens it in its own window";
const MIN_LEFT = 260;

/** Builds the Log window into the page (index.html's toolbar, panes and status bar). */
export function renderLogView(o: LogViewOptions): void {
  const b = o.backend;
  const statusLeft = document.getElementById("status-left")!;
  const statusRight = document.getElementById("status-right")!;
  let hint = HINT;
  const setHint = (text?: string) => {
    statusLeft.replaceChildren(text ?? hint);
    if (text === undefined) addLoadAll();
  };

  // --- state ---------------------------------------------------------------
  let loaded: CommitRow[] = []; // every commit read so far, in order
  let total = -1; // the range's size, -1 until known
  let done = false; // every commit is read
  let busy = false; // a page is on its way
  let pageError = ""; // the last page failed
  let generation = 0; // bumped by F5: replies for an older list are dropped
  let filterText = "";
  let selected: CommitRow | null = null;
  // Whose files the list holds: opening and copying use it, not selected.
  const listed = new ListedFiles();
  let selectTimer: number | undefined;

  // --- top bar -------------------------------------------------------------
  const toolbar = document.getElementById("toolbar")!;
  toolbar.classList.add("toolbar-log");
  const title = el("div", "log-title");
  const pill = el("span", "log-pill", "…");
  pill.setAttribute("role", "status");
  document.getElementById("toolbar-left")!.replaceChildren(title);
  document.getElementById("toolbar-right")!.replaceChildren(pill);

  // --- left: commit filter and list ----------------------------------------
  const left = el("div", "log-left");
  const filter = el("input", "filter-input log-filter");
  filter.type = "search";
  filter.placeholder = "Filter commits: subject, author, hash…";
  filter.setAttribute("aria-label", "Filter commits");
  const filterBar = el("div", "log-filter-bar");
  filterBar.append(filter);

  const commitCopy = copyControl({
    floating: true,
    labels: { main: "commit hash", menu: "commit" },
    keys: copyKeys(),
    choices: async () => (selected ? commitCopyChoices(selected) : []),
    copy: b.copy,
    restoreFocus: () => commits.focus(),
  });

  const commits = new CommitList({
    selected: (c) => choose(c),
    open: (c) => openCommit(c),
    toFiles: () => files.list.focus(),
    scrolled: (last) => maybeMore(last),
    onScroll: () => commitCopy.close(), // its menu would stay behind, away from its row
    end: () =>
      void loadAll().then(() => commits.select(commits.all().length - 1)),
    retry: () => {
      pageError = "";
      void loadMore();
    },
    afterSubject: () => commitCopy.root,
  });
  left.append(filterBar, commits.root);

  // --- right: header and files ---------------------------------------------
  const right = el("div", "log-right");
  const header = el("div", "log-head");
  const files = makeChangeList({
    filter: newListFilter(),
    open: (path) => {
      const l = listed.listed;
      return l ? b.openFile(l.hash, l.parent, path) : Promise.resolve();
    },
    rowCopyChoices: (path) => {
      const l = listed.listed;
      return l ? b.rowCopyChoices(l.hash, path) : Promise.resolve([]);
    },
    copy: b.copy,
    setHint,
  });
  right.append(header, files.bar.root, files.list.root);
  // ← goes back to the commits, unless the file list uses it to fold a group
  // (capture phase: the list handles ← itself).
  files.list.root.addEventListener(
    "keydown",
    (e) => {
      if (e.key !== "ArrowLeft" || e.altKey || e.ctrlKey || e.metaKey) return;
      const it = files.list.current();
      if (it?.kind === "group" ? !it.collapsed : it?.group !== undefined)
        return;
      e.preventDefault();
      e.stopPropagation();
      commits.focus();
    },
    true,
  );

  // --- split ----------------------------------------------------------------
  const divider = el("div", "log-divider");
  divider.setAttribute("role", "separator");
  divider.setAttribute("aria-orientation", "vertical");
  divider.addEventListener("pointerdown", (e) => {
    divider.setPointerCapture(e.pointerId);
    const startX = e.clientX;
    const startW = left.getBoundingClientRect().width;
    const move = (m: PointerEvent) => {
      const max = window.innerWidth * 0.7;
      left.style.width = `${Math.min(max, Math.max(MIN_LEFT, startW + m.clientX - startX))}px`;
    };
    const up = () => {
      divider.removeEventListener("pointermove", move);
      divider.removeEventListener("pointerup", up);
    };
    divider.addEventListener("pointermove", move);
    divider.addEventListener("pointerup", up);
  });

  const panes = document.getElementById("panes")!;
  panes.classList.add("panes-log");
  panes.append(left, divider, right);

  // --- the list -------------------------------------------------------------
  const filtering = () => filterText.trim() !== "";
  const shown = () => filterCommits(loaded, filterText);

  const updateCounts = () => {
    pill.textContent = pillText(loaded.length, done ? loaded.length : total);
    const n = done ? loaded.length : total;
    statusRight.textContent = `${n >= 0 ? pillText(loaded.length, n) : `${loaded.length} loaded`} · mergediff ${o.version}`;
    setHint();
  };

  /** "Filtering N loaded commits · Load all" while a filter hides unloaded ones. */
  function addLoadAll(): void {
    const note = filterNote(filtering(), loaded.length, done);
    if (!note) return;
    const link = el("button", "link-btn", "Load all");
    link.type = "button";
    link.addEventListener(
      "click",
      () => void loadAll().then(() => commits.focus()),
    );
    statusLeft.replaceChildren(`${note} · `, link);
  }

  const footer = () => {
    if (filtering()) commits.setFooter("");
    else if (pageError)
      commits.setFooter(`Could not load more: ${pageError}`, true);
    else if (!done) commits.setFooter("Loading more…");
    else commits.setFooter("");
  };

  /** Shows the list again (filter changed, F5), keeping the selected commit. */
  const showList = () => {
    const rows = shown();
    const i = keepSelection(rows, selected?.hash ?? null);
    commits.setRows(rows, i);
    footer();
    updateCounts();
    if (rows.length === 0) {
      commits.setFooter(filtering() ? "No commit matches the filter" : "");
      return;
    }
    if (rows[i].hash !== selected?.hash) choose(rows[i]);
  };

  const addPage = (page: CommitPage) => {
    loaded = loaded.concat(page.commits ?? []);
    done = page.done;
    if (page.total >= 0) total = page.total;
  };

  async function loadMore(): Promise<void> {
    if (busy || done || pageError) return;
    busy = true;
    const gen = generation;
    try {
      const page = await b.commits(loaded.length, PAGE_SIZE);
      if (gen !== generation) return;
      const before = loaded.length;
      addPage(page);
      if (filtering()) showList();
      else commits.append(loaded.slice(before));
    } catch (err) {
      if (gen === generation) pageError = errorMessage(err);
    } finally {
      if (gen === generation) busy = false;
    }
    if (gen !== generation) return;
    footer();
    updateCounts();
  }

  async function loadAll(): Promise<void> {
    if (done) return;
    while (busy) await new Promise((r) => setTimeout(r, 50));
    // Another Load all may have finished while this one waited.
    const n = loadAllCount(loaded.length, done);
    if (n <= 0) return;
    busy = true;
    const gen = generation;
    try {
      const page = await b.commits(loaded.length, n);
      if (gen !== generation) return;
      addPage(page);
      done = true; // the cap is the end
    } catch (err) {
      if (gen === generation) pageError = errorMessage(err);
    } finally {
      if (gen === generation) busy = false;
    }
    if (gen === generation) showList();
  }

  function maybeMore(lastShown: number): void {
    if (
      !filtering() &&
      wantsMore(lastShown, loaded.length, done, busy || pageError !== "")
    )
      void loadMore();
  }

  const askCount = () => {
    const gen = generation;
    b.count()
      .then((n) => {
        if (gen !== generation) return;
        total = n;
        updateCounts();
      })
      .catch(() => {}); // the pill keeps "N loaded"
  };

  // --- the selected commit --------------------------------------------------
  function choose(c: CommitRow): void {
    selected = c;
    commitCopy.close();
    clearTimeout(selectTimer);
    // The previous commit's files must not stay openable meanwhile.
    const t = listed.want(c.hash, 0);
    files.message("Loading…");
    // A held ↓ reads the commit it stops at, not one per row.
    selectTimer = window.setTimeout(() => void showCommit(c, t), SELECT_DELAY_MS);
  }

  async function showCommit(c: CommitRow, t: number): Promise<void> {
    let view: CommitView;
    try {
      view = await b.commit(c.hash);
    } catch (err) {
      if (listed.current(t)) {
        const msg = `Could not read commit ${c.short}: ${errorMessage(err)}`;
        files.message(msg);
        showError(msg);
      }
      return;
    }
    if (!listed.current(t)) return;
    header.replaceChildren(
      renderCommitHeader(view, {
        copy: b.copy,
        parentChosen: (i) => {
          if (listed.wantedHash !== c.hash) return; // a header left behind
          files.message("Loading…");
          void loadChanges(c, i, listed.want(c.hash, i));
        },
      }),
    );
    await loadChanges(c, 0, t);
  }

  async function loadChanges(c: CommitRow, parent: number, t: number): Promise<void> {
    let changes: FileChange[];
    try {
      changes = await b.changes(c.hash, parent);
    } catch (err) {
      if (listed.current(t)) {
        const msg = `Could not list the files of ${c.short}: ${errorMessage(err)}`;
        files.message(msg);
        showError(msg);
      }
      return;
    }
    if (listed.arrived(t)) files.setChanges(changes);
  }

  function openCommit(c: CommitRow): void {
    b.openCommit(c.hash).catch((err) =>
      showError(`Could not open commit ${c.short}: ${errorMessage(err)}`),
    );
  }

  // --- loading --------------------------------------------------------------
  /** Reads the list from the top (start, F5). */
  async function reload(): Promise<void> {
    const gen = ++generation;
    busy = true;
    let page: CommitPage;
    try {
      page = await b.commits(0, PAGE_SIZE);
    } catch (err) {
      if (gen === generation) {
        busy = false;
        showError(`Could not list the commits: ${errorMessage(err)}`);
      }
      return;
    }
    if (gen !== generation) return;
    loaded = [];
    total = -1;
    done = false;
    pageError = "";
    busy = false;
    addPage(page);
    if (!done) askCount();
    showList();
  }

  // --- filter ---------------------------------------------------------------
  filter.addEventListener("input", () => {
    filterText = filter.value;
    showList();
  });
  filter.addEventListener("keydown", (e) => {
    if ((e.key === "ArrowDown" || e.key === "Enter") && !e.isComposing) {
      e.preventDefault();
      commits.focus();
    }
  });

  // --- closing and keys -----------------------------------------------------
  const close = listClose({
    unsaved: async () => [],
    question: () => "",
    open: b.openChildren,
    focus: () => commits.focus(),
    quit: () => b.quit(EXIT_OK),
  });
  b.guardClose(() => void close());

  const inLeft = () => left.contains(document.activeElement);
  const filesCancel = files.cancel(() => void close());

  installShortcuts({
    copyDefault: () =>
      inLeft() ? void commitCopy.copyDefault() : files.copyDefault(),
    copyMenu: () => (inLeft() ? void commitCopy.open() : files.copyMenu()),
    next: (repeat) => {
      if (!repeat) files.step(1);
    },
    prev: (repeat) => {
      if (!repeat) files.step(-1);
    },
    find: () => {
      if (inLeft()) {
        filter.focus();
        filter.select();
      } else files.find();
    },
    submit: () => {
      if (selected) openCommit(selected);
    },
    refresh: () => {
      b.refresh()
        .then(reload)
        .catch((err) =>
          showError(`Could not reload the history: ${errorMessage(err)}`),
        );
    },
    cancel: () => {
      if (inLeft() && filter.value) {
        filter.value = "";
        filterText = "";
        showList();
        commits.focus();
      } else if (inLeft()) void close();
      else filesCancel();
    },
  });

  // --- start ----------------------------------------------------------------
  b.info()
    .then((info) => {
      const t = rangeText(info);
      title.replaceChildren("History of ", el("strong", "", t.range));
      if (t.under) title.append(" · under ", el("span", "mono", t.under));
      if (info.limit > 0) title.append(` · at most ${info.limit}`);
      return reload();
    })
    .then(() => commits.focus())
    .catch((err) =>
      showError(`Could not open the history: ${errorMessage(err)}`, () =>
        b.quit(EXIT_ERROR),
      ),
    );
  hint = HINT;
  setHint();
}
