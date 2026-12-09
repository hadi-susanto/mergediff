// The copy-path control of a file list window (directory diff, Conflicts,
// a commit's or a comparison's files): one control (copymenu.ts) shown after the file name
// of the only selected row, its menu floating above the list, and the copy
// shortcuts, which also work from the filter box.

import type { CopyChoice } from "../bindings/github.com/hadi-susanto/mergediff/internal/session/models";
import { copyControl, copyKeys } from "./copymenu.ts";
import type { FileList } from "./filelist.ts";

export interface RowCopyOptions {
  /** The copy choices for the file at path (Backend.RowCopyChoices). */
  choices(path: string): Promise<CopyChoice[]>;
  copy(text: string): Promise<void>;
  /** The list's filter box: the menu gives the focus back to it when opened from there. */
  filter: HTMLInputElement;
}

export interface RowCopy<T> {
  /** For FileListOptions.afterName: the control, in the selected row. */
  afterName(row: T): HTMLElement | null;
  /** Closes the menu (selection, filter or scroll changed). */
  close(): void;
  /** The copyDefault / copyMenu shortcuts; nothing without a single selected file. */
  copyDefault(): void;
  copyMenu(): void;
}

/** Creates the control; attach() gives it the list once that exists. */
export function rowCopy<T extends { path: string }>(o: RowCopyOptions): RowCopy<T> & { attach(l: FileList<T>): void } {
  let list: FileList<T> | null = null;
  let back: HTMLElement | null = null; // where the focus returns after the menu
  const target = (): T | undefined => {
    const rows = list?.selectedRows() ?? [];
    return rows.length === 1 ? rows[0] : undefined;
  };
  const ctl = copyControl({
    floating: true,
    // The answer is dropped when another row is selected by then: the
    // menu would open beside that row with this one's paths.
    choices: async () => {
      const path = target()?.path;
      if (path === undefined) return [];
      const got = await o.choices(path);
      return target()?.path === path ? got : null;
    },
    copy: o.copy,
    keys: copyKeys(),
    restoreFocus: () => {
      (back ?? list?.root)?.focus();
      back = null;
    },
  });
  return {
    attach: (l) => (list = l),
    afterName: () => ctl.root,
    close: () => ctl.close(),
    copyDefault: () => {
      if (!target()) return;
      list?.showCurrent(); // the "Copied" notice hangs from the control
      void ctl.copyDefault();
    },
    copyMenu: () => {
      if (!target()) return;
      back = document.activeElement === o.filter ? o.filter : null;
      list?.showCurrent();
      void ctl.open();
    },
  };
}
