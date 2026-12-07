// Closing windows: the merge window's Save (and close) and Cancel, and
// whether a list window may close. DOM-free; tested in closeflow.test.ts.

import { EXIT_CANCEL, EXIT_OK, openWindowsText } from "./util.ts";

/** What the close flow needs from the merge window. */
export interface CloseFlowDeps {
  /** Saves the result after its confirmations: whether it was saved and how many conflicts are left. */
  save(): Promise<{ saved: boolean; left: number }>;
  /** Whether a save is in progress (also one started elsewhere, e.g. before moving to the next file). */
  saving(): boolean;
  /** Whether the result has unsaved edits. */
  edited(): boolean;
  /** Asks whether to discard the edits. */
  confirmDiscard(): Promise<boolean>;
  /** Closes the window with code; false when the backend refused (it has shown why). */
  quit(code: number): Promise<boolean>;
}

/**
 * Save-and-close and Cancel, one at a time. Once a quit is sent the window
 * is closing and both do nothing, so Cancel pressed right after a Save
 * cannot turn its exit code into "cancelled"; a quit the backend refused
 * opens the way again.
 */
export class CloseFlow {
  private busy = false;
  private closing = false;
  private readonly deps: CloseFlowDeps;

  constructor(deps: CloseFlowDeps) {
    this.deps = deps;
  }

  /** Whether a quit was sent. */
  get isClosing(): boolean {
    return this.closing;
  }

  /** Save, then close: 0 with no conflicts left, 1 with some (Git sees the merge as not resolved). */
  async saveAndClose(): Promise<void> {
    if (this.closing || this.busy) return;
    this.busy = true;
    try {
      const { saved, left } = await this.deps.save();
      if (saved) await this.quit(left === 0 ? EXIT_OK : EXIT_CANCEL);
    } finally {
      this.busy = false;
    }
  }

  /** Close without saving (exit 1), asking first when the result was edited. */
  async cancel(): Promise<void> {
    if (this.closing || this.busy || this.deps.saving()) return;
    this.busy = true;
    try {
      if (this.deps.edited() && !(await this.deps.confirmDiscard())) return;
      await this.quit(EXIT_CANCEL);
    } finally {
      this.busy = false;
    }
  }

  private async quit(code: number): Promise<void> {
    this.closing = true;
    if (!(await this.deps.quit(code))) this.closing = false;
  }
}

/** Asked when the backend could not say which child windows have unsaved edits. */
export const UNSURE_UNSAVED_TEXT = "Windows opened from this list may have unsaved edits.\n\nClose anyway?";
/** Asked when the backend could not say which child windows are open. */
export const UNSURE_OPEN_TEXT = "Windows opened from this list close with it.\n\nClose anyway?";

/** What closing a list window asks the backend and the user. */
export interface ListCloseQuestions {
  /** The child windows with unsaved edits. */
  unsaved(): Promise<string[]>;
  /** The question for those paths. */
  question(paths: readonly string[]): string;
  /** The files open in child windows. */
  open(): Promise<string[]>;
  /** Asks question (Close / Keep open): whether to close. */
  confirm(question: string): Promise<boolean>;
}

/**
 * Whether a list window may close: it asks while a child window has unsaved
 * edits, or else while one is open (closing the list closes it too). When
 * the backend cannot tell, it asks rather than closing them unseen.
 */
export async function mayCloseList(o: ListCloseQuestions): Promise<boolean> {
  const unsaved = await o.unsaved().catch(() => null);
  if (unsaved === null) return o.confirm(UNSURE_UNSAVED_TEXT);
  if (unsaved.length > 0) return o.confirm(o.question(unsaved));
  const open = await o.open().catch(() => null);
  if (open === null) return o.confirm(UNSURE_OPEN_TEXT);
  if (open.length > 0) return o.confirm(openWindowsText(open));
  return true;
}
