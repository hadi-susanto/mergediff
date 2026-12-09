// The language picker in the status bar: the language name as a text-style
// button (no taller than the status text) that opens a menu of every
// language upward. Keys: ↑ / ↓ / Home / End move, Enter picks, Esc closes.

import { languageName, languageOptions } from "./langnames.ts";
import { popupMenu } from "./menu.ts";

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

  const menu = document.createElement("div");
  menu.className = "lang-menu";

  const items = languageOptions().map(({ id, name }) => {
    const item = document.createElement("button");
    item.className = "lang-item";
    item.setAttribute("role", "menuitemradio");
    item.textContent = name;
    item.dataset.id = id;
    item.tabIndex = -1;
    item.addEventListener("click", () => {
      popup.hide(true);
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

  // Opens on the current language.
  const popup = popupMenu({
    button,
    menu,
    inside: [root],
    rows: () => items,
    open: () => {
      const at = items.find((i) => i.dataset.id === current) ?? items[0];
      popup.show(at);
      at.scrollIntoView({ block: "nearest" });
    },
  });

  set(current);
  return { root, set };
}
