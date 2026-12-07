// A list window's part in moving between its files from a file window
// (nextfile.ts): it sends the backend its files in the order it shows them
// (filter, chips, grouping and folded groups applied), and selects the row
// of the file a file window switched to.

import type { NavRow } from "../bindings/github.com/hadi-susanto/mergediff/internal/gui/models";
import type { FileList } from "./filelist.ts";

/** How long the order waits for more changes before it is sent. */
const SEND_DELAY_MS = 200;

export interface ListNavOptions<T> {
  /** null if the row can be opened (the list's own rule). */
  blocked(row: T): string | null;
  /** Backend.SetNavOrder. */
  send(rows: NavRow[]): Promise<void>;
}

/** The file rows of items as the backend wants them. */
export function navRows<T extends { path: string }>(
  items: readonly { kind: string; row?: T }[],
  blocked: (row: T) => string | null,
): NavRow[] {
  const out: NavRow[] = [];
  for (const it of items) {
    if (it.kind === "row" && it.row) out.push({ path: it.row.path, openable: blocked(it.row) === null });
  }
  return out;
}

/** Returns changed(): call it whenever the shown rows or what can be opened change. */
export function listNav<T extends { path: string }>(list: FileList<T>, o: ListNavOptions<T>): () => void {
  let timer: number | undefined;
  return () => {
    clearTimeout(timer);
    timer = window.setTimeout(() => {
      // Only logged: next file then follows the backend's own order.
      o.send(navRows(list.all(), o.blocked)).catch((err) => console.error("sending the file order failed", err));
    }, SEND_DELAY_MS);
  };
}

/** Selects (and scrolls to) the row of path, if it is shown. */
export function selectPath<T extends { path: string }>(list: FileList<T>, path: string): void {
  const i = list.all().findIndex((it) => it.kind === "row" && it.row.path === path);
  if (i >= 0) list.select(i);
}
