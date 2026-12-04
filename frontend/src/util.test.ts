import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { baseName, errorMessage, plural } from "./util.ts";

describe("util", () => {
  it("baseName takes either separator", () => {
    assert.equal(baseName("a/b/c.txt"), "c.txt");
    assert.equal(baseName("C:\\x\\y.go"), "y.go");
    assert.equal(baseName("plain"), "plain");
    assert.equal(baseName("dir/"), "dir/");
  });
  it("plural", () => {
    assert.equal(plural(1, "file"), "1 file");
    assert.equal(plural(0, "file"), "0 files");
    assert.equal(plural(3, "conflict"), "3 conflicts");
  });
  it("errorMessage", () => {
    assert.equal(errorMessage(new Error("boom")), "boom");
    assert.equal(errorMessage("text"), "text");
  });
});
