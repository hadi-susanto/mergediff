// The frontend's side of the bound API that every kind of window uses:
// per-window events, the close guard, quitting, reporting edits, the
// character diff, moving to a list's next file and the calls every list
// window's backend shares.

import { Clipboard, Events, Window } from "@wailsio/runtime";
import type { NavRow } from "../bindings/github.com/hadi-susanto/mergediff/internal/gui/models";
import * as Backend from "../bindings/github.com/hadi-susanto/mergediff/internal/gui/windows";
import type { Texts } from "../bindings/github.com/hadi-susanto/mergediff/internal/session/models";
import { showError } from "./dialogs.ts";
import type { FileEdgeBackend } from "./fileedge.ts";
import type { CharPair, CharSpan, MergeChunk } from "./model.ts";
import { errorMessage } from "./util.ts";

/**
 * Prefix of the event the backend emits when a window's close button is
 * used; the window's name follows (closeRequestedEvent, internal/gui/events.go).
 */
export const CLOSE_REQUESTED = "mergediff:close-requested:";
/** Prefix of the event telling a directory window a file was saved (internal/gui/events.go). */
export const ENTRY_SAVED = "mergediff:entry-saved:";

/** Prefix of the event telling a list window a file window switched files (internal/gui/events.go). */
export const CHILD_SWITCHED = "mergediff:child-switched:";

/** Prefix of the event telling a Conflicts window to refresh (internal/gui/events.go). */
export const CONFLICTS_CHANGED = "mergediff:conflicts-changed:";

/**
 * Calls handler when the backend emits event + this window's name
 * (per-window events: every window receives every event), with the
 * event's data, if any.
 */
export function onWindowEvent(event: string, handler: (data: unknown) => void): Promise<void> {
  return Window.Name().then((name) => {
    Events.On(event + name, (ev) => handler(Array.isArray(ev.data) ? ev.data[0] : ev.data));
  });
}

/**
 * Calls handler with the path a file window opened from this list switched
 * to. A failure is only logged: the list then does not follow the switch
 * (cosmetic; the switched window works).
 */
export function onChildSwitched(handler: (path: string) => void): void {
  onWindowEvent(CHILD_SWITCHED, (data) => {
    if (typeof data === "string") handler(data);
  }).catch((err) => console.error("listening for switched files failed", err));
}

/**
 * Tells the backend whether this window has unsaved edits. A failure is
 * only logged: the window's own close flow asks about its edits anyway,
 * and a list's close asks when it cannot tell (mayCloseList).
 */
export function reportDirty(dirty: boolean): void {
  Backend.SetDirty(dirty).catch((err) => console.error("reporting edits failed", err));
}

/**
 * Routes this window's close button to handler (the backend's close
 * guard). If that fails, the close button would close the window without
 * asking about unsaved edits: say so.
 */
export function guardClose(handler: () => void): void {
  onWindowEvent(CLOSE_REQUESTED, () => {
    // Unacknowledged, the backend lets the next close through after 2 s.
    Backend.CloseRequestSeen().catch((err) => console.error("acknowledging close failed", err));
    handler();
  })
    .then(() => Backend.GuardClose(true))
    .catch((err) =>
      showError(
        `The window's close button may close it without asking about unsaved changes (${errorMessage(err)}).\n\nUse Cancel or Close instead.`,
      ),
    );
}

/** Closes this window with code; false (after saying why) when the backend refused. */
export function quit(code: number): Promise<boolean> {
  return Backend.Quit(code).then(
    () => true,
    (err) => {
      showError(`Could not close the window: ${errorMessage(err)}`);
      return false;
    },
  );
}

/** The generated Chunk type uses enums; the frontend logic uses string unions. */
export function chunksOf(text: Texts): MergeChunk[] {
  return (text.chunks ?? []) as unknown as MergeChunk[];
}

/** The character differences of each pair, in one call (a pane's chunks). */
export function charDiffs(pairs: CharPair[]): Promise<CharSpan[][]> {
  return Backend.CharDiffs(pairs).then((all) => (all ?? []).map((spans) => (spans ?? []) as unknown as CharSpan[]));
}

/** A file window's way to the list's next / previous file (fileedge.ts). */
export const edgeBackend: FileEdgeBackend = {
  adjacent: (dir) => Backend.AdjacentFile(dir),
  switchTo: (path) => Backend.SwitchFile(path),
};

/**
 * Calls handler on a per-window event; a failure is only logged: it fails
 * only with Window.Name, which guardClose reports.
 */
export function listen(event: string, what: string, handler: (data: unknown) => void): void {
  onWindowEvent(event, handler).catch((err) => console.error(`listening for ${what} failed`, err));
}

/** What every list window's backend has (each spreads it and adds its own calls). */
export const listBackendBase = {
  rowCopyChoices: (path: string) => Backend.RowCopyChoices(path).then((c) => c ?? []),
  copy: (text: string) => Clipboard.SetText(text),
  setNavOrder: (rows: NavRow[]) => Backend.SetNavOrder(rows),
  onChildSwitched,
  openChildren: () => Backend.OpenChildren().then((p) => p ?? []),
  guardClose,
  quit,
};
