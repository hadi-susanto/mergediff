// F7 / Shift+F7 at the last / first change of a file window opened from a
// list: the first press shows a notice naming the list's next / previous
// file, a second press while it is shown loads that file into this window
// (nextfile.ts has the rules). Unsaved edits are settled first; the page
// then reloads on the window's new file, landing on its first change (its
// last one when going backwards: ?land=last).

import type { Adjacent } from "../bindings/github.com/hadi-susanto/mergediff/internal/gui/models";
import { hideNotice, showNotice } from "./notice.ts";
import type { Direction } from "./nav.ts";
import { NextFile, SECOND_PRESS_MS } from "./nextfile.ts";
import { errorMessage } from "./util.ts";

/** The URL parameter that makes the reloaded page land on the last change. */
export const LAND_PARAM = "land";

export interface FileEdgeBackend {
  /** Backend.AdjacentFile. */
  adjacent(dir: Direction): Promise<Adjacent>;
  /** Backend.SwitchFile. */
  switchTo(path: string): Promise<void>;
}

export interface FileEdgeOptions extends FileEdgeBackend {
  /** Asks about unsaved edits (Save / Discard / Cancel); false: stay. */
  settle(): Promise<boolean>;
  /** The toolbar button the notice hangs from: ↓ for dir 1, ↑ for -1. */
  anchor(dir: Direction): HTMLElement;
  status(text: string): void;
}

/** Reads (and removes from the URL) whether to land on the last change. */
export function takeLandLast(): boolean {
  const url = new URL(location.href);
  const last = url.searchParams.get(LAND_PARAM) === "last";
  if (url.searchParams.has(LAND_PARAM)) {
    url.searchParams.delete(LAND_PARAM);
    history.replaceState(null, "", url);
  }
  return last;
}

/**
 * fileEdge for a window whose backend may have no list (edge undefined:
 * null). Also asks once whether the window shows a list's file and tells
 * setInList, so the ↑ / ↓ buttons can stay enabled without changes.
 */
export function installFileEdge(
  backend: FileEdgeBackend | undefined,
  o: Omit<FileEdgeOptions, keyof FileEdgeBackend> & { setInList(inList: boolean): void },
): ((dir: Direction) => void) | null {
  if (!backend) return null;
  const { setInList, ...rest } = o;
  backend
    .adjacent(1)
    .then((a) => setInList(a.inList))
    // Only logged: the ↑ / ↓ buttons then follow the changes alone.
    .catch((err) => console.error("asking for the list failed", err));
  return fileEdge({ ...backend, ...rest });
}

/** Returns edge(dir): call it when F7 / ↓ (1) or Shift+F7 / ↑ (-1) found no change to move to. */
export function fileEdge(o: FileEdgeOptions): (dir: Direction) => void {
  const nf = new NextFile();
  let switching = false;

  const switchTo = async (path: string, dir: Direction) => {
    if (switching) return;
    switching = true;
    try {
      if (!(await o.settle())) return;
      await o.switchTo(path);
    } catch (err) {
      const text = `Could not open ${path}: ${errorMessage(err)}`;
      o.status(text);
      showNotice(o.anchor(dir), text, SECOND_PRESS_MS);
      return;
    } finally {
      switching = false;
    }
    const url = new URL(location.href);
    if (dir === -1) url.searchParams.set(LAND_PARAM, "last");
    else url.searchParams.delete(LAND_PARAM);
    history.replaceState(null, "", url);
    location.reload();
  };

  return (dir: Direction) => {
    if (switching || document.querySelector("dialog[open]")) return;
    const path = nf.second(dir);
    if (path) {
      hideNotice();
      void switchTo(path, dir);
      return;
    }
    o.adjacent(dir)
      .then((adj) => {
        const first = nf.first(dir, adj);
        if (!first) return;
        showNotice(o.anchor(dir), first.text, SECOND_PRESS_MS, { closeOnInput: true, onClose: () => nf.cancel() });
      })
      // Only logged: F7 at the last change then just stays (no next-file notice).
      .catch((err) => console.error("finding the next file failed", err));
  };
}
