import { Compartment, Text, type Extension } from "@codemirror/state";
import { EditorView, type ViewUpdate } from "@codemirror/view";
import type { CopyChoice } from "../bindings/github.com/hadi-susanto/mergediff/internal/session/models";
import { mergeSegments } from "./alignment.ts";
import {
  applyNonConflicting,
  applySide,
  chunkField,
  chunkTracking,
  conflictsLeft,
  ignoreSide,
  initialResult,
  type Tracked,
} from "./chunks.ts";
import { copyControl, copyKeys, type CopyControl } from "./copymenu.ts";
import { askSave, confirmDialog, showError } from "./dialogs.ts";
import { ButtonStrip, type ChunkAction } from "./gutter.ts";
import {
  changedOn,
  charMarks,
  charMarkSet,
  lineOffset,
  resultHighlight,
  setCharMarks,
  sideClass,
  sideDecorations,
  type CharMarkInput,
} from "./highlight.ts";
import { installShortcuts } from "./keys.ts";
import { sliceLines, splitLines, type CharPair, type CharSpan, type MergeChunk, type Side, type Source } from "./model.ts";
import { landing, landingLast, step, targets, type Direction } from "./nav.ts";
import { fileEdge, type FileEdgeBackend } from "./fileedge.ts";
import { createEditablePane, createReadOnlyPane, searchActions, type Pane } from "./panes.ts";
import { ScrollSync } from "./scrollsync.ts";
import { CODE_CHANGED_ON_DISK, errorCode } from "./diffedit.ts";
import { createMergeToolbar, type MergeToolbarActions } from "./toolbar.ts";
import { CloseFlow } from "./closeflow.ts";
import { baseName, errorMessage, plural } from "./util.ts";

/** What the merge view needs from the backend. */
export interface MergeBackend {
  /**
   * Saves the result; a Conflicts-window file changed on disk since the
   * window opened (or last saved) is refused with code changedOnDisk
   * unless force is set.
   */
  save(result: string, force: boolean): Promise<void>;
  /** Closes the window with code; false when the backend refused (it has shown why). */
  quit(code: number): Promise<boolean>;
  /** The character differences of each pair, in one call. */
  charDiffs(pairs: CharPair[]): Promise<CharSpan[][]>;
  /**
   * Routes the window's close button to handler instead of closing (the
   * backend's close guard). Called once the view is ready.
   */
  guardClose(handler: () => void): void;
  /** Tells the backend whether the result has unsaved edits (optional). */
  setDirty?(dirty: boolean): void;
  /** The ways to copy the result file's path (backend CopyChoices "result"). */
  copyChoices?(): Promise<CopyChoice[]>;
  /** Puts text on the clipboard. */
  copy?(text: string): Promise<void>;
  /** Moving to the list's next / previous file at the last / first change (a merge from the Conflicts window). */
  edge?: FileEdgeBackend;
}

export interface MergeInput {
  paths: string[];
  base: string;
  local: string;
  remote: string;
  chunks: MergeChunk[];
  initialResult: string;
  autoApplied: boolean;
  /** Branch names for the side pane headers; empty: the file names. */
  localLabel?: string;
  remoteLabel?: string;
  /** The output file was edited since Git stopped: saving asks first. */
  editedOnDisk?: boolean;
  /** Open on the last change instead of the first (came back with Shift+F7). */
  landLast?: boolean;
}

/**
 * Highlights, in a side pane, the characters that side changed relative to
 * base, for chunks with lines on both. Runs once; marks arrive async.
 */
async function paintCharMarks(
  pane: Pane,
  side: Side,
  tracked: readonly Tracked[],
  base: string,
  text: string,
  charDiffs: MergeBackend["charDiffs"],
): Promise<void> {
  const baseLines = splitLines(base);
  const sideLines = splitLines(text);
  const doc = pane.view.state.doc;
  const marked = tracked.filter(
    (t) => changedOn(t.chunk, side) && sideClass(t.chunk, side) !== "added" && sideClass(t.chunk, side) !== "deleted",
  );
  if (marked.length === 0) return;
  // One call for the pane, not one per chunk.
  const results = await charDiffs(
    marked.map((t) => ({ left: sliceLines(baseLines, t.chunk.base), right: sliceLines(sideLines, t.chunk[side]) })),
  );
  const inputs = marked.map(
    (t, i): CharMarkInput => ({
      offset: lineOffset(doc, t.chunk[side].start),
      spans: results[i] ?? [],
      kind: "insert",
      cls: `md-char-${sideClass(t.chunk, side)}`,
    }),
  );
  pane.view.dispatch({ effects: setCharMarks.of(charMarkSet(inputs)) });
}

/** What a rendered view hands back to main. */
export interface Rendered {
  /** Static status-bar text. */
  status: string;
  /** The editors, e.g. for applying the language. */
  views: EditorView[];
}

/** Builds the three-pane merge view. */
export function renderMerge(input: MergeInput, backend: MergeBackend): Rendered {
  const [, localPath = "", remotePath = "", mergedPath = ""] = input.paths;
  const init = initialResult(input.chunks, input.base, input.local, input.remote, input.autoApplied);
  if (init.doc !== input.initialResult) {
    // Both sides implement the same layout; a mismatch is a bug.
    console.error("initial result differs from the backend's", { frontend: init.doc, backend: input.initialResult });
  }
  // The result as it opened, to tell whether it was edited: Text.eq is
  // cheap, where turning the document into a string on every keystroke
  // is not (10,000-line files).
  // After a save that leaves the window open (a failed switch to the next
  // file), the saved text.
  let savedText = Text.of(init.doc.split("\n"));
  const edited = (doc: Text): boolean => !doc.eq(savedText);

  // Side panes: their line highlights depend on chunk states (resolved
  // chunks fade), so they sit in a compartment repainted when states change.
  const sideDeco = { local: new Compartment(), remote: new Compartment() };
  const localPane = createReadOnlyPane(`Local (yours) · ${input.localLabel || baseName(localPath)}`, localPath, input.local, [
    sideDeco.local.of([]),
    charMarks,
  ]);
  const remotePane = createReadOnlyPane(`Remote (theirs) · ${input.remoteLabel || baseName(remotePath)}`, remotePath, input.remote, [
    sideDeco.remote.of([]),
    charMarks,
  ]);
  const paintSides = (tracked: readonly Tracked[]) => {
    for (const [side, pane] of [
      ["local", localPane],
      ["remote", remotePane],
    ] as const) {
      const deco: Extension = EditorView.decorations.of(sideDecorations(pane.view.state.doc, tracked, side));
      pane.view.dispatch({ effects: sideDeco[side].reconfigure(deco) });
    }
  };
  paintSides(init.tracked);

  const onAction = (index: number, side: Side, action: ChunkAction) => {
    const state = result.view.state;
    const spec = action === "apply" ? applySide(state, index, side) : ignoreSide(state, index, side);
    if (spec) result.view.dispatch(spec);
    result.view.focus();
  };
  // Created once the Result editor exists (they draw connectors to it).
  let localStrip: ButtonStrip | null = null;
  let remoteStrip: ButtonStrip | null = null;

  /** Moves the cursor to the previous / next change or conflict; false when there is none. */
  const goTo = (kind: "change" | "conflict", dir: Direction): boolean => {
    const state = result.view.state;
    const tracked = state.field(chunkField);
    const starts = targets(tracked, kind).map((i) => tracked[i].from);
    const k = step(starts, state.selection.main.head, dir);
    if (k >= 0) {
      result.view.dispatch({
        selection: { anchor: starts[k] },
        effects: EditorView.scrollIntoView(starts[k], { y: "center" }),
      });
    }
    result.view.focus();
    return k >= 0;
  };
  // At the last / first change: the list's next / previous file (fileedge.ts).
  let edge: ((dir: Direction) => void) | null = null;

  let editedOnDisk = input.editedOnDisk;
  // Whether the backend was told the result has unsaved edits.
  let dirty = false;
  const markDirty = (now: boolean): void => {
    if (now === dirty || !backend.setDirty) return;
    dirty = now;
    backend.setDirty(now);
  };
  // A save (or save and close) in progress: a second click or Ctrl+S waits
  // for nothing and does nothing.
  let saving = false;
  /**
   * Saves the result after its confirmations (edited since Git stopped,
   * conflicts left); returns whether it was saved and how many conflicts
   * are left.
   */
  const saveResult = async (): Promise<{ saved: boolean; left: number }> => {
    if (saving) return { saved: false, left: 0 };
    saving = true;
    try {
      return await saveResultOnce();
    } finally {
      saving = false;
    }
  };
  const saveResultOnce = async (): Promise<{ saved: boolean; left: number }> => {
    if (editedOnDisk) {
      const ok = await confirmDialog(
        "This file was edited since Git stopped.\n\nSave the result and replace those edits?",
        "Save",
        "Keep editing",
      );
      if (!ok) return { saved: false, left: 0 };
    }
    const left = conflictsLeft(result.view.state.field(chunkField));
    if (left > 0) {
      const ok = await confirmDialog(
        `${plural(left, "conflict")} ${left === 1 ? "is" : "are"} still unresolved.\n\nSave anyway? Git will treat the merge as not resolved.`,
        "Save anyway",
        "Keep editing",
      );
      if (!ok) return { saved: false, left };
    }
    const doc = result.view.state.doc;
    let force = false;
    for (;;) {
      try {
        await backend.save(doc.toString(), force);
        break;
      } catch (err) {
        if (errorCode(err) === CODE_CHANGED_ON_DISK && !force) {
          const ok = await confirmDialog(
            `${baseName(mergedPath)} changed on disk since this window opened. Overwrite it?`,
            "Overwrite",
            "Keep editing",
          );
          if (!ok) return { saved: false, left };
          force = true;
          continue;
        }
        showError(`Could not save the result:\n${errorMessage(err)}`);
        return { saved: false, left };
      }
    }
    savedText = doc;
    editedOnDisk = false;
    markDirty(edited(result.view.state.doc)); // typed into while saving
    return { saved: true, left };
  };

  // Save-and-close and Cancel: one at a time, nothing once the window is
  // closing (Cancel right after Save must not make Git see "cancelled").
  const closeFlow = new CloseFlow({
    save: saveResult,
    saving: () => saving,
    edited: () => edited(result.view.state.doc),
    confirmDiscard: () => confirmDialog("Discard your changes to the result?", "Discard", "Keep editing"),
    quit: (code) => backend.quit(code),
  });

  // Before moving to the list's next file: unsaved result edits ask Save,
  // Discard or Cancel. False: stay.
  const settleUnsaved = async (): Promise<boolean> => {
    if (!edited(result.view.state.doc)) return true;
    const choice = await askSave(baseName(mergedPath));
    if (choice === "Discard") return true;
    return choice === "Save" && (await saveResult()).saved;
  };

  const actions: MergeToolbarActions = {
    apply(source: Source) {
      const spec = applyNonConflicting(result.view.state, source);
      if (spec) result.view.dispatch(spec);
      result.view.focus();
    },
    change: (dir, repeat = false) => {
      // A held F7 stops at the last change: only a fresh press offers the next file.
      if (!goTo("change", dir) && !repeat) edge?.(dir);
    },
    conflict: (dir) => goTo("conflict", dir),
    save: () => closeFlow.saveAndClose(),
    cancel: () => closeFlow.cancel(),
  };
  const toolbar = createMergeToolbar(document.getElementById("toolbar-left")!, document.getElementById("toolbar-right")!, actions);
  if (backend.edge) {
    const edgeBackend = backend.edge;
    edge = fileEdge({
      ...edgeBackend,
      settle: settleUnsaved,
      anchor: (dir) => toolbar.changeButtons[dir === 1 ? 1 : 0],
      status: (text) => (document.getElementById("status-left")!.textContent = text),
    });
    edgeBackend
      .adjacent(1)
      .then((a) => toolbar.setInList(a.inList))
      // Only logged: the ↑ / ↓ buttons then follow the changes alone.
      .catch((err) => console.error("asking for the list failed", err));
  }

  const refresh = (tracked: readonly Tracked[]) => {
    toolbar.update(tracked);
    localStrip?.update(tracked);
    remoteStrip?.update(tracked);
  };

  let sync: ScrollSync | null = null;
  const onResultUpdate = (u: ViewUpdate) => {
    if (u.docChanged) markDirty(edited(u.state.doc));
    const before = u.startState.field(chunkField);
    const after = u.state.field(chunkField);
    if (u.docChanged || u.geometryChanged || u.viewportChanged) {
      localStrip?.schedule();
      remoteStrip?.schedule();
    }
    if (u.docChanged || before !== after) {
      sync?.invalidate();
      // Keep the side panes aligned with the result while it changes.
      if (u.docChanged) requestAnimationFrame(() => sync?.alignTo(1));
    }
    if (before === after) return;
    // Fade resolved chunks in the side panes too.
    if (after.some((t, i) => t.local !== before[i].local || t.remote !== before[i].remote)) paintSides(after);
    refresh(after);
  };

  const result = createEditablePane("Result · editable", mergedPath, init.doc, [
    chunkTracking(init.tracked),
    resultHighlight,
    EditorView.updateListener.of(onResultUpdate),
  ]);

  // Copy path: the result only, the real file (Local and Remote are Git's
  // temporary files or stages).
  let copyResult: CopyControl | null = null;
  if (backend.copyChoices && backend.copy) {
    copyResult = copyControl({
      choices: backend.copyChoices,
      copy: backend.copy,
      restoreFocus: () => result.view.focus(),
      keys: copyKeys(),
    });
    result.afterTitle.appendChild(copyResult.root);
  }

  localStrip = new ButtonStrip("local", localPane.view, result.view, onAction);
  remoteStrip = new ButtonStrip("remote", remotePane.view, result.view, onAction);

  const panes = document.getElementById("panes")!;
  panes.classList.add("panes-3");
  panes.append(localPane.root, localStrip.root, result.root, remoteStrip.root, remotePane.root);
  refresh(init.tracked);

  sync = new ScrollSync([localPane.view, result.view, remotePane.view], () =>
    mergeSegments(input.chunks, result.view.state.field(chunkField), result.view.state.doc),
  );
  window.addEventListener("resize", () => {
    sync?.alignTo(1);
    localStrip?.schedule();
    remoteStrip?.schedule();
  });

  installShortcuts({
    ...searchActions([localPane.view, result.view, remotePane.view], result.view),
    save: () => void actions.save(),
    next: (repeat) => actions.change(1, repeat),
    prev: (repeat) => actions.change(-1, repeat),
    applyAll: () => actions.apply("both"),
    copyDefault: () => void copyResult?.copyDefault(),
    copyMenu: () => void copyResult?.open(),
    cancel: () => {
      if (!toolbar.closeMenu()) void actions.cancel();
    },
  });

  // The window's close button behaves like Cancel: it asks before
  // discarding edits. Ignored while a dialog is already open.
  backend.guardClose(() => {
    if (!document.querySelector("dialog[open]")) void actions.cancel();
  });

  // Only logged: character highlights are cosmetic; the chunks stand.
  const logCharDiffError = (err: unknown) => console.error("character diff failed", err);
  paintCharMarks(localPane, "local", init.tracked, input.base, input.local, backend.charDiffs).catch(logCharDiffError);
  paintCharMarks(remotePane, "remote", init.tracked, input.base, input.remote, backend.charDiffs).catch(logCharDiffError);
  result.view.focus();
  // Open on the first unresolved conflict (else the first change), as the
  // conflict / change buttons would go to it. After the first layout, so
  // scroll sync aligns the side panes.
  requestAnimationFrame(() => {
    const tracked = result.view.state.field(chunkField);
    const k = input.landLast ? landingLast(tracked) : landing(tracked);
    if (k < 0) return;
    const pos = tracked[k].from;
    result.view.dispatch({ selection: { anchor: pos }, effects: EditorView.scrollIntoView(pos, { y: "center" }) });
  });

  let local = 0;
  let remote = 0;
  let both = 0;
  let conflicts = 0;
  for (const c of input.chunks) {
    if (c.kind === "local") local++;
    else if (c.kind === "remote") remote++;
    else if (c.kind === "both") both++;
    else if (c.kind === "conflict") conflicts++;
  }
  const nonConflicting = local + remote + both;
  const changes = nonConflicting + conflicts;
  const status =
    changes === 0
      ? "No changes"
      : `${plural(changes, "change")} · ${nonConflicting} non-conflicting · ${plural(conflicts, "conflict")}`;
  return { status, views: [localPane.view, result.view, remotePane.view] };
}
