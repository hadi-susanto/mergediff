// Show window (mergediff show): one Git commit. The header (subject, refs,
// author, date, message) sits in the toolbar, below it the files the commit
// changed, in the list the directory diff uses. Opening a file shows it
// before and after the commit in a read-only diff window (Backend.OpenCommitFile).

import type { NavRow } from "../bindings/github.com/hadi-susanto/mergediff/internal/gui/models";
import type { CopyChoice } from "../bindings/github.com/hadi-susanto/mergediff/internal/session/models";
import type { CommitView, FileChange } from "../bindings/github.com/hadi-susanto/mergediff/internal/session/history/models";
import { makeChangeList } from "./changelist.ts";
import { newListFilter } from "./filelist-core.ts";
import { renderCommitHeader } from "./commitpanel.ts";
import { showError } from "./dialogs.ts";
import { installShortcuts } from "./keys.ts";
import { listClose } from "./listwindow.ts";
import { ListedFiles, statsText } from "./show-core.ts";
import { errorMessage, EXIT_ERROR, EXIT_OK } from "./util.ts";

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

/** Builds the Show window into the page (index.html's toolbar, panes and status bar). */
export function renderShowView(o: ShowViewOptions): void {
  const statusLeft = document.getElementById("status-left")!;
  const statusRight = document.getElementById("status-right")!;
  const setHint = (text = HINT) => (statusLeft.textContent = text);
  setHint();
  statusRight.textContent = `mergediff ${o.version}`;

  // Whose files the list holds: opening uses that parent, not the one just
  // clicked whose files are still on their way.
  const listed = new ListedFiles();

  const files = makeChangeList({
    filter: newListFilter(),
    open: (path) => {
      const l = listed.listed;
      return l ? o.backend.open(l.parent, path) : Promise.resolve();
    },
    rowCopyChoices: o.backend.rowCopyChoices,
    copy: o.backend.copy,
    setHint,
    sendNavOrder: o.backend.setNavOrder,
  });
  const list = files.list;
  o.backend.onChildSwitched((path) => files.selectPath(path));

  const loadChanges = async (parent: number): Promise<void> => {
    const t = listed.want("", parent);
    let changes: FileChange[];
    try {
      changes = await o.backend.changes(parent);
    } catch (err) {
      if (listed.current(t)) {
        const msg = `Could not list the files: ${errorMessage(err)}`;
        files.message(msg);
        showError(msg);
      }
      return;
    }
    if (!listed.arrived(t)) return;
    files.setChanges(changes);
    statusRight.textContent = `${statsText(files.rows() ?? [])} · mergediff ${o.version}`;
  };

  const panes = document.getElementById("panes")!;
  panes.classList.add("panes-dir");
  panes.append(files.bar.root, list.root);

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
    copyDefault: files.copyDefault,
    copyMenu: files.copyMenu,
    // F7 opens a window: a held key opens one, not one per file.
    next: (repeat) => {
      if (!repeat) files.step(1);
    },
    prev: (repeat) => {
      if (!repeat) files.step(-1);
    },
    find: files.find,
    cancel: files.cancel(() => void close()),
  });

  const toolbar = document.getElementById("toolbar")!;
  toolbar.classList.add("toolbar-show");
  o.backend
    .commit()
    .then((c) => {
      document.getElementById("toolbar-left")!.replaceChildren(
        renderCommitHeader(c, {
          copy: o.backend.copy,
          parentChosen: (i) => {
            files.message("Loading…");
            void loadChanges(i);
          },
        }),
      );
      void loadChanges(0).then(() => list.focus());
    })
    .catch((err) =>
      showError(`Could not read the commit: ${errorMessage(err)}`, () =>
        o.backend.quit(EXIT_ERROR),
      ),
    );
}
