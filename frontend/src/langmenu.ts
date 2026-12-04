// The language picker in the status bar: the language name as a text-style
// button (no taller than the status text) that opens a menu of every
// language upward. Keys: ↑ / ↓ / Home / End move, Enter picks, Esc closes.

import { languageName, languageOptions } from "./langnames.ts";

export interface LanguageMenu {
  /** The button and its menu, to put in the status bar. */
  root: HTMLElement;
  /** Shows id as the current language (does not call onChange). */
  set(id: string): void;
}

/** Builds the picker; onChange gets the chosen id ("" for plain text). */
export function languageMenu(current: string, onChange: (id: string) => void): LanguageMenu {
  const root = document.createElement("span");
  root.className = "lang-picker";

  const button = document.createElement("button");
  button.className = "lang-button";
  button.title = "Change syntax highlighting";
  button.setAttribute("aria-haspopup", "menu");
  button.setAttribute("aria-expanded", "false");

  const menu = document.createElement("div");
  menu.className = "lang-menu";
  menu.setAttribute("role", "menu");
  menu.hidden = true;

  const items = languageOptions().map(({ id, name }) => {
    const item = document.createElement("button");
    item.className = "lang-item";
    item.setAttribute("role", "menuitemradio");
    item.textContent = name;
    item.dataset.id = id;
    item.tabIndex = -1;
    item.addEventListener("click", () => {
      close(true);
      if (id !== current) {
        set(id);
        onChange(id);
      }
    });
    menu.appendChild(item);
    return item;
  });
  root.append(button, menu);

  function set(id: string): void {
    current = items.some((i) => i.dataset.id === id) ? id : "";
    button.textContent = languageName(current);
    for (const item of items) {
      const on = item.dataset.id === current;
      item.classList.toggle("lang-current", on);
      item.setAttribute("aria-checked", String(on));
    }
  }

  function open(): void {
    menu.hidden = false;
    button.setAttribute("aria-expanded", "true");
    const at = items.find((i) => i.dataset.id === current) ?? items[0];
    at.focus();
    at.scrollIntoView({ block: "nearest" });
  }

  function close(refocus: boolean): void {
    if (menu.hidden) return;
    menu.hidden = true;
    button.setAttribute("aria-expanded", "false");
    if (refocus) button.focus();
  }

  button.addEventListener("click", (e) => {
    e.stopPropagation();
    if (menu.hidden) open();
    else close(true);
  });
  menu.addEventListener("keydown", (e) => {
    const i = items.indexOf(document.activeElement as HTMLButtonElement);
    let next = -1;
    if (e.key === "ArrowDown") next = (i + 1) % items.length;
    else if (e.key === "ArrowUp") next = (i - 1 + items.length) % items.length;
    else if (e.key === "Home") next = 0;
    else if (e.key === "End") next = items.length - 1;
    else if (e.key === "Escape" || e.key === "Tab") close(true);
    else return;
    e.preventDefault();
    e.stopPropagation();
    if (next >= 0) items[next].focus();
  });
  document.addEventListener("click", (e) => {
    if (!root.contains(e.target as Node)) close(false);
  });

  set(current);
  return { root, set };
}
