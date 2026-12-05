// The copy-path control after a pane's title or a list row's file name: ⧉
// copies the file name, ▾ opens a menu of every way to copy the path
// (copypath.ts has the rules).
// Each row shows its label and, under it, the exact text it copies, or why
// it is disabled. Keys in the menu: ↑ / ↓ / Home / End move (over enabled
// rows), Enter copies, 1–9 copy that row, Esc closes.

import type { CopyChoice } from "../bindings/github.com/hadi-susanto/mergediff/internal/session/models";
import { defaultChoice, digitRow, enabled, moveTo, shorten } from "./copypath.ts";
import { showError } from "./dialogs.ts";
import { keyLabel, platform } from "./keys.ts";
import { showNotice } from "./notice.ts";
import { errorMessage } from "./util.ts";

/** Longest preview in the menu, in characters; the full text is the tooltip. */
const PREVIEW_MAX = 60;
/** How long the "Copied" notice stays. */
const NOTICE_MS = 1500;

export interface CopyMenuOptions {
  /**
   * The pane's choices, asked each time (Load switches the file); null
   * when they are no longer wanted (the list's selection moved on while
   * they were asked for).
   */
  choices(): Promise<CopyChoice[] | null>;
  /** Puts text on the clipboard. */
  copy(text: string): Promise<void>;
  /** Gives focus back to the pane when the menu closes. */
  restoreFocus?(): void;
  /** Tooltips: the keys for copying the name and opening the menu. */
  keys?: { copyDefault: string; copyMenu: string };
  /**
   * The menu floats above the window (position: fixed, in document.body)
   * instead of hanging from the control: for a control in a list row, which
   * clips it and is re-rendered while the list scrolls.
   */
  floating?: boolean;
  /** What ⧉ copies and what the menu offers, for the tooltips; default "file name" and "path". */
  labels?: { main: string; menu: string };
}

export interface CopyControl {
  /** The ⧉ / ▾ buttons and the menu, to put after the pane's title. */
  root: HTMLElement;
  /** Copies the default choice (the file name), as ⧉ does. */
  copyDefault(): Promise<void>;
  /** Opens the menu with the first enabled row highlighted. */
  open(): Promise<void>;
  /** Closes the menu if it is open, leaving the focus where it is. */
  close(): void;
}

/** The copy shortcuts on this platform, for the tooltips. */
export function copyKeys(): { copyDefault: string; copyMenu: string } {
  return { copyDefault: keyLabel("copyDefault", platform), copyMenu: keyLabel("copyMenu", platform) };
}

export function copyControl(o: CopyMenuOptions): CopyControl {
  const root = document.createElement("span");
  root.className = "copy-ctl";

  const main = document.createElement("button");
  main.className = "pane-btn copy-main";
  main.textContent = "⧉";
  const labels = o.labels ?? { main: "file name", menu: "path" };
  main.setAttribute("aria-label", `Copy ${labels.main}`);
  main.title = o.keys ? `Copy the ${labels.main} (${o.keys.copyDefault})` : `Copy the ${labels.main}`;

  const caret = document.createElement("button");
  caret.className = "pane-btn copy-caret";
  caret.textContent = "▾";
  caret.setAttribute("aria-label", `Copy ${labels.menu}`);
  caret.setAttribute("aria-haspopup", "menu");
  caret.setAttribute("aria-expanded", "false");
  caret.title = o.keys ? `Copy ${labels.menu}… (${o.keys.copyMenu})` : `Copy ${labels.menu}…`;

  const menu = document.createElement("div");
  menu.className = "copy-menu";
  menu.setAttribute("role", "menu");
  menu.hidden = true;
  root.append(main, caret);
  if (o.floating) {
    menu.classList.add("copy-floating");
    document.body.appendChild(menu);
  } else {
    root.appendChild(menu);
  }

  let shown: CopyChoice[] = [];
  let rows: HTMLButtonElement[] = [];

  const copyText = async (text: string): Promise<void> => {
    try {
      await o.copy(text);
    } catch (err) {
      showError(`Could not copy to the clipboard: ${errorMessage(err)}`);
      return;
    }
    showNotice(main, `Copied: ${text}`, NOTICE_MS);
  };

  const choices = async (): Promise<CopyChoice[] | null> => {
    try {
      return await o.choices();
    } catch (err) {
      showError(`Could not get the file's path: ${errorMessage(err)}`);
      return null;
    }
  };

  const close = (refocus: boolean): void => {
    if (menu.hidden) return;
    menu.hidden = true;
    caret.setAttribute("aria-expanded", "false");
    if (refocus) o.restoreFocus?.();
  };

  const pick = (i: number): void => {
    const c = shown[i];
    if (!c || !enabled(c)) return;
    close(true);
    void copyText(c.text);
  };

  const render = (): void => {
    menu.replaceChildren();
    rows = shown.map((c, i) => {
      const row = document.createElement("button");
      row.className = "copy-item";
      row.setAttribute("role", "menuitem");
      row.tabIndex = -1;
      const label = document.createElement("span");
      label.className = "copy-label";
      label.textContent = c.label;
      if (c === defaultChoice(shown)) {
        const hint = document.createElement("small");
        hint.textContent = "⧉ click";
        label.appendChild(hint);
      }
      const preview = document.createElement("span");
      preview.className = "copy-preview";
      if (enabled(c)) {
        preview.textContent = shorten(c.text, PREVIEW_MAX);
        row.title = c.text;
      } else {
        preview.textContent = c.reason;
        row.classList.add("copy-disabled");
        row.setAttribute("aria-disabled", "true");
      }
      row.append(label, preview);
      row.addEventListener("click", (e) => {
        e.stopPropagation();
        pick(i);
      });
      row.addEventListener("mousemove", () => {
        if (enabled(c)) row.focus();
      });
      return row;
    });
    menu.append(...rows);
  };

  const open = async (): Promise<void> => {
    const got = await choices();
    if (!got) return;
    shown = got;
    render();
    menu.hidden = false;
    caret.setAttribute("aria-expanded", "true");
    // Under the control, moved left as far as needed to stay in the window
    // (a right pane's control is near the window's right edge).
    if (o.floating) {
      const at = root.getBoundingClientRect();
      menu.style.top = `${at.bottom + 5}px`;
      const width = menu.getBoundingClientRect().width;
      menu.style.left = `${Math.max(8, Math.min(at.left, window.innerWidth - 8 - width))}px`;
    } else {
      menu.style.left = "0px";
      const over = menu.getBoundingClientRect().right - (window.innerWidth - 8);
      if (over > 0) menu.style.left = `${-over}px`;
    }
    const first = moveTo(shown, -1, "ArrowDown");
    (rows[first] ?? caret).focus();
  };

  const copyDefault = async (): Promise<void> => {
    const got = await choices();
    const c = got && defaultChoice(got);
    if (c) await copyText(c.text);
  };

  main.addEventListener("click", (e) => {
    e.stopPropagation();
    close(false);
    void copyDefault();
  });
  caret.addEventListener("click", (e) => {
    e.stopPropagation();
    if (menu.hidden) void open();
    else close(true);
  });
  menu.addEventListener("keydown", (e) => {
    const from = rows.indexOf(document.activeElement as HTMLButtonElement);
    let handled = true;
    if (e.key === "Enter" || e.key === " ") pick(from);
    else if (e.key === "Escape" || e.key === "Tab") close(true);
    else if (/^[1-9]$/.test(e.key)) pick(digitRow(shown, e.key));
    else {
      const next = moveTo(shown, from, e.key);
      if (next >= 0) rows[next].focus();
      else handled = ["ArrowDown", "ArrowUp", "Home", "End"].includes(e.key);
    }
    if (handled) {
      e.preventDefault();
      e.stopPropagation();
    }
  });
  document.addEventListener("click", (e) => {
    const t = e.target as Node;
    if (!root.contains(t) && !menu.contains(t)) close(false);
  });

  return { root, copyDefault, open, close: () => close(false) };
}
