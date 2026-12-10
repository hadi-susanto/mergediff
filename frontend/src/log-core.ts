// The Log window's logic without the DOM (tested in log-core.test.ts): the
// top bar's texts, the commit filter over the commits loaded so far, the
// rows' relative dates, the commit copy menu and the paging (CommitPager).

import type { CopyChoice } from "../bindings/github.com/hadi-susanto/mergediff/internal/session/models";
import type {
  CommitPage,
  CommitRow,
  LogInfo,
} from "../bindings/github.com/hadi-susanto/mergediff/internal/session/history/models";
import { refLabel } from "./show-core.ts";
import { errorMessage, plural } from "./util.ts";

/** Commits asked for at a time, and at most (Load all); session.LogPageSize, LogLoadAllCap. */
export const PAGE_SIZE = 200;
export const LOAD_ALL_CAP = 20000;
/** Rows from the end of the list at which the next page is asked for. */
export const NEAR_END = 40;
/** Pause after a selection before its commit is read (a held ↓ reads one). */
export const SELECT_DELAY_MS = 120;

/** The top bar: the range ("HEAD" when none was given) and "under src/, docs/". */
export function rangeText(info: LogInfo): { range: string; under: string } {
  const paths = (info.paths ?? []).map((p) => p + "/");
  return { range: info.range || "HEAD", under: paths.join(", ") };
}

/** The count pill: "42 commits", or "200 loaded" while the total is not known. */
export function pillText(loaded: number, total: number): string {
  return total >= 0 ? plural(total, "commit") : `${loaded} loaded`;
}

/** When iso was, from now: "just now", "5 minutes ago", "yesterday", "3 weeks ago"… */
export function relativeDate(iso: string, now: Date): string {
  const t = new Date(iso).getTime();
  if (Number.isNaN(t)) return iso;
  const s = Math.max(0, (now.getTime() - t) / 1000);
  const min = Math.floor(s / 60);
  const h = Math.floor(s / 3600);
  const d = Math.floor(s / 86400);
  if (min < 1) return "just now";
  if (h < 1) return `${plural(min, "minute")} ago`;
  if (d < 1) return `${plural(h, "hour")} ago`;
  if (d === 1) return "yesterday";
  if (d < 7) return `${d} days ago`;
  if (d < 31) return `${plural(Math.floor(d / 7), "week")} ago`;
  if (d < 365) return `${plural(Math.floor(d / 30), "month")} ago`;
  return `${plural(Math.floor(d / 365), "year")} ago`;
}

/** The second line of a row: "<short> · <author> · <when>", and "· N parents" for a merge. */
export function metaText(c: CommitRow, now: Date): string {
  const parts = [c.short, c.author || "(no author)", relativeDate(c.date, now)];
  if (c.merge) parts.push(`${c.parents} parents`);
  return parts.join(" · ");
}

/**
 * Whether c matches the filter text: a case-insensitive substring of its
 * subject, author, short or full hash, or a ref name.
 */
export function commitMatches(c: CommitRow, text: string): boolean {
  const t = text.trim().toLowerCase();
  if (!t) return true;
  const fields = [c.subject, c.author, c.hash, ...(c.refs ?? []).map(refLabel)];
  return fields.some((f) => f.toLowerCase().includes(t));
}

/** The commits shown for a filter text. */
export function filterCommits(commits: readonly CommitRow[], text: string): CommitRow[] {
  return text.trim() ? commits.filter((c) => commitMatches(c, text)) : commits.slice();
}

/** The status-bar note while a filter hides commits not loaded yet; "" when there is none. */
export function filterNote(filtering: boolean, loaded: number, done: boolean): string {
  return filtering && !done ? `Filtering ${plural(loaded, "loaded commit")}` : "";
}

/** Whether the list should ask for the next page: the view reaches near its end. */
export function wantsMore(lastShown: number, loaded: number, done: boolean, busy: boolean): boolean {
  return !done && !busy && lastShown >= loaded - NEAR_END;
}

/** The commit copy menu: short hash (the default), full hash, subject, both. */
export function commitCopyChoices(c: CommitRow): CopyChoice[] {
  const choice = (kind: string, label: string, text: string): CopyChoice => ({
    kind,
    label,
    text,
    reason: "",
  });
  return [
    choice("name", "Short hash", c.short),
    choice("full", "Full hash", c.hash),
    choice("subject", "Subject", c.subject),
    choice("hash-subject", "Hash and subject", `${c.short} ${c.subject}`),
  ];
}

/**
 * Where the selection goes after the list is loaded again (F5): the same
 * commit when it is still listed, else the first.
 */
export function keepSelection(commits: readonly CommitRow[], hash: string | null): number {
  if (commits.length === 0) return -1;
  const i = hash ? commits.findIndex((c) => c.hash === hash) : -1;
  return i >= 0 ? i : 0;
}

/**
 * How many commits "Load all" asks for after loaded: up to the cap, and
 * none when the list is complete or at the cap (a held End, or a second
 * Load all waiting behind the first, asks for nothing).
 */
export function loadAllCount(loaded: number, done: boolean): number {
  return done ? 0 : Math.max(0, LOAD_ALL_CAP - loaded);
}

/** What CommitPager reads from the backend. */
export interface PagerBackend {
  commits(offset: number, n: number): Promise<CommitPage>;
  /** Waits for the number of commits in the range. */
  count(): Promise<number>;
}

/** What CommitPager tells the window. */
export interface PagerEvents {
  /** A page was appended to loaded (the list can append those rows). */
  added(rows: CommitRow[]): void;
  /** loaded was replaced or completed (F5, Load all): show the list again. */
  reset(): void;
  /** The counts, done or the page error changed (the footer, the pill). */
  changed(): void;
}

/**
 * The Log window's commits, read a page at a time: one request at a time,
 * and a reply for a list F5 replaced (an older generation) is dropped.
 * "Load all" waits for the page on its way, then asks for the rest up to
 * the cap, never for nothing (a held End, a second Load all).
 */
export class CommitPager {
  /** Every commit read so far, in order. */
  loaded: CommitRow[] = [];
  /** The range's size; -1 until known. */
  total = -1;
  /** Every commit is read. */
  done = false;
  /** The last page failed: no more pages until retry(). */
  pageError = "";
  private running: Promise<unknown> | null = null;
  private generation = 0;
  private readonly backend: PagerBackend;
  private readonly events: PagerEvents;

  constructor(backend: PagerBackend, events: PagerEvents) {
    this.backend = backend;
    this.events = events;
  }

  /** A page is on its way. */
  get busy(): boolean {
    return this.running !== null;
  }

  /** The range's size if known (all read counts too), else -1. */
  get known(): number {
    return this.done ? this.loaded.length : this.total;
  }

  /** Reads the list from the top (start, F5); rejects when that fails. */
  async reload(): Promise<void> {
    const gen = ++this.generation;
    const page = await this.request(this.backend.commits(0, PAGE_SIZE));
    if (gen !== this.generation) return;
    this.loaded = [];
    this.total = -1;
    this.done = false;
    this.pageError = "";
    this.add(page);
    if (!this.done) this.askCount(gen);
    this.events.reset();
  }

  /** Reads the next page, unless one is on its way, all are read or the last failed. */
  async loadMore(): Promise<void> {
    if (this.busy || this.done || this.pageError) return;
    const gen = this.generation;
    let page: CommitPage;
    try {
      page = await this.request(this.backend.commits(this.loaded.length, PAGE_SIZE));
    } catch (err) {
      if (gen !== this.generation) return;
      this.pageError = errorMessage(err);
      this.events.changed();
      return;
    }
    if (gen !== this.generation) return;
    const before = this.loaded.length;
    this.add(page);
    this.events.added(this.loaded.slice(before));
    this.events.changed();
  }

  /** Reads every commit left, up to the cap ("Load all", End). */
  async loadAll(): Promise<void> {
    while (this.running) await this.running.catch(() => {});
    const n = loadAllCount(this.loaded.length, this.done);
    if (n <= 0) return;
    const gen = this.generation;
    try {
      const page = await this.request(this.backend.commits(this.loaded.length, n));
      if (gen !== this.generation) return;
      this.add(page);
      this.done = true; // the cap is the end
    } catch (err) {
      if (gen !== this.generation) return;
      this.pageError = errorMessage(err);
    }
    this.events.reset();
  }

  /** The list showed row lastShown: read the next page when near the end (not while filtering). */
  maybeMore(lastShown: number, filtering: boolean): void {
    if (!filtering && wantsMore(lastShown, this.loaded.length, this.done, this.busy || this.pageError !== ""))
      void this.loadMore();
  }

  /** Tries the failed page again. */
  retry(): void {
    this.pageError = "";
    void this.loadMore();
  }

  /** Waits for p as the request on its way (busy until the newest one settles). */
  private request<T>(p: Promise<T>): Promise<T> {
    const mine: Promise<T> = p.finally(() => {
      if (this.running === mine) this.running = null;
    });
    this.running = mine;
    return mine;
  }

  private add(page: CommitPage): void {
    this.loaded = this.loaded.concat(page.commits ?? []);
    this.done = page.done;
    if (page.total >= 0) this.total = page.total;
  }

  private askCount(gen: number): void {
    this.backend
      .count()
      .then((n) => {
        if (gen !== this.generation) return;
        this.total = n;
        this.events.changed();
      })
      // Cosmetic: the pill keeps "N loaded".
      .catch((err) => console.error("counting the commits failed", err));
  }
}
