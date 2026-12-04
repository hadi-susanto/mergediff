// Small DOM-free helpers shared by the windows. Tested in util.test.ts.

/** Process exit codes, mirroring internal/command/command.go. */
export const EXIT_OK = 0;
export const EXIT_CANCEL = 1;
export const EXIT_ERROR = 2;

/** The last element of a path, "/" or "\" separated. */
export function baseName(path: string): string {
  return path.split(/[\\/]/).pop() || path;
}

/** "1 file", "2 files". */
export function plural(n: number, word: string): string {
  return `${n} ${word}${n === 1 ? "" : "s"}`;
}

/** A rejected call's message, without the "RuntimeError: " prefix. */
export function errorMessage(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}
