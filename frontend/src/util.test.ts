import assert from "node:assert/strict";
import { describe, it } from "node:test";
import {
  baseName,
  diffTitle,
  errorMessage,
  newestWins,
  openWindowsText,
  pairName,
  plural,
  windowTitle,
} from "./util.ts";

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

describe("openWindowsText", () => {
  it("names the one open file", () => {
    assert.equal(openWindowsText(["a/b.txt"]), "a/b.txt is still open in another window.\n\nClose it with the list?");
  });
  it("lists several files", () => {
    assert.equal(
      openWindowsText(["a.txt", "b.txt"]),
      "2 files are still open in other windows:\na.txt\nb.txt\n\nClose them with the list?",
    );
  });
  it("lists at most 10, then how many more", () => {
    const paths = Array.from({ length: 12 }, (_, i) => `f${i}.txt`);
    const text = openWindowsText(paths);
    assert.match(text, /^12 files are still open/);
    assert.match(text, /\nf9\.txt\n… and 2 more\n\nClose them with the list\?$/);
    assert.ok(!text.includes("f10.txt"));
  });
});

describe("newestWins", () => {
  it("drops a slow load overtaken by a later pick", async () => {
    const gates = new Map<string, () => void>();
    const load = newestWins((id: string) => new Promise<string>((resolve) => gates.set(id, () => resolve(id))));
    const python = load("python"); // slow dynamic import
    const plain = load("plain");
    gates.get("plain")!();
    assert.deepEqual(await plain, { value: "plain" });
    gates.get("python")!();
    assert.equal(await python, null); // arrives last, but was asked first
  });
  it("keeps the only call", async () => {
    const load = newestWins(async (n: number) => n * 2);
    assert.deepEqual(await load(2), { value: 4 });
  });
});

// The same rule as Go's session.Title / PairName and gui.windowTitle
// (internal/session/title_test.go, internal/gui/options_test.go).
describe("window titles", () => {
  it("ends every title with the app name", () => {
    assert.equal(windowTitle("a.txt · Diff"), "a.txt · Diff — mergediff");
    assert.equal(windowTitle("Scratch"), "Scratch — mergediff");
  });
  it("names a pair once when both names are equal", () => {
    assert.equal(pairName("a.txt", "a.txt"), "a.txt");
    assert.equal(pairName("a.txt", "b.txt"), "a.txt ↔ b.txt");
  });
  it("titles a diff after Load with its kind", () => {
    assert.equal(diffTitle("main.go", "main.go"), "main.go · Diff");
    assert.equal(diffTitle("a.txt", "b.txt"), "a.txt ↔ b.txt · Diff");
  });
});
