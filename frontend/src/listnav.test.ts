import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { navRows } from "./listnav.ts";

describe("navRows", () => {
  it("lists the file rows in order, with whether each can be opened", () => {
    const items = [
      { kind: "group", dir: "src" },
      { kind: "row", row: { path: "src/a" } },
      { kind: "row", row: { path: "src/b.png" } },
    ];
    const blocked = (r: { path: string }) => (r.path.endsWith(".png") ? "binary" : null);
    assert.deepEqual(navRows(items, blocked), [
      { path: "src/a", openable: true },
      { path: "src/b.png", openable: false },
    ]);
  });
});
