import { popupMenu } from "./menu.ts";
import { conflictsLeft, nonConflictingLeft, type Tracked } from "./chunks.ts";
import type { Source } from "./model.ts";
import type { Direction } from "./nav.ts";
import { el } from "./dom.ts";
import { plural } from "./util.ts";

/**
 * A toolbar button. Its accessible name is the visible label; only buttons
 * whose label is a bare symbol get the title as aria-label.
 */
function button(label: string, cls: string, title: string, onClick: () => void): HTMLButtonElement {
  const b = el("button", `btn ${cls}`, label);
  b.title = title;
  if (!/[A-Za-z]/.test(label)) b.setAttribute("aria-label", title);
  b.addEventListener("click", onClick);
  return b;
}

/** ↑ / ↓ buttons for previous / next change. */
export function changeNavButtons(go: (dir: Direction) => void): HTMLButtonElement[] {
  return [
    button("↑", "btn-icon", "Previous change (Shift+F7)", () => go(-1)),
    button("↓", "btn-icon", "Next change (F7)", () => go(1)),
  ];
}

export interface MergeToolbarActions {
  apply(source: Source): void;
  change(dir: Direction, repeat?: boolean): void;
  conflict(dir: Direction): void;
  save(): void;
  cancel(): void;
}

export interface MergeToolbar {
  /** Refreshes counts, the conflict pill and disabled states. */
  update(tracked: readonly Tracked[]): void;
  /** Closes the "apply from one side" menu; returns whether it was open. */
  closeMenu(): boolean;
  /** ↑ and ↓ (previous / next change). */
  changeButtons: HTMLButtonElement[];
  /** The window shows a file of a list: ↑ / ↓ also lead to its other files, so they stay enabled. */
  setInList(on: boolean): void;
}

/** Builds the merge-mode toolbar into the left and right toolbar areas. */
export function createMergeToolbar(left: HTMLElement, right: HTMLElement, actions: MergeToolbarActions): MergeToolbar {
  // "Apply non-conflicting changes" with a dropdown for one side only.
  const split = el("div", "split-button");
  const main = el("button", "btn split-main", "✦ Apply non-conflicting changes");
  const caret = el("button", "btn split-caret", "▾");
  caret.title = "Apply from one side only";
  caret.setAttribute("aria-label", "Apply from one side only");
  const menu = el("div", "split-menu");
  const fromLocal = el("button", "split-item", "From Local only");
  const fromRemote = el("button", "split-item", "From Remote only");
  const items = [fromLocal, fromRemote];
  for (const item of items) item.setAttribute("role", "menuitem");
  menu.append(...items);
  split.append(main, caret, menu);

  const popup = popupMenu({ button: caret, menu, inside: [split], rows: () => items });
  // Focus goes back to ▾ only if it was in the menu.
  const closeMenu = () => popup.hide(menu.contains(document.activeElement));
  main.addEventListener("click", () => actions.apply("both"));
  fromLocal.addEventListener("click", () => {
    closeMenu();
    actions.apply("local");
  });
  fromRemote.addEventListener("click", () => {
    closeMenu();
    actions.apply("remote");
  });
  main.title = "Apply non-conflicting changes (Ctrl+Shift+A)";

  const [prevChange, nextChange] = changeNavButtons((dir) => actions.change(dir));
  const prevConflict = button("↑ Conflict", "", "Previous unresolved conflict", () => actions.conflict(-1));
  const nextConflict = button("↓ Conflict", "", "Next unresolved conflict", () => actions.conflict(1));
  const nav = el("div", "btn-group");
  nav.append(prevChange, nextChange);
  const conflictNav = el("div", "btn-group");
  conflictNav.append(prevConflict, nextConflict);

  const pill = el("span", "conflict-pill");
  left.append(split, nav, conflictNav, pill);

  const cancel = button("Cancel", "", "Cancel the merge (Esc)", () => actions.cancel());
  const save = button("Save", "btn-primary", "Save the result (Ctrl+S)", () => actions.save());
  right.append(cancel, save);

  let inList = false;
  let changes = 0;
  const changeNav = () => (prevChange.disabled = nextChange.disabled = changes === 0 && !inList);
  return {
    closeMenu,
    changeButtons: [prevChange, nextChange],
    setInList(on) {
      inList = on;
      changeNav();
    },
    update(tracked) {
      const all = nonConflictingLeft(tracked, "both");
      const local = nonConflictingLeft(tracked, "local");
      const remote = nonConflictingLeft(tracked, "remote");
      main.disabled = all === 0;
      caret.disabled = all === 0;
      main.title =
        all === 0 ? "No non-conflicting changes left" : `Apply ${plural(all, "non-conflicting change")} (Ctrl+Shift+A)`;
      fromLocal.disabled = local === 0;
      fromRemote.disabled = remote === 0;
      fromLocal.textContent = `From Local only (${local})`;
      fromRemote.textContent = `From Remote only (${remote})`;
      if (all === 0) closeMenu();

      changes = tracked.length;
      changeNav();
      const conflicts = conflictsLeft(tracked);
      prevConflict.disabled = nextConflict.disabled = conflicts === 0;
      pill.textContent = conflicts === 0 ? "All conflicts resolved" : `${plural(conflicts, "conflict")} left`;
      pill.classList.toggle("conflict-pill-done", conflicts === 0);
    },
  };
}

export interface DiffToolbarActions {
  /** Compares the texts again (editable diffs); no Refresh button without it. */
  refresh?(): void;
  change(dir: Direction): void;
  close(): void;
  /** The Close button's tooltip. */
  closeTitle: string;
}

export interface DiffToolbar {
  /** ↑ and ↓ (previous / next change). */
  changeButtons: HTMLButtonElement[];
  /** The number of changes shown: ↑ / ↓ are disabled without any (unless in a list). */
  update(changes: number): void;
  /** The window shows a file of a list: ↑ / ↓ also lead to its other files, so they stay enabled. */
  setInList(on: boolean): void;
}

/** Builds a two-pane diff's toolbar: Refresh, ↑ / ↓, and Close on the right. */
export function createDiffToolbar(left: HTMLElement, right: HTMLElement, actions: DiffToolbarActions): DiffToolbar {
  if (actions.refresh) {
    const refresh = actions.refresh;
    left.append(button("⟳ Refresh", "", "Compare the two texts (F5 or Ctrl+Enter)", () => refresh()));
  }
  const changeButtons = changeNavButtons((dir) => actions.change(dir));
  const nav = el("div", "btn-group");
  nav.append(...changeButtons);
  left.append(nav);
  right.append(button("Close", "btn-primary", actions.closeTitle, () => actions.close()));

  let inList = false;
  let changes = 0;
  const changeNav = () => {
    for (const b of changeButtons) b.disabled = changes === 0 && !inList;
  };
  changeNav();
  return {
    changeButtons,
    update(n) {
      changes = n;
      changeNav();
    },
    setInList(on) {
      inList = on;
      changeNav();
    },
  };
}
