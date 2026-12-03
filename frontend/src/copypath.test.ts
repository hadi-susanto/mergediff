import assert from "node:assert/strict";
import { describe, it } from "node:test";
import type { CopyChoice } from "../bindings/github.com/hadi-susanto/mergediff/internal/session/models";
import { defaultChoice, digitRow, moveTo, shorten } from "./copypath.ts";

const choice = (kind: string, text: string, reason = ""): CopyChoice => ({ kind, label: kind, text, reason });
const all: CopyChoice[] = [
  choice("name", "a.txt"),
  choice("common", "", "no common folder"),
  choice("repo", "", "not in a Git repository"),
  choice("full", "/tmp/a.txt"),
];

describe("shorten", () => {
  it("keeps short text", () => {
    assert.equal(shorten("src/a.go", 20), "src/a.go");
    assert.equal(shorten("12345", 5), "12345");
  });
  it("cuts the middle", () => {
    assert.equal(shorten("abcdefghij", 7), "abc…hij");
    assert.equal(shorten("abcdefghij", 6), "abc…ij");
    assert.equal([...shorten("/home/rina/shop-api/src/main/java/Checkout.java", 30)].length, 30);
  });
  it("counts characters, not UTF-16 units", () => {
    assert.equal(shorten("ééééééééé", 5), "éé…éé");
  });
});

describe("defaultChoice", () => {
  it("is the file name", () => {
    assert.equal(defaultChoice(all)?.kind, "name");
  });
  it("falls back to the first enabled choice", () => {
    assert.equal(defaultChoice([choice("name", "", "?"), choice("full", "/x")])?.kind, "full");
    assert.equal(defaultChoice([]), undefined);
  });
});

describe("moveTo", () => {
  it("skips disabled rows and wraps", () => {
    assert.equal(moveTo(all, 0, "ArrowDown"), 3);
    assert.equal(moveTo(all, 3, "ArrowDown"), 0);
    assert.equal(moveTo(all, 0, "ArrowUp"), 3);
    assert.equal(moveTo(all, 3, "ArrowUp"), 0);
  });
  it("starts at the top without a current row", () => {
    assert.equal(moveTo(all, -1, "ArrowDown"), 0);
    assert.equal(moveTo(all, -1, "ArrowUp"), 3);
  });
  it("Home and End go to the first and last enabled rows", () => {
    const tail: CopyChoice[] = [choice("name", "a"), choice("common", "b"), choice("full", "", "missing")];
    assert.equal(moveTo(tail, 0, "End"), 1);
    assert.equal(moveTo(tail, 1, "Home"), 0);
  });
  it("is -1 with nothing enabled or for another key", () => {
    assert.equal(moveTo([choice("name", "", "?")], -1, "ArrowDown"), -1);
    assert.equal(moveTo(all, 0, "x"), -1);
  });
});

describe("digitRow", () => {
  it("picks rows by position", () => {
    assert.equal(digitRow(all, "1"), 0);
    assert.equal(digitRow(all, "4"), 3);
  });
  it("a disabled or missing row does nothing", () => {
    assert.equal(digitRow(all, "2"), -1);
    assert.equal(digitRow(all, "5"), -1);
    assert.equal(digitRow(all, "0"), -1);
    assert.equal(digitRow(all, "a"), -1);
  });
});
