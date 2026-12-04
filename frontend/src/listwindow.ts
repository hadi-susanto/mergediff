// Behaviour the two list windows (dirview.ts, resolveview.ts) share: the
// filter box's keys, Esc (clear the filter, then close), and closing the
// list, which closes its child windows, after asking when one has unsaved
// edits or is open at all.

import { confirmDialog } from "./dialogs.ts";
import { openWindowsText } from "./util.ts";

export interface ListCloseOptions {
  /** The child windows with unsaved edits (Backend.UnsavedEntries / UnsavedMerges). */
  unsaved(): Promise<string[]>;
  /** The question for those paths. */
  question(paths: readonly string[]): string;
  /** The files open in child windows (Backend.OpenChildren). */
  open(): Promise<string[]>;
  /** Back to the list when the user keeps it open. */
  focus(): void;
  /** Closes the window (Backend.Quit). */
  quit(): void;
}

/**
 * Returns the list's close flow (Esc, Close, the window's close button):
 * asks first while a child window has unsaved edits, or else while one is
 * open (closing the list closes it too); one at a time, and not while a
 * dialog is open.
 */
export function listClose(o: ListCloseOptions): () => Promise<void> {
  let closing = false;
  return async () => {
    if (closing || document.querySelector("dialog[open]")) return;
    closing = true;
    try {
      const unsaved = await o.unsaved().catch(() => [] as string[]);
      if (unsaved.length > 0 && !(await confirmDialog(o.question(unsaved), "Close", "Keep open"))) {
        o.focus();
        return;
      }
      if (unsaved.length === 0) {
        const open = await o.open().catch(() => [] as string[]);
        if (open.length > 0 && !(await confirmDialog(openWindowsText(open), "Close", "Keep open"))) {
          o.focus();
          return;
        }
      }
      o.quit();
    } finally {
      closing = false;
    }
  };
}

/** ↓ or Enter in the filter box moves to the list. */
export function filterToList(input: HTMLInputElement, focus: () => void): void {
  input.addEventListener("keydown", (e) => {
    if (e.key === "ArrowDown" || e.key === "Enter") {
      e.preventDefault();
      focus();
    }
  });
}

export interface ListEscOptions {
  input: HTMLInputElement;
  filter: { text: string };
  /** Shows the list again (filter changed). */
  show(): void;
  focus(): void;
  close(): void;
}

/** The Esc shortcut: clears the filter first; with an empty filter, closes. */
export function listEsc(o: ListEscOptions): () => void {
  return () => {
    if (o.filter.text) {
      o.input.value = "";
      o.filter.text = "";
      o.show();
      o.focus();
    } else {
      o.close();
    }
  };
}
