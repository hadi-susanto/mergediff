import assert from "node:assert/strict";
import { describe, it } from "node:test";
import type { RefKind } from "../bindings/github.com/hadi-susanto/mergediff/internal/githistory/models";
import type { CommitRow } from "../bindings/github.com/hadi-susanto/mergediff/internal/session/history/models";
import {
  commitCopyChoices,
  commitMatches,
  filterCommits,
  filterNote,
  keepSelection,
  LOAD_ALL_CAP,
  loadAllCount,
  metaText,
  pillText,
  rangeText,
  relativeDate,
  wantsMore,
} from "./log-core.ts";

function commit(subject: string, more: Partial<CommitRow> = {}): CommitRow {
  return {
    hash: "8b2f6a3c0ffee1234567890abcdef1234567890a",
    short: "8b2f6a3",
    subject,
    author: "Rina Setiawan",
    email: "rina@example.invalid",
    date: "2026-12-01T16:05:00+07:00",
    merge: false,
    parents: 1,
    refs: [],
    ...more,
  } as CommitRow;
}

describe("rangeText", () => {
  it("names HEAD when no range was given and lists the paths", () => {
    assert.deepEqual(rangeText({ range: "", paths: [], limit: 0 }), {
      range: "HEAD",
      under: "",
    });
    assert.deepEqual(
      rangeText({
        range: "main..feature/checkout",
        paths: ["src", "docs"],
        limit: 0,
      }),
      {
        range: "main..feature/checkout",
        under: "src/, docs/",
      },
    );
  });
});

describe("pillText", () => {
  it("counts the total, or what is loaded while it is unknown", () => {
    assert.equal(pillText(200, 42), "42 commits");
    assert.equal(pillText(1, 1), "1 commit");
    assert.equal(pillText(200, -1), "200 loaded");
  });
});

describe("relativeDate", () => {
  const now = new Date("2026-12-05T12:00:00Z");
  it("reads like a person would say it", () => {
    assert.equal(relativeDate("2026-12-05T11:59:40Z", now), "just now");
    assert.equal(relativeDate("2026-12-05T11:59:00Z", now), "1 minute ago");
    assert.equal(relativeDate("2026-12-05T10:00:00Z", now), "2 hours ago");
    assert.equal(relativeDate("2026-12-04T10:00:00Z", now), "yesterday");
    assert.equal(relativeDate("2026-12-01T12:00:00Z", now), "4 days ago");
    assert.equal(relativeDate("2026-11-20T12:00:00Z", now), "2 weeks ago");
    assert.equal(relativeDate("2026-08-01T12:00:00Z", now), "4 months ago");
    assert.equal(relativeDate("2024-12-01T12:00:00Z", now), "2 years ago");
  });
  it("keeps a date it cannot read, and a future one is just now", () => {
    assert.equal(relativeDate("nonsense", now), "nonsense");
    assert.equal(relativeDate("2027-01-01T00:00:00Z", now), "just now");
  });
});

describe("metaText", () => {
  const now = new Date("2026-12-02T12:00:00Z");
  it("joins hash, author and date, and counts a merge's parents", () => {
    assert.equal(
      metaText(commit("a"), now),
      "8b2f6a3 · Rina Setiawan · yesterday",
    );
    assert.equal(
      metaText(commit("m", { merge: true, parents: 2 }), now),
      "8b2f6a3 · Rina Setiawan · yesterday · 2 parents",
    );
    assert.equal(
      metaText(commit("a", { author: "" }), now),
      "8b2f6a3 · (no author) · yesterday",
    );
  });
});

describe("the commit filter", () => {
  const cs = [
    commit("Add Stripe checkout", {
      refs: [
        {
          name: "feature/checkout",
          kind: "branch" as RefKind,
        },
      ],
    }),
    commit("Remove the legacy calculator", {
      author: "Bayu Pranoto",
      hash: "5e09d17aaaa",
      short: "5e09d17",
    }),
  ];
  it("matches subject, author, hashes and refs, ignoring case", () => {
    assert.ok(commitMatches(cs[0], "STRIPE"));
    assert.ok(commitMatches(cs[1], "bayu"));
    assert.ok(commitMatches(cs[1], "5e09d"));
    assert.ok(commitMatches(cs[0], "feature/check"));
    assert.ok(!commitMatches(cs[0], "legacy"));
    assert.ok(commitMatches(cs[0], "  "));
  });
  it("filters a copy", () => {
    assert.deepEqual(
      filterCommits(cs, "legacy").map((c) => c.subject),
      ["Remove the legacy calculator"],
    );
    const all = filterCommits(cs, "");
    assert.equal(all.length, 2);
    assert.notEqual(all, cs);
  });
  it("notes that only loaded commits are filtered", () => {
    assert.equal(filterNote(true, 200, false), "Filtering 200 loaded commits");
    assert.equal(filterNote(true, 200, true), "");
    assert.equal(filterNote(false, 200, false), "");
  });
});

describe("paging", () => {
  it("asks for more near the end, once at a time, until done", () => {
    assert.ok(wantsMore(170, 200, false, false));
    assert.ok(!wantsMore(100, 200, false, false));
    assert.ok(!wantsMore(199, 200, true, false));
    assert.ok(!wantsMore(199, 200, false, true));
  });
  it("keeps the selected commit after a reload when it is still listed", () => {
    const cs = [commit("a", { hash: "a1" }), commit("b", { hash: "b2" })];
    assert.equal(keepSelection(cs, "b2"), 1);
    assert.equal(keepSelection(cs, "gone"), 0);
    assert.equal(keepSelection(cs, null), 0);
    assert.equal(keepSelection([], "a1"), -1);
  });
});

describe("commitCopyChoices", () => {
  it("offers the short hash first", () => {
    const c = commitCopyChoices(commit("Fix it"));
    assert.deepEqual(
      c.map((x) => [x.kind, x.label, x.text]),
      [
        ["name", "Short hash", "8b2f6a3"],
        ["full", "Full hash", "8b2f6a3c0ffee1234567890abcdef1234567890a"],
        ["subject", "Subject", "Fix it"],
        ["hash-subject", "Hash and subject", "8b2f6a3 Fix it"],
      ],
    );
  });
});

describe("loadAllCount", () => {
  it("asks for the rest up to the cap", () => {
    assert.equal(loadAllCount(200, false), LOAD_ALL_CAP - 200);
  });
  it("asks for nothing once complete or at the cap", () => {
    assert.equal(loadAllCount(200, true), 0);
    assert.equal(loadAllCount(LOAD_ALL_CAP, false), 0);
    assert.equal(loadAllCount(LOAD_ALL_CAP + 5, false), 0);
  });
});
