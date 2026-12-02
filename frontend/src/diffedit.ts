// DOM-free rules of an editable two-way diff (diffview.ts): which pane
// buttons a window has, when a pane counts as modified, and how a failed
// save is shown. Tested in diffedit.test.ts.

import type { Text } from "@codemirror/state";

/**
 * The kind of two-way diff window: "files" (a diff of files, from the
 * command line or a directory comparison), "scratch" (pasted text) or
 * "readonly" (Show changes: Git's versions, not files).
 */
export type DiffKind = "files" | "scratch" | "readonly";

export type PaneSide = "left" | "right";

/** How a save was asked for: the pane's Save button, or Ctrl/Cmd+S. */
export type SaveTrigger = "click" | "key";

/** Error codes from the backend (internal/gui/events.go). */
export const CODE_NOT_SAVEABLE = "notSaveable";
export const CODE_CHANGED_ON_DISK = "changedOnDisk";

/** The panes of kind can be edited. */
export function editable(kind: DiffKind): boolean {
  return kind !== "readonly";
}

/** The panes of kind have a Load button. */
export function hasLoad(kind: DiffKind): boolean {
  return kind !== "readonly";
}

/** The panes of kind have a Save button. */
export function hasSave(kind: DiffKind): boolean {
  return kind !== "readonly";
}

/**
 * Whether a pane's Save button is enabled. A file pane saves only its
 * edits; scratch keeps Save enabled so the backend can say why it refuses
 * (a placeholder for a future Save As). Closing asks only for modified
 * file panes.
 */
export function saveEnabled(kind: DiffKind, modified: boolean): boolean {
  return kind === "scratch" || (kind === "files" && modified);
}

/** Closing the window asks about unsaved edits (file panes only). */
export function asksOnClose(kind: DiffKind): boolean {
  return kind === "files";
}

/**
 * Whether a pane is modified: its text differs from the text last loaded
 * or saved. Undoing back to it, or retyping it, makes the pane clean again.
 * Documents are immutable, so keeping the saved one costs nothing, and
 * Text.eq returns at once when the lengths differ.
 */
export class Modified {
  private saved: Text;
  private state = false;

  constructor(saved: Text) {
    this.saved = saved;
  }

  get modified(): boolean {
    return this.state;
  }

  /** Re-checks against doc; returns whether the state changed. */
  update(doc: Text): boolean {
    const now = !doc.eq(this.saved);
    if (now === this.state) return false;
    this.state = now;
    return true;
  }

  /** doc was saved (or loaded): it is the new reference. */
  markSaved(doc: Text): void {
    this.saved = doc;
    this.state = false;
  }
}

/** The error code a rejected bound call carries (error.cause.code), if any. */
export function errorCode(err: unknown): string | undefined {
  const cause = (err as { cause?: unknown } | null)?.cause;
  const code = (cause as { code?: unknown } | null | undefined)?.code;
  return typeof code === "string" ? code : undefined;
}

/** A rejected call's message, without the "RuntimeError: " prefix. */
export function errorMessage(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}

/** How a failed save is shown. */
export interface SaveErrorDisplay {
  /** Text for the left part of the status bar. */
  status: string;
  /** Also show a dialog. */
  dialog: boolean;
}

/**
 * How to show a failed save of the pane named pane ("Left pane"). A
 * refusal the backend explains (notSaveable) goes to the status bar, and
 * to a dialog too when the Save button was clicked: Ctrl/Cmd+S does not
 * interrupt typing. Any other failure always gets both. (A file changed
 * on disk is not shown here: the view asks to overwrite it.)
 */
export function saveErrorDisplay(pane: string, err: unknown, trigger: SaveTrigger): SaveErrorDisplay {
  const message = errorMessage(err);
  if (errorCode(err) === CODE_NOT_SAVEABLE) return { status: `${pane}: ${message}`, dialog: trigger === "click" };
  return { status: `${pane}: could not save: ${message}`, dialog: true };
}

/** "Left pane" / "Right pane", for messages. */
export function paneLabel(side: PaneSide): string {
  return side === "left" ? "Left pane" : "Right pane";
}

/** The question before closing a directory list whose diff windows have unsaved edits. */
export function unsavedEntriesText(paths: readonly string[]): string {
  if (paths.length === 1) return `${paths[0]} has unsaved edits.\n\nClose anyway and discard them?`;
  return `${paths.length} files have unsaved edits:\n${paths.join("\n")}\n\nClose anyway and discard all of them?`;
}
