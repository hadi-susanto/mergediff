// The popup menus (the Apply split button, the language picker, the copy
// menu) and the radio groups (the list filter's chips, a commit's parents)
// share their keys here. Moves are computed by util.moveOver.

import { moveOver } from "./util.ts";

export interface PopupMenuOptions {
  /** The button that opens the menu; its aria-expanded follows. */
  button: HTMLElement;
  menu: HTMLElement;
  /** A click outside these closes the menu (without moving focus). */
  inside: readonly HTMLElement[];
  /** The menu's rows, in order. */
  rows(): readonly HTMLButtonElement[];
  /** Whether a row can be moved to (default: not disabled). */
  enabled?(row: HTMLButtonElement, i: number): boolean;
  /** Called by a click on the button while the menu is closed (default: show()). */
  open?(): void;
  /** Keys other than the moves, Esc and Tab (Enter, digits); true when handled. */
  onKey?(key: string, at: number): boolean;
  /** Where focus goes when the menu closes with refocus (default: the button). */
  restoreFocus?(): void;
}

export interface PopupMenu {
  /** Opens the menu and focuses at, else the first enabled row, else the button. */
  show(at?: HTMLElement | null): void;
  /** Closes the menu; refocus: give focus back. Returns whether it was open. */
  hide(refocus: boolean): boolean;
  /** Whether the menu is open. */
  readonly isOpen: boolean;
}

/**
 * Wires a popup menu: the button toggles it, ↑ / ↓ / Home / End move over
 * the enabled rows (wrapping), Esc and Tab close it, a click outside closes
 * it.
 */
export function popupMenu(o: PopupMenuOptions): PopupMenu {
  const enabledFlags = () => o.rows().map((r, i) => (o.enabled ? o.enabled(r, i) : !r.disabled));
  const show = (at?: HTMLElement | null) => {
    o.menu.hidden = false;
    o.button.setAttribute("aria-expanded", "true");
    const first = moveOver(enabledFlags(), -1, "ArrowDown");
    (at ?? o.rows()[first] ?? o.button).focus();
  };
  const hide = (refocus: boolean): boolean => {
    if (o.menu.hidden) return false;
    o.menu.hidden = true;
    o.button.setAttribute("aria-expanded", "false");
    if (refocus) (o.restoreFocus ?? (() => o.button.focus()))();
    return true;
  };
  o.button.setAttribute("aria-haspopup", "menu");
  o.button.setAttribute("aria-expanded", "false");
  o.menu.setAttribute("role", "menu");
  o.menu.hidden = true;
  o.button.addEventListener("click", (e) => {
    e.stopPropagation();
    if (!o.menu.hidden) hide(true);
    else if (o.open) o.open();
    else show();
  });
  o.menu.addEventListener("keydown", (e) => {
    const rows = o.rows();
    const at = rows.indexOf(document.activeElement as HTMLButtonElement);
    let handled = true;
    if (e.key === "Escape" || e.key === "Tab") hide(true);
    else if (o.onKey?.(e.key, at)) {
      // handled by the menu's own keys
    } else if (["ArrowDown", "ArrowUp", "Home", "End"].includes(e.key)) {
      const next = moveOver(enabledFlags(), at, e.key);
      if (next >= 0) rows[next].focus();
    } else handled = false;
    if (handled) {
      e.preventDefault();
      e.stopPropagation();
    }
  });
  document.addEventListener("click", (e) => {
    const t = e.target as Node;
    if (!o.inside.some((el) => el.contains(t))) hide(false);
  });
  return {
    show,
    hide,
    get isOpen() {
      return !o.menu.hidden;
    },
  };
}

/**
 * A radio group's keys: it is one tab stop (the checked button), and ← / →
 * (and ↑ / ↓) check and focus the neighbour, wrapping. check(i) checks
 * button i (and calls setChecked to show it).
 */
export function radioKeys(group: HTMLElement, buttons: readonly HTMLButtonElement[], check: (i: number) => void): void {
  group.setAttribute("role", "radiogroup");
  for (const b of buttons) b.setAttribute("role", "radio");
  group.addEventListener("keydown", (e) => {
    const at = buttons.indexOf(document.activeElement as HTMLButtonElement);
    const step =
      e.key === "ArrowRight" || e.key === "ArrowDown" ? 1 : e.key === "ArrowLeft" || e.key === "ArrowUp" ? -1 : 0;
    if (at < 0 || !step) return;
    e.preventDefault();
    const next = (at + step + buttons.length) % buttons.length;
    check(next);
    buttons[next].focus();
  });
}

/** Shows button i of a radio group as checked (cls, aria-checked, the tab stop). */
export function setChecked(buttons: readonly HTMLButtonElement[], i: number, cls: string): void {
  buttons.forEach((b, j) => {
    b.classList.toggle(cls, i === j);
    b.setAttribute("aria-checked", String(i === j));
    b.tabIndex = i === j ? 0 : -1;
  });
}
