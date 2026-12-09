// Behaviour the two list windows (dirview.ts, resolveview.ts) share: the
// filter box's keys, Esc (clear the filter, then close), and closing the
// list, which closes its child windows, after asking when one has unsaved
// edits or is open at all.

import { mayCloseList } from "./closeflow.ts";
import { confirmDialog } from "./dialogs.ts";

/** The question before closing a directory list whose diff windows have unsaved edits. */
export function unsavedEntriesText(paths: readonly string[]): string {
  if (paths.length === 1) return `${paths[0]} has unsaved edits.\n\nClose anyway and discard them?`;
  return `${paths.length} files have unsaved edits:\n${paths.join("\n")}\n\nClose anyway and discard all of them?`;
}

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
 * open (closing the list closes it too), and when the backend cannot tell
 * (mayCloseList); one at a time, and not while a dialog is open.
 */
export function listClose(o: ListCloseOptions): () => Promise<void> {
  let closing = false;
  return async () => {
    if (closing || document.querySelector("dialog[open]")) return;
    closing = true;
    try {
      const ok = await mayCloseList({ ...o, confirm: (q) => confirmDialog(q, "Close", "Keep open") });
      if (ok) o.quit();
      else o.focus();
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
