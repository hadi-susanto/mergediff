// The header of one Git commit: subject, refs, short hash with a copy
// button, author, date, the message (collapsed past two lines) and, for a
// merge, the parent picker. Shared by the Show window (in its toolbar) and
// the Log window (above its file list).

import type { CommitView } from "../bindings/github.com/hadi-susanto/mergediff/internal/session/history/models";
import { showError } from "./dialogs.ts";
import { el } from "./dom.ts";
import { showNotice } from "./notice.ts";
import { errorMessage } from "./util.ts";
import {
  bodyPreview,
  messageBody,
  parentLabel,
  refLabel,
} from "./show-core.ts";

const COPIED_MS = 1500;

export interface CommitHeaderOptions {
  /** Copies text to the clipboard. */
  copy(text: string): Promise<void>;
  /** A merge's parent was chosen (0-based); the first is chosen at the start. */
  parentChosen(i: number): void;
}

/** The date as the viewer reads it; the author's own offset is the tooltip. */
export function dateText(iso: string): string {
  const d = new Date(iso);
  return Number.isNaN(d.getTime())
    ? iso
    : d.toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });
}

/** The header: subject, refs, meta line, message and, for a merge, the parent picker. */
export function renderCommitHeader(
  c: CommitView,
  o: CommitHeaderOptions,
): HTMLElement {
  const head = el("div", "show-head");

  // A heading, so the subject and the refs are one accessible name.
  const title = el("h1", "show-title");
  title.append(el("span", "show-subject", c.subject));
  if (c.merge) title.append(el("span", "tag show-merge", "Merge"));
  for (const r of c.refs ?? [])
    title.append(el("span", `ref ref-${r.kind}`, refLabel(r)));
  head.append(title);

  const meta = el("div", "show-meta");
  const hash = el("span", "mono show-hash", c.short);
  hash.title = c.hash;
  const copy = el("button", "show-copy", "⧉");
  copy.type = "button";
  copy.title = "Copy the commit hash";
  copy.setAttribute("aria-label", "Copy the commit hash");
  copy.addEventListener("click", () => {
    o.copy(c.hash)
      .then(() => showNotice(copy, `Copied: ${c.hash}`, COPIED_MS))
      .catch((err) => showError(`Could not copy: ${errorMessage(err)}`));
  });
  const date = el("span", "", dateText(c.date));
  date.title = c.date;
  meta.append(hash, copy, " · ", c.author, " · ", date);
  if (c.merge) meta.append(` · ${c.parents?.length ?? 0} parents`);
  head.append(meta);

  const body = messageBody(c.message);
  if (body) {
    const preview = bodyPreview(body);
    const text = el("div", "show-body", preview.text);
    head.append(text);
    if (preview.more) {
      const toggle = el("button", "show-toggle", "Show full message ▸");
      toggle.type = "button";
      toggle.setAttribute("aria-expanded", "false");
      toggle.addEventListener("click", () => {
        const open = toggle.getAttribute("aria-expanded") !== "true";
        toggle.setAttribute("aria-expanded", String(open));
        toggle.textContent = open
          ? "Hide full message ▾"
          : "Show full message ▸";
        text.textContent = open ? body : preview.text;
      });
      head.append(toggle);
    }
  }

  if (c.merge && (c.parents?.length ?? 0) > 1)
    head.append(parentPicker(c, o.parentChosen));
  return head;
}

/** "Changes against" with one segment per parent (a radio group, ← / → move). */
function parentPicker(c: CommitView, chosen: (i: number) => void): HTMLElement {
  const row = el("div", "show-against");
  row.append(el("span", "show-against-label", "Changes against"));
  const group = el("div", "seg");
  group.setAttribute("role", "radiogroup");
  group.setAttribute("aria-label", "Changes against");
  const buttons = (c.parents ?? []).map((p, i) => {
    const b = el("button", "seg-item", parentLabel(i, p));
    b.type = "button";
    b.setAttribute("role", "radio");
    b.addEventListener("click", () => pick(i));
    group.append(b);
    return b;
  });
  const pick = (i: number) => {
    buttons.forEach((b, j) => {
      b.classList.toggle("seg-active", i === j);
      b.setAttribute("aria-checked", String(i === j));
      b.tabIndex = i === j ? 0 : -1;
    });
    chosen(i);
  };
  group.addEventListener("keydown", (e) => {
    const at = buttons.indexOf(document.activeElement as HTMLButtonElement);
    const step =
      e.key === "ArrowRight" || e.key === "ArrowDown"
        ? 1
        : e.key === "ArrowLeft" || e.key === "ArrowUp"
          ? -1
          : 0;
    if (at < 0 || !step) return;
    e.preventDefault();
    const next = (at + step + buttons.length) % buttons.length;
    pick(next);
    buttons[next].focus();
  });
  row.append(group);
  buttons.forEach((b, j) => {
    b.classList.toggle("seg-active", j === 0);
    b.setAttribute("aria-checked", String(j === 0));
    b.tabIndex = j === 0 ? 0 : -1;
  });
  return row;
}
