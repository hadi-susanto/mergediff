import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { NextFile, noticeText, SECOND_PRESS_MS } from "./nextfile.ts";

function clock() {
  let t = 1000;
  return { now: () => t, advance: (ms: number) => (t += ms) };
}

const next = { inList: true, path: "src/b.go" };

describe("noticeText", () => {
  it("names the file and the key", () => {
    assert.equal(noticeText(1, "src/b.go"), "Press F7 again to go to the next file: b.go");
    assert.equal(noticeText(-1, "a.go"), "Press Shift+F7 again to go to the previous file: a.go");
  });
  it("says when there is none", () => {
    assert.equal(noticeText(1, ""), "No next file in the list");
    assert.equal(noticeText(-1, ""), "No previous file in the list");
  });
});

describe("NextFile", () => {
  it("switches on a second press while the notice is shown", () => {
    const c = clock();
    const n = new NextFile(c.now);
    assert.equal(n.second(1), null);
    assert.deepEqual(n.first(1, next), { text: noticeText(1, "src/b.go"), path: "src/b.go" });
    c.advance(SECOND_PRESS_MS - 1);
    assert.equal(n.second(1), "src/b.go");
    assert.equal(n.second(1), null, "used up");
  });
  it("shows the notice again after it closed", () => {
    const c = clock();
    const n = new NextFile(c.now);
    n.first(1, next);
    c.advance(SECOND_PRESS_MS);
    assert.equal(n.second(1), null);
  });
  it("forgets the first press after anything else", () => {
    const n = new NextFile(clock().now);
    n.first(1, next);
    n.cancel();
    assert.equal(n.second(1), null);
  });
  it("needs the same direction", () => {
    const n = new NextFile(clock().now);
    n.first(1, next);
    assert.equal(n.second(-1), null);
    assert.equal(n.second(1), null, "the opposite press used it up");
  });
  it("does not switch when no file was named", () => {
    const n = new NextFile(clock().now);
    assert.deepEqual(n.first(1, { inList: true, path: "" }), { text: "No next file in the list", path: "" });
    assert.equal(n.second(1), null);
  });
  it("does nothing outside a list", () => {
    const n = new NextFile(clock().now);
    assert.equal(n.first(1, { inList: false, path: "" }), null);
    assert.equal(n.second(1), null);
  });
});
