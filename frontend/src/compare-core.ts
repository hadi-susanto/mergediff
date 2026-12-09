// DOM-free logic of the compare window (compareview.ts): the texts of its
// header, its count links and its revision chips.

import type { RevCompareInfo, RevSide } from "../bindings/github.com/hadi-susanto/mergediff/internal/session/history/models";
import { middleEllipsis } from "./filelist-core.ts";

/** The longest revision name shown whole (as the backend's nameMax). */
export const NAME_MAX = 40;

/** A count link: which log it opens, its number (null while counted) and its text. */
export interface CountLink {
  which: "ahead" | "behind";
  n: number | null;
  /** The words after the number: "commits in feature not in main". */
  text: string;
  /** The link can be clicked: the count is known and not zero. */
  active: boolean;
}

function name(s: string): string {
  return middleEllipsis(s, NAME_MAX);
}

function commits(n: number | null): string {
  return n === 1 ? "commit" : "commits";
}

/**
 * The count links: B's commits not in A, and, once known and not zero, A's
 * commits not in B. A zero count is plain text; an unknown one reads "…".
 */
export function countLinks(info: RevCompareInfo): CountLink[] {
  const known = info.counts.known;
  const a = name(info.a.name);
  const b = name(info.b.name);
  const ahead = known ? info.counts.ahead : null;
  const links: CountLink[] = [
    {
      which: "ahead",
      n: ahead,
      text: `${commits(ahead)} in ${b} not in ${a}`,
      active: known && info.counts.ahead > 0,
    },
  ];
  if (known && info.counts.behind > 0)
    links.push({
      which: "behind",
      n: info.counts.behind,
      text: `${commits(info.counts.behind)} in ${a} not in ${b}`,
      active: true,
    });
  return links;
}

/** The number of a count link: "…" while it is counted. */
export function countNumber(n: number | null): string {
  return n === null ? "…" : n.toLocaleString("en-US");
}

/** Between the two blocks: the merge base for A...B, nothing else. */
export function middleText(info: RevCompareInfo): {
  base: string;
  multiple: string;
} | null {
  if (!info.base) return null;
  return {
    base: info.base.short,
    multiple: info.multipleBases
      ? `multiple merge bases · using ${info.base.short}`
      : "",
  };
}

/** The note after the counts. */
export function noteText(info: RevCompareInfo): string {
  return info.base ? "left side is the merge-base, as in git diff A...B" : "";
}

/**
 * The chip of a side: its name as typed, with the kind of the matching ref
 * for its colour; null when the name is the hash (shown once, as the hash).
 */
export function sideChip(s: RevSide): { text: string; kind: string } | null {
  if (s.label === s.short) return null;
  const ref = (s.refs ?? []).find(
    (r) => r.name === s.name || r.name.endsWith("/" + s.name),
  );
  const kind = s.name === "HEAD" ? "head" : (ref?.kind ?? "branch");
  return { text: name(s.name), kind };
}

/** The "PATH" note under the counts: "under src/, docs/"; "" for no PATHs. */
export function pathsText(info: RevCompareInfo): string {
  const p = info.paths ?? [];
  return p.length === 0 ? "" : `under ${p.join(", ")}`;
}
