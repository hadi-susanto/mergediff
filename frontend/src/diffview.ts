// Two-pane diff: two files (mergediff LEFT RIGHT, a directory comparison's
// file), the scratch view (mergediff without arguments) or Show changes
// (read-only). Files and scratch are editable and compared again as the
// user types (recompare.ts); files are saved per pane.

import { Text } from "@codemirror/state";
import type { CopyChoice, PaneFile } from "../bindings/github.com/hadi-susanto/mergediff/internal/session/models";
import { EditorView, placeholder } from "@codemirror/view";
import { copyControl, copyKeys, type CopyControl } from "./copymenu.ts";
import { askSave, confirmDialog, showError } from "./dialogs.ts";
import { Comparison } from "./diffcompare.ts";
import { addDiffConnectors, CONNECTED_PANE } from "./diffconnectors.ts";
import type { ConnectorLayer } from "./connectorlayer.ts";
import {
  asksOnClose,
  changeReporter,
  editable,
  exclusive,
  hasLoad,
  hasSave,
  Modified,
  paneLabel,
  saveEnabled,
  saveErrorDisplay,
  saveWithOverwrite,
  type DiffKind,
  type SaveTrigger,
} from "./diffedit.ts";
import { ChangeNav } from "./diffnav.ts";
import { charMarks, diffMarks, diffSummary, shownBands, type DiffSide } from "./highlight.ts";
import { installShortcuts } from "./keys.ts";
import type { Rendered } from "./merge.ts";
import type { CharPair, CharSpan, MergeChunk } from "./model.ts";
import type { Direction } from "./nav.ts";
import { loadSpecs } from "./docload.ts";
import { installFileEdge, type FileEdgeBackend } from "./fileedge.ts";
import { createEditablePane, createReadOnlyPane, searchActions, targetView, type Pane } from "./panes.ts";
import { createDiffToolbar } from "./toolbar.ts";
import { diffTitle, errorMessage } from "./util.ts";

export interface DiffPaneSpec {
  title: string;
  tooltip: string;
  text: string;
  /** The file's line endings ("LF" / "CRLF"), shown while the pane has focus. */
  eol?: string;
}

export interface DiffViewOptions {
  /** Files (editable, saved per pane), scratch, or read-only (Show changes). */
  kind: DiffKind;
  left: DiffPaneSpec;
  right: DiffPaneSpec;
  /** Chunks of the initial texts (empty for scratch). */
  chunks: MergeChunk[];
  /** Compares the two texts again (Refresh); editable kinds only. */
  compare?: (left: string, right: string) => Promise<MergeChunk[]>;
  /** The character differences of each pair, in one call. */
  charDiffs(pairs: CharPair[]): Promise<CharSpan[][]>;
  /** Writes a pane (backend SaveSide); rejects with an error code when refused. */
  saveSide?(side: DiffSide, text: string, force: boolean): Promise<void>;
  /**
   * Shows the file dialog and loads the chosen file into side (backend
   * OpenFile); path "" when cancelled. Rejects when the file is refused.
   */
  openFile?(side: DiffSide): Promise<PaneFile>;
  /** A file was loaded into a pane: its detected language ("" = plain text). */
  languageLoaded?(id: string): void;
  /**
   * The ways to copy the path of the file behind side (backend
   * CopyChoices); with copy, the panes get a copy-path control (not scratch).
   */
  copyChoices?(side: DiffSide): Promise<CopyChoice[]>;
  /** Puts text on the clipboard. */
  copy?(text: string): Promise<void>;
  /** Sets the window's session title, "a.txt · Diff" or "a.txt ↔ b.txt · Diff", after a file diff loads a file. */
  setTitle?(title: string): void;
  close(): void;
  /**
   * Routes the window's close button to handler (files only), so closing
   * with unsaved edits asks first, like Close and Esc.
   */
  guardClose?(handler: () => void): void;
  /**
   * Tells the backend whether a file pane has unsaved edits (files only),
   * so the directory list that opened the window can ask before closing it.
   */
  setDirty?(dirty: boolean): void;
  /** Replaces the left part of the status bar. */
  status(text: string): void;
  /** Shows the focused pane's line endings in the status bar. */
  setEol?(eol: string): void;
  /**
   * Moving to the list's next / previous file at the last / first change
   * (a file opened from a directory comparison; not scratch).
   */
  edge?: FileEdgeBackend;
  /** Land on the last change instead of the first (came back with Shift+F7). */
  landLast?: boolean;
}

const SIDES: readonly DiffSide[] = ["left", "right"];
const SCRATCH_HINT = "Paste or type text into both panes; they are compared as you type";

/** Builds the two panes, toolbar and shortcuts of a diff or scratch view. */
export function renderDiffView(o: DiffViewOptions): Rendered {
  const scratch = o.kind === "scratch";
  const canEdit = editable(o.kind) && o.compare !== undefined;
  const specs = [o.left, o.right];

  const toolbar = createDiffToolbar(
    document.getElementById("toolbar-left")!,
    document.getElementById("toolbar-right")!,
    {
      refresh: canEdit ? () => void comparison.now() : undefined,
      change: (dir) => go(dir),
      close: () => void close(),
      // Esc would throw pasted text away, so it only closes a file diff.
      closeTitle: scratch ? "Close" : "Close (Esc)",
    },
  );
  const nav = new ChangeNav((n) => toolbar.update(n));
  // The bands between the panes follow the comparison shown (made once the panes exist).
  let connectors: ConnectorLayer | null = null;
  const comparison = new Comparison({
    compare: o.compare,
    charDiffs: o.charDiffs,
    status: o.status,
    shown: (starts) => nav.set(starts),
    redraw: () => connectors?.schedule(),
  });

  // Before the panes, which report their edits here.
  const files = paneFiles(o);
  const onEdit = EditorView.updateListener.of((u) => {
    if (!u.docChanged) return;
    nav.edited(u);
    comparison.edited();
  });
  // The focused pane's line endings go to the status bar.
  const trackEol = (spec: DiffPaneSpec) =>
    EditorView.updateListener.of((u) => {
      if (u.focusChanged && u.view.hasFocus && spec.eol) o.setEol?.(spec.eol);
    });

  const panesEl = document.getElementById("panes")!;
  panesEl.classList.add("panes-2");
  const panes = SIDES.map((side, i) => {
    const spec = specs[i];
    const shared = [diffMarks, charMarks, trackEol(spec)];
    const pane = canEdit
      ? createEditablePane(spec.title, spec.tooltip, spec.text, [
          ...shared,
          scratch ? placeholder(`Paste or type the ${side} text here`) : [],
          onEdit,
          files.tracker(i),
        ])
      : createReadOnlyPane(spec.title, spec.tooltip, spec.text, shared);
    panesEl.appendChild(pane.root);
    return pane;
  }) as [Pane, Pane];
  const views = panes.map((p) => p.view);
  const right = panes[1].view;
  comparison.attach(views);
  nav.attach(right);
  panes[1].root.classList.add(CONNECTED_PANE);
  connectors = addDiffConnectors(views[0], right, () => shownBands(comparison.compared, comparison.chunks));

  // Copy path, per pane (files and Show changes; scratch text has no file).
  const copyControls: (CopyControl | null)[] = [null, null];
  if (!scratch && o.copyChoices && o.copy) {
    const { copyChoices, copy } = o;
    panes.forEach((pane, i) => {
      const c = copyControl({
        choices: () => copyChoices(SIDES[i]),
        copy,
        restoreFocus: () => pane.view.focus(),
        keys: copyKeys(),
      });
      pane.afterTitle.appendChild(c.root);
      copyControls[i] = c;
    });
  }

  // Load, per pane: scratch takes the file's text (one undo step); a file
  // pane asks about unsaved edits, then switches to the file with a fresh
  // undo history.
  const load = async (i: number): Promise<void> => {
    if (!o.openFile || document.querySelector("dialog[open]")) return;
    const pane = panes[i];
    if (!(await files.settle(i))) return;
    let file: PaneFile;
    try {
      file = await o.openFile(SIDES[i]);
    } catch (err) {
      const message = `${paneLabel(SIDES[i])}: could not load: ${errorMessage(err)}`;
      o.status(message);
      showError(message);
      return;
    }
    if (!file.path) return; // cancelled
    const view = pane.view;
    if (scratch) {
      view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: file.text }, userEvent: "input.load" });
    } else {
      files.loaded(i, file);
      for (const tr of loadSpecs(view.state.doc, file.text)) view.dispatch(tr);
      specs[i].eol = file.eol;
      if (view.hasFocus) o.setEol?.(file.eol);
    }
    pane.title.textContent = file.name;
    pane.title.title = file.path;
    if (!scratch) o.setTitle?.(diffTitle(panes[0].title.textContent ?? "", panes[1].title.textContent ?? ""));
    o.languageLoaded?.(file.language);
    view.focus();
    await comparison.now();
    if (comparison.compared && !scratch) nav.land(false);
    o.status(comparison.compared ? `Loaded ${file.name} · ${diffSummary(comparison.chunks)}` : `Loaded ${file.name}`);
  };
  if (hasLoad(o.kind) && o.openFile) {
    panes.forEach((pane, i) => paneButton(pane, "Load", `Load a file into the ${SIDES[i]} pane`, () => void load(i)));
  }
  files.attach(panes); // after Load: Save is the header's last button

  // Closing (Close, Esc, the window's close button).
  let closing = false;
  const close = async (): Promise<void> => {
    if (closing || document.querySelector("dialog[open]")) return;
    closing = true;
    try {
      if (!(await files.settleAll())) return;
      o.close();
    } finally {
      closing = false;
    }
  };
  if (asksOnClose(o.kind)) o.guardClose?.(() => void close());

  // At the last / first change: the list's next / previous file
  // (fileedge.ts). A held F7 stops at the last change: only a fresh press
  // offers the next file.
  const edge = installFileEdge(scratch ? undefined : o.edge, {
    settle: () => files.settleAll(),
    anchor: (dir) => toolbar.changeButtons[dir === 1 ? 1 : 0],
    status: o.status,
    setInList: (on) => toolbar.setInList(on),
  });
  const go = (dir: Direction, repeat = false) => {
    if (!nav.move(dir) && !repeat) edge?.(dir);
  };

  const target = () => views.indexOf(targetView(views, right));
  installShortcuts({
    ...searchActions(views, right),
    next: (repeat) => go(1, repeat),
    prev: (repeat) => go(-1, repeat),
    cancel: scratch ? undefined : () => void close(),
    refresh: canEdit ? () => void comparison.now() : undefined,
    save: files.canSave ? () => void files.save(target(), "key") : undefined,
    copyDefault: () => void copyControls[target()]?.copyDefault(),
    copyMenu: () => void copyControls[target()]?.open(),
  });

  nav.set([]);
  const status = scratch ? SCRATCH_HINT : comparison.show(o.chunks);
  if (scratch) panes[0].view.focus();
  // After the first layout, so the panes are measured and scroll sync aligns them.
  else requestAnimationFrame(() => nav.land(true, o.landLast));
  return { status, views };
}

/** A button at the right end of a pane's header (Load, Save). */
function paneButton(pane: Pane, label: string, title: string, onClick: () => void): HTMLButtonElement {
  const b = document.createElement("button");
  b.className = "pane-btn";
  b.textContent = label;
  b.title = title;
  b.addEventListener("click", onClick);
  pane.actions.appendChild(b);
  return b;
}

/**
 * Each pane's file: whether it is modified (its text against the one
 * loaded or saved), its Save button and saving it, and asking about
 * unsaved edits before a file is let go.
 */
function paneFiles(o: DiffViewOptions) {
  const modified: Modified[] = [];
  const saveButtons: (HTMLButtonElement | null)[] = [null, null];
  const reportDirty = changeReporter(o.setDirty);
  let panes: [Pane, Pane] | null = null;
  const canSave = hasSave(o.kind) && o.saveSide !== undefined;

  const refreshHeader = (i: number) => {
    if (!panes) return;
    panes[i].title.classList.toggle("pane-modified", modified[i].modified);
    const b = saveButtons[i];
    if (b) b.disabled = !saveEnabled(o.kind, modified[i].modified);
    reportDirty(asksOnClose(o.kind) && modified.some((m) => m.modified));
  };

  // Save, per pane: the backend writes the file, or refuses with a reason
  // (scratch text, a side missing in a directory comparison). One at a time
  // per pane: a second click or Ctrl+S meanwhile does nothing.
  const save = exclusive(async (i: number, trigger: SaveTrigger): Promise<boolean> => {
    const saveSide = o.saveSide;
    if (!saveSide || !panes) return false;
    const side = SIDES[i];
    const pane = panes[i];
    const doc = pane.view.state.doc;
    try {
      const text = doc.toString();
      const saved = await saveWithOverwrite(
        (force) => saveSide(side, text, force),
        () =>
          confirmDialog(
            `${pane.title.textContent} changed on disk since it was opened. Overwrite it?`,
            "Overwrite",
            "Cancel",
          ),
      );
      if (!saved) return false;
    } catch (err) {
      const shown = saveErrorDisplay(paneLabel(side), err, trigger);
      o.status(shown.status);
      if (shown.dialog) showError(shown.status);
      return false;
    }
    modified[i].markSaved(doc);
    modified[i].update(pane.view.state.doc); // typed into while saving
    refreshHeader(i);
    o.status(`Saved ${pane.title.textContent}`);
    return true;
  }, false);

  // Asks about pane i's unsaved edits (a file pane): Save, Discard or
  // Cancel. False: keep the file (Cancel, Esc, or the save failed).
  const settle = async (i: number): Promise<boolean> => {
    if (!asksOnClose(o.kind) || !modified[i].modified || !panes) return true;
    const choice = await askSave(panes[i].title.textContent ?? "");
    if (choice === "Discard") return true;
    return choice === "Save" && (await save(i, "click"));
  };

  return {
    canSave,
    save,
    settle,
    /** Before the window lets its files go (closing, the list's next file): each pane, left first. */
    settleAll: async (): Promise<boolean> => (await settle(0)) && (await settle(1)),
    /** The listener that keeps pane i's modified state. */
    tracker: (i: number) =>
      EditorView.updateListener.of((u) => {
        if (u.docChanged && modified[i]?.update(u.state.doc)) refreshHeader(i);
      }),
    /** The panes exist: their texts are the saved ones; Save buttons are added. */
    attach(p: [Pane, Pane]) {
      panes = p;
      p.forEach((pane, i) => {
        modified[i] = new Modified(pane.view.state.doc);
        if (canSave) {
          saveButtons[i] = paneButton(
            pane,
            "Save",
            `Save ${pane.title.textContent} (Ctrl+S in this pane)`,
            () => void save(i, "click"),
          );
          refreshHeader(i);
        }
      });
    },
    /** A file was loaded into pane i: it is the saved text now. */
    loaded(i: number, file: PaneFile) {
      modified[i].markSaved(Text.of(file.text.split("\n")));
      refreshHeader(i);
      const b = saveButtons[i];
      if (b) b.title = `Save ${file.name} (Ctrl+S in this pane)`;
    },
  };
}
