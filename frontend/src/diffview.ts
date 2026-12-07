// Two-pane diff: two files (mergediff LEFT RIGHT, a directory comparison's
// file), the scratch view (mergediff without arguments) or Show changes
// (read-only). Files and scratch are editable and compared again as the
// user types (recompare.ts); files are saved per pane.

import { Text } from "@codemirror/state";
import type { CopyChoice, PaneFile } from "../bindings/github.com/hadi-susanto/mergediff/internal/session/models";
import { EditorView, placeholder } from "@codemirror/view";
import { diffSegments, lineIndexCount } from "./alignment.ts";
import { copyControl, copyKeys, type CopyControl } from "./copymenu.ts";
import { askSave, confirmDialog, showError } from "./dialogs.ts";
import {
  asksOnClose,
  CODE_CHANGED_ON_DISK,
  editable,
  errorCode,
  exclusive,
  hasLoad,
  hasSave,
  Modified,
  paneLabel,
  saveEnabled,
  saveErrorDisplay,
  type DiffKind,
  type SaveTrigger,
} from "./diffedit.ts";
import {
  charMarks,
  charMarkSet,
  diffClass,
  diffLineMarks,
  diffSummary,
  diffMarks,
  lineOffset,
  setCharMarks,
  setDiffMarks,
  type CharMarkInput,
  type DiffSide,
} from "./highlight.ts";
import { installShortcuts } from "./keys.ts";
import type { Rendered } from "./merge.ts";
import { sliceLines, splitLines, type CharPair, type CharSpan, type MergeChunk } from "./model.ts";
import { mapLines, step, type Direction } from "./nav.ts";
import { loadSpecs } from "./docload.ts";
import { fileEdge, type FileEdgeBackend } from "./fileedge.ts";
import { createEditablePane, createReadOnlyPane, searchActions, targetView, type Pane } from "./panes.ts";
import { browserClock, Recompare } from "./recompare.ts";
import { ScrollSync } from "./scrollsync.ts";
import { changeNavButtons } from "./toolbar.ts";
import { errorMessage } from "./util.ts";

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
  /** Sets the window title, "left ↔ right" after a file diff loads a file. */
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
const MANUAL_HINT = "Large diff: press F5 to compare";

/** Builds the two panes, toolbar and shortcuts of a diff or scratch view. */
export function renderDiffView(o: DiffViewOptions): Rendered {
  const scratch = o.kind === "scratch";
  const canEdit = editable(o.kind) && o.compare !== undefined;
  let chunks: MergeChunk[] = [];
  let compared = false; // a comparison is shown (initial diff, or after Refresh)
  let starts: number[] = []; // right-pane first lines of the changes, for navigation
  let generation = 0; // bumps on every comparison or edit; stale async work checks it

  const panesEl = document.getElementById("panes")!;
  panesEl.classList.add("panes-2");

  // An edit keeps the highlights (they map through it) until the texts are
  // compared again; meanwhile the panes scroll proportionally.
  const onEdit = EditorView.updateListener.of((u) => {
    if (!u.docChanged) return;
    // F7 steps through the right pane's change starts: they follow its
    // edits until the next comparison replaces them.
    if (u.view === right.view) starts = mapLines(starts, u.startState.doc, u.state.doc, u.changes);
    compared = false;
    generation++;
    sync.invalidate();
    recompare.edited();
    if (recompare.manual) o.status(MANUAL_HINT);
  });
  // Modified state per pane: its text against the one loaded or saved.
  const modified: Modified[] = [];
  const saveButtons: (HTMLButtonElement | null)[] = [null, null];
  let reportedDirty = false;
  const refreshHeader = (i: number) => {
    const pane = i === 0 ? left : right;
    pane.title.classList.toggle("pane-modified", modified[i].modified);
    const b = saveButtons[i];
    if (b) b.disabled = !saveEnabled(o.kind, modified[i].modified);
    const dirty = asksOnClose(o.kind) && modified.some((m) => m.modified);
    if (dirty !== reportedDirty) {
      reportedDirty = dirty;
      o.setDirty?.(dirty);
    }
  };
  const trackModified = (i: number) =>
    EditorView.updateListener.of((u) => {
      if (u.docChanged && modified[i].update(u.state.doc)) refreshHeader(i);
    });
  // The focused pane's line endings go to the status bar.
  const trackEol = (spec: DiffPaneSpec) =>
    EditorView.updateListener.of((u) => {
      if (u.focusChanged && u.view.hasFocus && spec.eol) o.setEol?.(spec.eol);
    });

  const [left, right] = SIDES.map((side, i) => {
    const spec = side === "left" ? o.left : o.right;
    const shared = [diffMarks, charMarks, trackEol(spec)];
    const pane = canEdit
      ? createEditablePane(spec.title, spec.tooltip, spec.text, [
          ...shared,
          scratch ? placeholder(`Paste or type the ${side} text here`) : [],
          onEdit,
          trackModified(i),
        ])
      : createReadOnlyPane(spec.title, spec.tooltip, spec.text, shared);
    modified.push(new Modified(pane.view.state.doc));
    panesEl.appendChild(pane.root);
    return pane;
  }) as [Pane, Pane];
  const views = [left.view, right.view];

  // Copy path, per pane (files and Show changes; scratch text has no file).
  const copyControls: (CopyControl | null)[] = [null, null];
  if (!scratch && o.copyChoices && o.copy) {
    const { copyChoices, copy } = o;
    [left, right].forEach((pane, i) => {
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

  // Save, per pane: the backend writes the file, or refuses with a reason
  // (scratch text, a side missing in a directory comparison). One at a time
  // per pane: a second click or Ctrl+S meanwhile does nothing.
  const saveNow = async (i: number, trigger: SaveTrigger, force = false): Promise<boolean> => {
    if (!o.saveSide) return false;
    const side = SIDES[i];
    const pane = i === 0 ? left : right;
    const doc = pane.view.state.doc;
    try {
      await o.saveSide(side, doc.toString(), force);
    } catch (err) {
      if (errorCode(err) === CODE_CHANGED_ON_DISK) {
        const name = pane.title.textContent;
        if (await confirmDialog(`${name} changed on disk since it was opened. Overwrite it?`, "Overwrite", "Cancel"))
          return saveNow(i, trigger, true);
        return false;
      }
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
  };
  const save = exclusive(saveNow, false);

  // Before the window lets its files go (closing, moving to the list's
  // next file): each file pane with unsaved edits, left first, asks Save,
  // Discard or Cancel. False: stay (Cancel, Esc, or the save failed).
  const settleUnsaved = async (): Promise<boolean> => {
    if (!asksOnClose(o.kind)) return true;
    for (const i of [0, 1]) {
      if (!modified[i].modified) continue;
      const name = (i === 0 ? left : right).title.textContent;
      const choice = await askSave(name ?? "");
      if (choice === "Save" && (await save(i, "click"))) continue;
      if (choice !== "Discard") return false;
    }
    return true;
  };

  // Closing (Close, Esc, the window's close button).
  let closing = false;
  const close = async (): Promise<void> => {
    if (closing || document.querySelector("dialog[open]")) return;
    closing = true;
    try {
      if (!(await settleUnsaved())) return;
      o.close();
    } finally {
      closing = false;
    }
  };
  if (asksOnClose(o.kind)) o.guardClose?.(() => void close());
  // Load, per pane: scratch takes the file's text (one undo step); a file
  // pane asks about unsaved edits, then switches to the file with a fresh
  // undo history.
  const load = async (i: number): Promise<void> => {
    if (!o.openFile || document.querySelector("dialog[open]")) return;
    const pane = i === 0 ? left : right;
    const spec = i === 0 ? o.left : o.right;
    if (asksOnClose(o.kind) && modified[i].modified) {
      const choice = await askSave(pane.title.textContent ?? "");
      if (choice === null) return;
      if (choice === "Save" && !(await save(i, "click"))) return;
    }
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
      modified[i].markSaved(Text.of(file.text.split("\n")));
      for (const tr of loadSpecs(view.state.doc, file.text)) view.dispatch(tr);
      refreshHeader(i);
      spec.eol = file.eol;
      if (view.hasFocus) o.setEol?.(file.eol);
      const b = saveButtons[i];
      if (b) b.title = `Save ${file.name} (Ctrl+S in this pane)`;
    }
    pane.title.textContent = file.name;
    pane.title.title = file.path;
    if (!scratch) o.setTitle?.(`${left.title.textContent} ↔ ${right.title.textContent}`);
    o.languageLoaded?.(file.language);
    view.focus();
    await recompare.now();
    if (compared && !scratch) land(false);
    o.status(compared ? `Loaded ${file.name} · ${diffSummary(chunks)}` : `Loaded ${file.name}`);
  };
  if (hasLoad(o.kind) && o.openFile) {
    [left, right].forEach((pane, i) => {
      const b = document.createElement("button");
      b.className = "pane-btn";
      b.textContent = "Load";
      b.title = `Load a file into the ${SIDES[i]} pane`;
      b.addEventListener("click", () => void load(i));
      pane.actions.appendChild(b);
    });
  }
  if (hasSave(o.kind) && o.saveSide) {
    [left, right].forEach((pane, i) => {
      const b = document.createElement("button");
      b.className = "pane-btn";
      b.textContent = "Save";
      b.title = `Save ${pane.title.textContent} (Ctrl+S in this pane)`;
      b.addEventListener("click", () => void save(i, "click"));
      pane.actions.appendChild(b);
      saveButtons[i] = b;
      refreshHeader(i);
    });
  }

  // Without a current comparison the panes scroll proportionally as a whole.
  const sync = new ScrollSync(views, () =>
    compared && chunks.length > 0
      ? diffSegments(chunks)
      : [[{ start: 0, end: lineIndexCount(left.view.state.doc) }, { start: 0, end: lineIndexCount(right.view.state.doc) }]],
  );
  window.addEventListener("resize", () => sync.alignTo(1));

  // Navigation steps from the line at the middle of the right pane, or from
  // the last change visited if the user has not scrolled since.
  let visited = -1;
  let visitedScroll = -1;
  // At the last / first change: the list's next / previous file (fileedge.ts).
  let edge: ((dir: Direction) => void) | null = null;
  let inList = false; // the window shows a file of a list (asked once)
  // A held F7 stops at the last change: only a fresh press offers the next file.
  const go = (dir: Direction, repeat = false) => {
    if (!move(dir) && !repeat) edge?.(dir);
  };
  // Moves to the next / previous change; false when there is none.
  const move = (dir: Direction): boolean => {
    const view = right.view;
    const el = view.scrollDOM;
    let k: number;
    if (visited >= 0 && Math.abs(el.scrollTop - visitedScroll) < 1) {
      k = visited + dir;
      if (k < 0 || k >= starts.length) return false;
    } else {
      const middle = el.getBoundingClientRect().top + el.clientHeight / 2 - view.documentTop;
      const line = view.state.doc.lineAt(view.lineBlockAtHeight(middle).from).number - 1;
      k = step(starts, line, dir);
      if (k < 0) return false;
    }
    const pos = lineOffset(view.state.doc, starts[k]);
    view.dispatch({ effects: EditorView.scrollIntoView(pos, { y: "center" }) });
    visited = k;
    requestAnimationFrame(() => (visitedScroll = el.scrollTop));
    return true;
  };
  // Opening (and Load) lands on the first change: the caret goes to it in
  // the right pane and it is scrolled to the centre, as F7 would; the next
  // F7 goes to the second change. focus: also focus the right pane. last:
  // the last change instead (came back from the list's next file).
  const land = (focus: boolean, last = false) => {
    const view = right.view;
    if (starts.length > 0) {
      const k = last ? starts.length - 1 : 0;
      const pos = lineOffset(view.state.doc, starts[k]);
      view.dispatch({ selection: { anchor: pos }, effects: EditorView.scrollIntoView(pos, { y: "center" }) });
      visited = k;
      requestAnimationFrame(() => (visitedScroll = view.scrollDOM.scrollTop));
    }
    if (focus) view.focus();
  };

  const toolbarLeft = document.getElementById("toolbar-left")!;
  const nav = document.createElement("div");
  nav.className = "btn-group";
  const navButtons = changeNavButtons(go);
  nav.append(...navButtons);
  const setStarts = (next: number[]) => {
    starts = next;
    visited = -1;
    // In a list's file the buttons also lead to the next / previous file.
    for (const b of navButtons) b.disabled = starts.length === 0 && !inList;
  };
  if (o.edge && !scratch) {
    const backend = o.edge;
    edge = fileEdge({
      ...backend,
      settle: settleUnsaved,
      anchor: (dir) => navButtons[dir === 1 ? 1 : 0],
      status: o.status,
    });
    backend
      .adjacent(1)
      .then((a) => {
        inList = a.inList;
        for (const b of navButtons) b.disabled = starts.length === 0 && !inList;
      })
      // Only logged: the ↑ / ↓ buttons then follow the changes alone.
      .catch((err) => console.error("asking for the list failed", err));
  }

  const compareNow = async () => {
    if (!o.compare) return;
    const docs = views.map((v) => v.state.doc);
    let next: MergeChunk[];
    try {
      next = await o.compare(docs[0].toString(), docs[1].toString());
    } catch (err) {
      o.status(`Could not compare the texts: ${errorMessage(err)}`);
      return;
    }
    // Typed into while comparing: these chunks describe older text, and
    // the edit has asked for another comparison.
    if (views.some((v, i) => v.state.doc !== docs[i])) return;
    show(next);
    if (recompare.manual) o.status(`${diffSummary(chunks)} · ${MANUAL_HINT}`);
  };
  const recompare = new Recompare(compareNow, browserClock, () => o.status(MANUAL_HINT));
  const refresh = () => recompare.now();
  if (canEdit) {
    const button = document.createElement("button");
    button.className = "btn";
    button.textContent = "⟳ Refresh";
    button.title = "Compare the two texts (F5 or Ctrl+Enter)";
    button.addEventListener("click", () => void refresh());
    toolbarLeft.appendChild(button);
  }
  toolbarLeft.appendChild(nav);

  const closeButton = document.createElement("button");
  closeButton.className = "btn btn-primary";
  closeButton.textContent = "Close";
  // Esc would throw pasted text away, so it only closes a file diff.
  closeButton.title = scratch ? "Close" : "Close (Esc)";
  closeButton.addEventListener("click", () => void close());
  document.getElementById("toolbar-right")!.appendChild(closeButton);
  installShortcuts({
    ...searchActions(views, right.view),
    next: (repeat) => go(1, repeat),
    prev: (repeat) => go(-1, repeat),
    cancel: scratch ? undefined : () => void close(),
    refresh: canEdit ? () => void refresh() : undefined,
    save: hasSave(o.kind) && o.saveSide ? () => void save(views.indexOf(targetView(views, right.view)), "key") : undefined,
    copyDefault: () => void copyControls[views.indexOf(targetView(views, right.view))]?.copyDefault(),
    copyMenu: () => void copyControls[views.indexOf(targetView(views, right.view))]?.open(),
  });

  function show(next: MergeChunk[]): string {
    chunks = next;
    compared = true;
    const gen = ++generation;
    SIDES.forEach((side, i) => {
      views[i].dispatch({ effects: setDiffMarks.of(diffLineMarks(views[i].state.doc, chunks, side)) });
    });
    setStarts(chunks.filter((c) => c.kind !== "unchanged").map((c) => c.remote.start));
    sync.invalidate();
    sync.alignTo(1);
    paintCharMarks(chunks, views[0].state.doc, views[1].state.doc, o.charDiffs)
      .then(([l, r]) => {
        if (gen !== generation) return; // edited or compared again meanwhile
        views[0].dispatch({ effects: setCharMarks.of(l) });
        views[1].dispatch({ effects: setCharMarks.of(r) });
      })
      // Only logged: character highlights are cosmetic; the line diff stands.
      .catch((err) => console.error("character diff failed", err));
    const summary = diffSummary(chunks);
    o.status(summary);
    return summary;
  }

  setStarts([]);
  const status = scratch ? SCRATCH_HINT : show(o.chunks);
  if (scratch) left.view.focus();
  // After the first layout, so the panes are measured and scroll sync aligns them.
  else requestAnimationFrame(() => land(true, o.landLast));
  return { status, views };
}

/** Character marks for a diff: deleted spans on the left, inserted on the right. */
async function paintCharMarks(
  chunks: readonly MergeChunk[],
  leftDoc: Text,
  rightDoc: Text,
  charDiffs: DiffViewOptions["charDiffs"],
) {
  const leftLines = splitLines(leftDoc.toString());
  const rightLines = splitLines(rightDoc.toString());
  const modified = chunks.filter((c) => c.kind !== "unchanged" && diffClass(c) === "modified");
  // One call for the comparison, not one per chunk.
  const results =
    modified.length === 0
      ? []
      : await charDiffs(modified.map((c) => ({ left: sliceLines(leftLines, c.local), right: sliceLines(rightLines, c.remote) })));
  const inputs = (doc: Text, kind: CharSpan["kind"]): CharMarkInput[] =>
    modified.map((c, i) => ({
      offset: lineOffset(doc, (kind === "delete" ? c.local : c.remote).start),
      spans: results[i] ?? [],
      kind,
      cls: "md-char-modified",
    }));
  return [charMarkSet(inputs(leftDoc, "delete")), charMarkSet(inputs(rightDoc, "insert"))] as const;
}
