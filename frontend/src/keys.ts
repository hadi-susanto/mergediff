// Window-wide keyboard shortcuts. keyAction maps a key event to an action
// without touching the DOM (tested in keys.test.ts); installShortcuts runs
// the action. Search keys follow each OS's convention (see Platform).

/** Actions bound to the window-wide keyboard shortcuts. */
export interface Shortcuts {
  save?(): void; // Ctrl/Cmd+S
  next?(repeat: boolean): void; // F7; repeat: the key is held down
  prev?(repeat: boolean): void; // Shift+F7
  applyAll?(): void; // Ctrl/Cmd+Shift+A
  cancel?(): void; // Esc
  refresh?(): void; // F5, and Ctrl/Cmd+Enter in a view without submit
  submit?(): void; // Ctrl/Cmd+Enter (the Log window: open the commit)
  find?(): void; // Ctrl+F / Cmd+F
  replace?(): void; // Ctrl+H, Ctrl+R / Cmd+R, Cmd+Option+F
  findNext?(): void; // F3 / Cmd+G
  findPrevious?(): void; // Shift+F3 / Cmd+Shift+G
  goToLine?(): void; // Ctrl+G / Cmd+L
  acceptYours?(): void; // Ctrl/Cmd+Shift+Y
  acceptTheirs?(): void; // Ctrl/Cmd+Shift+T
  copyDefault?(): void; // Ctrl+Shift+C / Cmd+Shift+C: the pane's file name
  copyMenu?(): void; // Ctrl+Alt+Shift+C / Cmd+Option+Shift+C: the copy-path menu
}

export type Action = keyof Shortcuts;

/** "mac" uses Cmd-based search keys; "other" is Windows and Linux. */
export type Platform = "mac" | "other";

/** The parts of a KeyboardEvent the shortcuts look at. */
export interface KeyLike {
  key: string;
  code?: string;
  ctrlKey: boolean;
  metaKey: boolean;
  shiftKey: boolean;
  altKey: boolean;
}

/** Detects the platform from navigator-like values. */
export function detectPlatform(nav: { platform?: string; userAgent?: string }): Platform {
  return /Mac|iPhone|iPad/i.test(nav.platform || nav.userAgent || "") ? "mac" : "other";
}

/**
 * The letter or key name of e: lower-case for single characters. With
 * Option held, macOS turns letters into symbols (Option+F is "ƒ"), so the
 * physical key decides then.
 */
function keyName(e: KeyLike): string {
  if (e.altKey && e.code?.startsWith("Key")) return e.code.slice(3).toLowerCase();
  return e.key.length === 1 ? e.key.toLowerCase() : e.key;
}

/** The action for a key event on platform, or undefined. */
export function keyAction(e: KeyLike, platform: Platform): Action | undefined {
  const key = keyName(e);
  const mod = e.ctrlKey || e.metaKey; // the shortcuts that predate per-OS keys
  const { shiftKey: shift, altKey: alt } = e;
  // Exactly the platform's command modifier, nothing else.
  const cmd = platform === "mac" ? e.metaKey && !e.ctrlKey : e.ctrlKey && !e.metaKey;

  if (mod && !shift && !alt && key === "s") return "save";
  if (mod && shift && !alt && key === "a") return "applyAll";
  if (mod && shift && !alt && key === "y") return "acceptYours";
  if (mod && shift && !alt && key === "t") return "acceptTheirs";
  if (!mod && !alt && key === "F7") return shift ? "prev" : "next";
  if (!mod && !shift && !alt && key === "Escape") return "cancel";
  if (!shift && !alt && !mod && key === "F5") return "refresh";
  if (!shift && !alt && mod && key === "Enter") return "submit";

  if (cmd && shift && key === "c") return alt ? "copyMenu" : "copyDefault";
  if (cmd && !shift && !alt && key === "f") return "find";
  if (platform === "mac") {
    if (cmd && !shift && !alt && key === "r") return "replace";
    if (cmd && !shift && alt && key === "f") return "replace";
    if (cmd && !alt && key === "g") return shift ? "findPrevious" : "findNext";
    if (cmd && !shift && !alt && key === "l") return "goToLine";
  } else {
    if (cmd && !shift && !alt && (key === "h" || key === "r")) return "replace";
    if (!mod && !alt && key === "F3") return shift ? "findPrevious" : "findNext";
    if (cmd && !shift && !alt && key === "g") return "goToLine";
  }
  return undefined;
}

/**
 * Whether holding the key down repeats action: moving through changes and
 * search matches does. Other repeats are swallowed, so a held key saves,
 * applies or accepts once.
 */
export function repeats(action: Action): boolean {
  return action === "next" || action === "prev" || action === "findNext" || action === "findPrevious";
}

/** The keys shown in tooltips for an action on platform. */
export function keyLabel(
  action: "find" | "replace" | "findNext" | "goToLine" | "copyDefault" | "copyMenu",
  platform: Platform,
): string {
  const mac = platform === "mac";
  switch (action) {
    case "copyDefault":
      return mac ? "Cmd+Shift+C" : "Ctrl+Shift+C";
    case "copyMenu":
      return mac ? "Cmd+Option+Shift+C" : "Ctrl+Alt+Shift+C";
    case "find":
      return mac ? "Cmd+F" : "Ctrl+F";
    case "replace":
      return mac ? "Cmd+R" : "Ctrl+H";
    case "findNext":
      return mac ? "Cmd+G" : "F3";
    case "goToLine":
      return mac ? "Cmd+L" : "Ctrl+G";
  }
}

/** A pane's popups that close on Esc themselves: search panel, go-to-line dialog. */
const PANE_POPUP = ".cm-panel.cm-search, .cm-panel.cm-dialog";
/** Menus that close on Esc themselves: the language menu, a copy-path menu. */
const MENU_POPUP = ".lang-menu:not([hidden]), .copy-menu:not([hidden])";

/** The part of a DOM element escYields needs (tests pass a fake). */
export interface PopupTarget {
  closest(selector: string): { querySelector(selector: string): unknown } | null;
}

/**
 * Whether Esc pressed at target belongs to an open popup, which closes
 * itself: target is in an open menu, or in a pane whose search panel or
 * go-to-line dialog is open. A popup left open in another pane does not
 * swallow Esc (it only closes from its own pane).
 */
export function escYields(target: PopupTarget | null): boolean {
  if (!target || typeof target.closest !== "function") return false;
  if (target.closest(MENU_POPUP)) return true;
  return Boolean(target.closest(".cm-editor")?.querySelector(PANE_POPUP));
}

/** The running platform, detected once. */
export const platform: Platform = typeof navigator === "undefined" ? "other" : detectPlatform(navigator);

/**
 * Installs the shortcuts on the window, in the capture phase so they work
 * whichever pane has focus and win over editor and webview defaults (e.g.
 * F7 caret browsing, Ctrl+R reload). While a dialog is open its own keys
 * apply instead. Esc pressed in an open search panel, go-to-line dialog
 * or menu (or in the pane holding it) leaves it to close itself. Held keys repeat only as repeats() says;
 * next / prev are told whether the press is a repeat.
 */
export function installShortcuts(s: Shortcuts, p: Platform = platform): void {
  window.addEventListener(
    "keydown",
    (e) => {
      // Keys typed into an input method (Japanese, Chinese, …) belong to
      // it: Esc cancels the composition, Enter commits it.
      if (e.isComposing || document.querySelector("dialog[open]")) return;
      const name = keyAction(e, p);
      if (!name) return;
      if (name === "cancel" && escYields(e.target as PopupTarget | null)) return;
      // Ctrl/Cmd+Enter compares again where nothing else uses it.
      const action = name === "submit" ? (s.submit ?? s.refresh) : s[name];
      if (!action) return;
      e.preventDefault();
      e.stopPropagation();
      if (e.repeat && !repeats(name)) return;
      (action as (repeat: boolean) => void)(e.repeat);
    },
    true,
  );
}
