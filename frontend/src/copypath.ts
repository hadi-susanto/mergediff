// DOM-free logic of the copy-path menu (copymenu.ts): shortening the
// previews, the default choice, and moving between the enabled rows.

import type { CopyChoice } from "../bindings/github.com/hadi-susanto/mergediff/internal/session/models";
import { moveOver } from "./util.ts";

/** text shortened in the middle with "…" to at most max characters. */
export function shorten(text: string, max: number): string {
  const chars = [...text];
  if (chars.length <= max) return text;
  const head = Math.ceil((max - 1) / 2);
  const tail = max - 1 - head;
  return chars.slice(0, head).join("") + "…" + chars.slice(chars.length - tail).join("");
}

/** Whether choice c can be copied (it has a text; else it shows a reason). */
export function enabled(c: CopyChoice): boolean {
  return c.text !== "";
}

/** The choice copied by default (⧉, Ctrl/Cmd+Shift+C): the file name. */
export function defaultChoice(choices: readonly CopyChoice[]): CopyChoice | undefined {
  return choices.find((c) => c.kind === "name" && enabled(c)) ?? choices.find(enabled);
}

/**
 * The row a menu key moves to from row `from` (-1: none yet), skipping
 * disabled rows: ArrowDown / ArrowUp wrap around, Home / End go to the
 * first / last enabled row. -1 when there is no enabled row or key is not
 * a movement key.
 */
export function moveTo(choices: readonly CopyChoice[], from: number, key: string): number {
  return moveOver(choices.map(enabled), from, key);
}

/** The row digit key ("1".."9") picks, by position; -1 if none or disabled. */
export function digitRow(choices: readonly CopyChoice[], key: string): number {
  if (!/^[1-9]$/.test(key)) return -1;
  const i = Number(key) - 1;
  return i < choices.length && enabled(choices[i]) ? i : -1;
}
