// The Log window's commit list: virtual two-line rows (subject and refs,
// then hash · author · date), one selected, keyboard and mouse. It is not a
// FileList: rows are taller, keyed by hash and have no columns or groups.
// The focus stays on the list; the selected row is announced through
// aria-activedescendant, as in filelist.ts.

import type { CommitRow } from "../bindings/github.com/hadi-susanto/mergediff/internal/session/history/models";
import { el } from "./dom.ts";
import { scrollToShow, visibleWindow } from "./filelist-core.ts";
import { isDoubleClick } from "./filelist.ts";
import { metaText } from "./log-core.ts";
import { refLabel } from "./show-core.ts";

/** Must match .cl-row's height in styles.css. */
export const COMMIT_ROW_HEIGHT = 52;

export interface CommitListOptions {
  /** The selection moved to commit c (row i). */
  selected(c: CommitRow, i: number): void;
  /** A row was double-clicked. */
  open(c: CommitRow): void;
  /** Enter or →: move to the files. */
  toFiles(): void;
  /** The rows in view reach lastShown (0-based): time to load more. */
  scrolled(lastShown: number): void;
  /** The user scrolled the list (a floating menu by a row closes). */
  onScroll?(): void;
  /** End was pressed: load everything, then go to the last row. */
  end(): void;
  /** The footer's Retry link was used after a failed page. */
  retry(): void;
  /** What to put after the selected row's subject (the copy control), if anything. */
  afterSubject?(c: CommitRow): HTMLElement | null;
}

let listCount = 0;

export class CommitList {
  readonly root: HTMLElement;
  private readonly body: HTMLElement;
  private readonly canvas: HTMLElement;
  private readonly footer: HTMLElement;
  private readonly idPrefix = `cl${++listCount}-row-`;
  private rows: CommitRow[] = [];
  private current = -1;
  private rendered = new Map<number, HTMLElement>();
  private lastPress = { index: -1, time: 0 };
  private frame = 0;
  // Holds afterSubject's element on the selected row; moved, not rebuilt.
  private readonly extraHolder = el("span", "cl-extra");

  constructor(private readonly o: CommitListOptions) {
    this.root = el("div", "cl");
    this.root.tabIndex = 0;
    this.root.setAttribute("role", "listbox");
    this.root.setAttribute("aria-label", "Commits");
    this.body = el("div", "cl-body");
    this.canvas = el("div", "cl-canvas");
    this.footer = el("div", "cl-footer");
    this.footer.hidden = true;
    this.body.append(this.canvas, this.footer);
    this.root.append(this.body);

    this.body.addEventListener("scroll", () => {
      this.o.onScroll?.();
      this.schedule();
    });
    new ResizeObserver(() => this.schedule()).observe(this.body);
    this.canvas.addEventListener("mousedown", (e) => this.press(e));
    this.root.addEventListener("keydown", (e) => this.onKey(e));
  }

  /** Shows rows; the selection moves to index select (-1: none) without telling selected. */
  setRows(rows: CommitRow[], select = this.current): void {
    this.rows = rows;
    this.current =
      rows.length === 0 ? -1 : Math.min(Math.max(select, -1), rows.length - 1);
    this.canvas.style.height = `${rows.length * COMMIT_ROW_HEIGHT}px`;
    for (const e of this.rendered.values()) e.remove();
    this.rendered.clear();
    // The kept selection comes into view (e.g. the filter was cleared).
    this.reveal();
    this.render();
  }

  /** Adds rows at the end (a page loaded); the selection stays. */
  append(rows: CommitRow[]): void {
    if (rows.length === 0) return;
    this.rows = this.rows.concat(rows);
    this.canvas.style.height = `${this.rows.length * COMMIT_ROW_HEIGHT}px`;
    this.render();
  }

  /** The text under the rows ("Loading more…", an error with a Retry link); "" hides it. */
  setFooter(text: string, retry = false): void {
    this.footer.replaceChildren(text);
    if (retry) {
      const b = el("button", "link-btn", "Retry");
      b.type = "button";
      b.addEventListener("click", () => this.o.retry());
      this.footer.append(" ", b);
    }
    this.footer.hidden = text === "";
  }

  all(): readonly CommitRow[] {
    return this.rows;
  }

  selectedRow(): CommitRow | null {
    return this.rows[this.current] ?? null;
  }

  selectedIndex(): number {
    return this.current;
  }

  focus(): void {
    this.root.focus();
  }

  /** Selects row i, scrolls it into view and tells selected. */
  select(i: number): void {
    if (i < 0 || i >= this.rows.length) return;
    const changed = i !== this.current;
    this.current = i;
    this.reveal();
    this.paint();
    if (changed) this.o.selected(this.rows[i], i);
  }

  private reveal(): void {
    if (this.current < 0) return;
    this.body.scrollTop = scrollToShow(
      this.current,
      this.body.scrollTop,
      this.canvasViewport(),
      COMMIT_ROW_HEIGHT,
    );
  }

  /** The height rows can take (the footer, when shown, is below the rows). */
  private canvasViewport(): number {
    return this.body.clientHeight;
  }

  /** Renders on the next animation frame (at most once per frame), as FileList does. */
  private schedule(): void {
    if (this.frame) return;
    this.frame = requestAnimationFrame(() => {
      this.frame = 0;
      this.render();
    });
  }

  private render(): void {
    const { start, end } = visibleWindow(
      this.body.scrollTop,
      this.body.clientHeight,
      COMMIT_ROW_HEIGHT,
      this.rows.length,
    );
    for (const [i, e] of this.rendered) {
      if (i < start || i >= end) {
        e.remove();
        this.rendered.delete(i);
      }
    }
    const now = new Date();
    for (let i = start; i < end; i++) {
      if (this.rendered.has(i)) continue;
      const row = this.fill(this.rows[i], now);
      row.id = this.idPrefix + i;
      row.dataset.index = String(i);
      row.style.transform = `translateY(${i * COMMIT_ROW_HEIGHT}px)`;
      this.rendered.set(i, row);
      this.canvas.appendChild(row);
    }
    this.paint();
    if (end > 0) this.o.scrolled(end - 1);
  }

  private fill(c: CommitRow, now: Date): HTMLElement {
    const row = el("div", c.merge ? "cl-row cl-merge" : "cl-row");
    row.setAttribute("role", "option");
    const line = el("div", "cl-line");
    line.append(el("span", "cl-dot"), el("span", "cl-subject", c.subject));
    if (c.merge) line.append(el("span", "tag show-merge", "Merge"));
    for (const r of c.refs ?? [])
      line.append(el("span", `ref ref-${r.kind}`, refLabel(r)));
    const meta = el("div", "cl-meta", metaText(c, now));
    meta.title = c.date;
    row.append(line, meta);
    return row;
  }

  private paint(): void {
    for (const [i, e] of this.rendered) {
      const sel = i === this.current;
      e.classList.toggle("cl-selected", sel);
      e.setAttribute("aria-selected", String(sel));
    }
    const cur = this.rendered.get(this.current);
    if (cur) this.root.setAttribute("aria-activedescendant", cur.id);
    else this.root.removeAttribute("aria-activedescendant");
    // The copy control follows the selected row (moved only when the row changes).
    const c = this.rows[this.current];
    const extra = c && cur ? this.o.afterSubject?.(c) : null;
    const subject = cur?.querySelector(".cl-subject");
    if (extra && subject) {
      if (this.extraHolder.firstChild !== extra) this.extraHolder.replaceChildren(extra);
      if (subject.nextSibling !== this.extraHolder) subject.after(this.extraHolder);
    } else {
      this.extraHolder.remove();
    }
  }

  private press(e: MouseEvent): void {
    if (e.button !== 0) return;
    if ((e.target as HTMLElement).closest(".cl-extra")) return;
    const row = (e.target as HTMLElement).closest<HTMLElement>(".cl-row");
    if (!row) return;
    const i = Number(row.dataset.index);
    e.preventDefault(); // keep the focus on the list
    this.root.focus();
    const now = performance.now();
    const double = isDoubleClick(this.lastPress, i, now);
    this.lastPress = { index: i, time: now };
    this.select(i);
    if (double) {
      this.lastPress = { index: -1, time: 0 };
      this.o.open(this.rows[i]);
    }
  }

  private onKey(e: KeyboardEvent): void {
    if (e.altKey || e.ctrlKey || e.metaKey) return;
    const page = Math.max(
      1,
      Math.floor(this.body.clientHeight / COMMIT_ROW_HEIGHT) - 1,
    );
    const at = Math.max(this.current, 0);
    switch (e.key) {
      case "ArrowDown":
        this.select(
          this.current < 0 ? 0 : Math.min(at + 1, this.rows.length - 1),
        );
        break;
      case "ArrowUp":
        this.select(Math.max(at - 1, 0));
        break;
      case "PageDown":
        this.select(Math.min(at + page, this.rows.length - 1));
        break;
      case "PageUp":
        this.select(Math.max(at - page, 0));
        break;
      case "Home":
        this.select(0);
        break;
      case "End":
        if (!e.repeat) this.o.end(); // held: one Load all, not one per repeat
        break;
      case "Enter":
      case "ArrowRight":
        if (e.repeat) break;
        this.o.toFiles();
        break;
      default:
        return;
    }
    e.preventDefault();
  }
}
