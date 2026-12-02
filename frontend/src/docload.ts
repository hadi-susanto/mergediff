// Loading a file into an editable pane (diffview.ts Load): the document is
// replaced and its undo history starts fresh, so Ctrl/Cmd+Z cannot bring
// back the previous file's text. DOM-free; tested in docload.test.ts.

import { history } from "@codemirror/commands";
import { Compartment, Transaction, type Extension, type Text, type TransactionSpec } from "@codemirror/state";

/** Holds an editable pane's history(), so a load can replace it. */
const historySlot = new Compartment();

/** The undo history of an editable pane (instead of history()). */
export function editableHistory(): Extension {
  return historySlot.of(history());
}

/**
 * The transactions that replace doc with text and forget the undo history,
 * to dispatch in order: the first drops the history field (its state is
 * gone), the second installs a fresh one. Reconfiguring in one step would
 * keep the field, since history() always uses the same one.
 */
export function loadSpecs(doc: Text, text: string): TransactionSpec[] {
  return [
    {
      changes: { from: 0, to: doc.length, insert: text },
      effects: historySlot.reconfigure([]),
      annotations: Transaction.addToHistory.of(false),
    },
    { effects: historySlot.reconfigure(history()) },
  ];
}
