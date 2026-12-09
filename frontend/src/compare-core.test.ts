import assert from "node:assert/strict";
import { describe, it } from "node:test";
import type { RevCompareInfo, RevSide } from "../bindings/github.com/hadi-susanto/mergediff/internal/session/history/models";
import type { RefKind } from "../bindings/github.com/hadi-susanto/mergediff/internal/githistory/models";
import {
  countLinks,
  countNumber,
  middleText,
  noteText,
  pathsText,
  sideChip,
} from "./compare-core.ts";

function side(name: string, more: Partial<RevSide> = {}): RevSide {
  return {
    name,
    label: `${name} (3f2a1b9)`,
    hash: "3f2a1b9c",
    short: "3f2a1b9",
    subject: "s",
    author: "a",
    email: "e",
    date: "2026-11-27T16:05:00+07:00",
    refs: [],
    ...more,
  } as RevSide;
}

function info(more: Partial<RevCompareInfo> = {}): RevCompareInfo {
  return {
    a: side("main"),
    b: side("feature/checkout-session"),
    base: null,
    threeDot: false,
    multipleBases: false,
    paths: [],
    counts: { ahead: 0, behind: 0, known: false },
    aheadRange: "main..feature/checkout-session",
    behindRange: "feature/checkout-session..main",
    ...more,
  } as RevCompareInfo;
}

describe("countLinks", () => {
  it("reads … while the counts are not known, with no second link", () => {
    const l = countLinks(info());
    assert.equal(l.length, 1);
    assert.equal(l[0].n, null);
    assert.equal(l[0].active, false);
    assert.equal(countNumber(l[0].n), "…");
    assert.equal(l[0].text, "commits in feature/checkout-session not in main");
  });
  it("links both counts once known", () => {
    const l = countLinks(
      info({ counts: { ahead: 7, behind: 2, known: true } }),
    );
    assert.deepEqual(
      l.map((x) => [x.which, x.n, x.active, x.text]),
      [
        ["ahead", 7, true, "commits in feature/checkout-session not in main"],
        ["behind", 2, true, "commits in main not in feature/checkout-session"],
      ],
    );
  });
  it("leaves out a zero second count and does not link a zero first one", () => {
    const l = countLinks(
      info({ counts: { ahead: 0, behind: 0, known: true } }),
    );
    assert.equal(l.length, 1);
    assert.equal(l[0].active, false);
    assert.equal(countNumber(l[0].n), "0");
  });
  it("says commit for one", () => {
    const l = countLinks(
      info({ counts: { ahead: 1, behind: 1, known: true } }),
    );
    assert.match(l[0].text, /^commit in /);
    assert.match(l[1].text, /^commit in /);
  });
  it("shortens long names in the middle", () => {
    const long = "feature/" + "x".repeat(60);
    const l = countLinks(info({ b: side(long) }));
    assert.ok(l[0].text.includes("…"));
    assert.ok(!l[0].text.includes(long));
  });
  it("formats large numbers", () => {
    assert.equal(countNumber(12345), "12,345");
  });
});

describe("middleText and noteText", () => {
  it("are empty without a merge base", () => {
    assert.equal(middleText(info()), null);
    assert.equal(noteText(info()), "");
  });
  it("name the merge base and the criss-cross case", () => {
    const base = side("merge-base", { short: "b81d4f0" });
    assert.deepEqual(middleText(info({ base, threeDot: true })), {
      base: "b81d4f0",
      multiple: "",
    });
    assert.equal(
      middleText(info({ base, threeDot: true, multipleBases: true }))?.multiple,
      "multiple merge bases · using b81d4f0",
    );
    assert.match(
      noteText(info({ base })),
      /merge-base, as in git diff A\.\.\.B/,
    );
  });
});

describe("sideChip", () => {
  it("is null for a hash", () => {
    assert.equal(sideChip(side("3f2a", { label: "3f2a1b9" })), null);
  });
  it("takes the kind of the matching ref", () => {
    const tag = side("v1.2", {
      refs: [{ name: "v1.2", kind: "tag" as RefKind }],
    });
    assert.deepEqual(sideChip(tag), { text: "v1.2", kind: "tag" });
    assert.deepEqual(sideChip(side("HEAD")), { text: "HEAD", kind: "head" });
    assert.deepEqual(sideChip(side("main~3")), {
      text: "main~3",
      kind: "branch",
    });
  });
});

describe("pathsText", () => {
  it("lists the PATHs", () => {
    assert.equal(pathsText(info()), "");
    assert.equal(
      pathsText(info({ paths: ["src", "docs"] })),
      "under src, docs",
    );
  });
});
