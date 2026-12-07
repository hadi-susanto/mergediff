// The merge window's ways out: Save (and close) and Cancel. DOM-free;
// tested in closeflow.test.ts.

import { EXIT_CANCEL, EXIT_OK } from "./util.ts";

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
