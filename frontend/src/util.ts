// Small DOM-free helpers shared by the windows. Tested in util.test.ts.

/** Process exit codes, mirroring internal/command/command.go. */
export const EXIT_OK = 0;
export const EXIT_CANCEL = 1;
export const EXIT_ERROR = 2;

/** The last element of a path, "/" or "\" separated. */
export function baseName(path: string): string {
  return path.split(/[\\/]/).pop() || path;
}

/**
 * A window's full title: its session title ("<subject> · <Kind>", as Go's
 * session.Title builds it), then the app name, as gui.windowTitle does.
 */
export function windowTitle(title: string): string {
  return `${title} — mergediff`;
}

/**
 * The subject of a diff's title from its panes' file names: one name when
 * both are equal, else "left ↔ right" (Go's session.PairName).
 */
export function pairName(left: string, right: string): string {
  return left === right ? left : `${left} ↔ ${right}`;
}

/** The session title of a diff of two files named left and right. */
export function diffTitle(left: string, right: string): string {
  return `${pairName(left, right)} · Diff`;
}

/** "1 file", "2 files". */
export function plural(n: number, word: string): string {
  return `${n} ${word}${n === 1 ? "" : "s"}`;
}

/** At most this many paths are listed in openWindowsText. */
const OPEN_WINDOWS_LISTED = 10;

/** The question before closing a list whose child windows are still open. */
export function openWindowsText(paths: readonly string[]): string {
  if (paths.length === 1) return `${paths[0]} is still open in another window.\n\nClose it with the list?`;
  const listed = paths.slice(0, OPEN_WINDOWS_LISTED);
  const more = paths.length - listed.length;
  const lines = more > 0 ? [...listed, `… and ${more} more`] : listed;
  return `${paths.length} files are still open in other windows:\n${lines.join("\n")}\n\nClose them with the list?`;
}

/** A rejected call's message, without the "RuntimeError: " prefix. */
export function errorMessage(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}

/**
 * Wraps an async load so that only the newest call's result is used: a
 * call overtaken by a later one (its load still running) resolves to null,
 * the newest to { value }. For picks the user can change faster than they
 * load, e.g. a language whose parser is imported on demand.
 */
export function newestWins<A, R>(load: (arg: A) => Promise<R>): (arg: A) => Promise<{ value: R } | null> {
  let newest = 0;
  return async (arg) => {
    const mine = ++newest;
    const value = await load(arg);
    return mine === newest ? { value } : null;
  };
}

/**
 * The row a menu key moves to over rows (true: enabled): ↓ / ↑ the next /
 * previous enabled row, wrapping (from -1: the first / last), Home / End
 * the first / last. -1 for another key or when no row is enabled.
 */
export function moveOver(enabled: readonly boolean[], from: number, key: string): number {
  const n = enabled.length;
  if (!enabled.some(Boolean)) return -1;
  switch (key) {
    case "Home":
      return enabled.indexOf(true);
    case "End":
      return enabled.lastIndexOf(true);
    case "ArrowDown":
    case "ArrowUp": {
      const d = key === "ArrowDown" ? 1 : -1;
      let i = from < 0 && d < 0 ? 0 : from;
      for (let k = 0; k < n; k++) {
        i = (i + d + n) % n;
        if (enabled[i]) return i;
      }
      return -1;
    }
  }
  return -1;
}

/** A count with thousands separators ("12,345"); "…" while it is not known (null). */
export function num(n: number | null): string {
  return n === null ? "…" : n.toLocaleString("en-US");
}
