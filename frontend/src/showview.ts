// Show window (mergediff show): one Git commit. The header (subject, refs,
// author, date, message) sits in the toolbar, below it the files the commit
// changed, in the list the directory diff uses. Opening a file shows it
// before and after the commit in a read-only diff window (Backend.OpenCommitFile).

import type {
  CommitView,
  FileChange,
} from "../bindings/github.com/hadi-susanto/mergediff/internal/session/history/models";
import { changeListWindow, type ChangeListBackend } from "./changelist.ts";
import { renderCommitHeader } from "./commitpanel.ts";
import { showError } from "./dialogs.ts";
import { ListedFiles, statsText } from "./show-core.ts";
import { errorMessage, EXIT_ERROR } from "./util.ts";

/** What the Show window needs from the backend and the window. */
export interface ShowBackend extends Omit<ChangeListBackend, "open"> {
  commit(): Promise<CommitView>;
  /** The files the commit changed against its parent number parent (0-based). */
  changes(parent: number): Promise<FileChange[]>;
  open(parent: number, path: string): Promise<void>;
}

export interface ShowViewOptions {
  version: string;
  backend: ShowBackend;
}

const HINT = "Double-click or Enter to open the file diff · F7 / Shift+F7 next / previous file";

/** Builds the Show window into the page (index.html's toolbar, panes and status bar). */
export function renderShowView(o: ShowViewOptions): void {
  // Whose files the list holds: opening uses that parent, not the one just
  // clicked whose files are still on their way.
  const listed = new ListedFiles();
  const { files, status } = changeListWindow({
    version: o.version,
    hint: HINT,
    backend: {
      ...o.backend,
      open: (path) => {
        const l = listed.listed;
        return l ? o.backend.open(l.parent, path) : Promise.resolve();
      },
    },
  });

  const loadChanges = async (parent: number): Promise<void> => {
    const t = listed.want("", parent);
    let changes: FileChange[];
    try {
      changes = await o.backend.changes(parent);
    } catch (err) {
      if (listed.current(t)) {
        const msg = `Could not list the files: ${errorMessage(err)}`;
        files.list.showMessage(msg);
        showError(msg);
      }
      return;
    }
    if (!listed.arrived(t)) return;
    files.setChanges(changes);
    status.setRight(statsText(files.rows() ?? []));
  };

  o.backend
    .commit()
    .then((c) => {
      document.getElementById("toolbar-left")!.replaceChildren(
        renderCommitHeader(c, {
          copy: o.backend.copy,
          parentChosen: (i) => {
            files.list.showMessage("Loading…");
            void loadChanges(i);
          },
        }),
      );
      void loadChanges(0).then(() => files.list.focus());
    })
    .catch((err) => showError(`Could not read the commit: ${errorMessage(err)}`, () => o.backend.quit(EXIT_ERROR)));
}
