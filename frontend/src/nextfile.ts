// Moving to the next / previous file of the list a file window was opened
// from (a directory comparison, the Conflicts window), as in JetBrains:
// F7 at the last change shows a notice naming the next file; F7 again
// while the notice is shown switches to it. Shift+F7 at the first change
// does the same backwards. DOM-free; the clock is injected for tests.

/** How long the notice waits for the second press (the notice's duration). */
export const SECOND_PRESS_MS = 3000;

export type Dir = 1 | -1;

/** The backend's answer (gui.Adjacent). */
export interface Adjacent {
  /** The window shows a file of a list and can move between its files. */
  inList: boolean;
  /** The next / previous file's path in the list; "" when there is none. */
  path: string;
}

/** The notice for a first press: its text and the path it names ("" for none). */
export interface FirstPress {
  text: string;
  path: string;
}

function baseName(path: string): string {
  return path.slice(path.lastIndexOf("/") + 1);
}

/** The notice's text after a first press in direction dir. */
export function noticeText(dir: Dir, path: string): string {
  const which = dir === 1 ? "next" : "previous";
  if (!path) return `No ${which} file in the list`;
  return `Press ${dir === 1 ? "F7" : "Shift+F7"} again to go to the ${which} file: ${baseName(path)}`;
}

export class NextFile {
  private pending: { dir: Dir; path: string; at: number } | null = null;
  private readonly now: () => number;

  constructor(now: () => number = Date.now) {
    this.now = now;
  }

  /**
   * A press at the edge in direction dir: the path to switch to when it is
   * the second press (same direction, within SECOND_PRESS_MS, a file named),
   * otherwise null. Either way the pending first press is used up.
   */
  second(dir: Dir): string | null {
    const p = this.pending;
    this.pending = null;
    if (!p || p.dir !== dir || !p.path || this.now() - p.at >= SECOND_PRESS_MS) return null;
    return p.path;
  }

  /**
   * A first press at the edge, with the backend's answer: the notice to
   * show, or null outside a list (nothing happens, as before the feature).
   */
  first(dir: Dir, adj: Adjacent): FirstPress | null {
    if (!adj.inList) {
      this.pending = null;
      return null;
    }
    this.pending = { dir, path: adj.path, at: this.now() };
    return { text: noticeText(dir, adj.path), path: adj.path };
  }

  /** Anything else happened (a key, a click, an edit, the notice closed). */
  cancel(): void {
    this.pending = null;
  }
}
