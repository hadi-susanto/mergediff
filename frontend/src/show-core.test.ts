import assert from "node:assert/strict";
import { describe, it } from "node:test";
import type { FileChange, ParentView } from "../bindings/github.com/hadi-susanto/mergediff/internal/session/history/models";
import {
  blockedReason,
  bodyPreview,
  dateText,
  emptyText,
  linesCell,
  ListedFiles,
  messageBody,
  parentLabel,
  refLabel,
  rowTooltip,
  showRows,
  statsText,
  SHOW_CHIPS,
  showGroupKey,
  type ShowRow,
} from "./show-core.ts";
import { applyListFilter, type ListFilter } from "./filelist-core.ts";

const showItems = (rows: readonly ShowRow[], f: ListFilter) => applyListFilter(rows, SHOW_CHIPS, f, showGroupKey);
import { groupTags } from "./statuscols.ts";

function change(
  path: string,
  status: string,
  more: Partial<FileChange> = {},
): FileChange {
  return {
    path,
    oldPath: "",
    status,
    score: 0,
    oldMode: "100644",
    mode: "100644",
    added: 1,
    deleted: 0,
    modeOnly: false,
    blocked: "",
    ...more,
  } as FileChange;
}

const filter = (more: Partial<ListFilter> = {}): ListFilter => ({
  text: "",
  chip: "all",
  grouped: false,
  collapsed: new Set(),
  ...more,
});

describe("blockedReason", () => {
  it("is null for a file that can be opened", () => {
    assert.equal(blockedReason(showRows([change("a", "modified")])[0]), null);
  });
  it("is the backend's reason", () => {
    assert.equal(
      blockedReason(showRows([change("a", "added", { blocked: "binary" })])[0]),
      "binary",
    );
  });
});

describe("linesCell", () => {
  it("counts lines", () => {
    assert.deepEqual(
      linesCell(change("a", "modified", { added: 48, deleted: 12 })),
      { added: 48, deleted: 12 },
    );
    assert.deepEqual(
      linesCell(change("a", "modified", { added: 3, deleted: 0 })),
      { added: 3, deleted: undefined },
    );
    assert.deepEqual(
      linesCell(change("a", "modified", { added: 0, deleted: 2 })),
      { added: undefined, deleted: 2 },
    );
    assert.deepEqual(linesCell(change("a", "added", { added: 63 })), {
      added: 63,
    });
    assert.deepEqual(
      linesCell(change("a", "deleted", { added: 0, deleted: 212 })),
      { deleted: 212 },
    );
  });
  it("labels files that have no lines", () => {
    assert.deepEqual(
      linesCell(
        change("a", "modified", { added: -1, deleted: -1, blocked: "binary" }),
      ),
      { label: "binary" },
    );
    assert.deepEqual(linesCell(change("a", "added", { blocked: "symlink" })), {
      label: "symlink",
    });
    assert.deepEqual(
      linesCell(change("a", "added", { blocked: "submodule" })),
      { label: "submodule" },
    );
    assert.deepEqual(
      linesCell(change("a", "modified", { added: -1, deleted: -1 })),
      { label: "binary" },
    );
  });
  it("tells a mode change from a type change", () => {
    const chmod = change("a", "modified", {
      added: 0,
      deleted: 0,
      modeOnly: true,
      mode: "100755",
    });
    assert.deepEqual(linesCell(chmod), { label: "mode 100644 → 100755" });
    const type = change("a", "modified", {
      added: 0,
      deleted: 0,
      modeOnly: true,
      mode: "120000",
    });
    assert.deepEqual(linesCell(type), { label: "type change" });
  });
  it("shows the lines of a file larger than 5 MB that is blocked", () => {
    assert.deepEqual(
      linesCell(
        change("a", "modified", {
          added: 5,
          deleted: 5,
          blocked: "larger than 5 MB",
        }),
      ),
      { added: 5, deleted: 5 },
    );
  });
});

describe("rowTooltip", () => {
  it("is the path, and for a rename both paths and the similarity", () => {
    assert.equal(rowTooltip(change("a/b", "modified")), "a/b");
    assert.equal(
      rowTooltip(change("n", "renamed", { oldPath: "o", score: 87 })),
      "n\n← o (87% similar)",
    );
  });
});

describe("showItems", () => {
  const rows = showRows([
    change("src/a.java", "modified"),
    change("src/b.java", "added"),
    change("c.txt", "renamed", { oldPath: "x.txt" }),
    change("d.txt", "deleted"),
  ]);
  it("counts every chip after the text filter", () => {
    const v = showItems(rows, filter({ text: "src" }));
    assert.deepEqual(
      [...v.chipCounts],
      [
        ["all", 2],
        ["modified", 1],
        ["added", 1],
        ["deleted", 0],
        ["renamed", 0],
      ],
    );
    assert.equal(v.items.length, 2);
  });
  it("keeps the rows of the active chip", () => {
    const v = showItems(rows, filter({ chip: "renamed" }));
    assert.deepEqual(
      v.items.map((i) => (i.kind === "row" ? i.row.path : "")),
      ["c.txt"],
    );
  });
  it("groups by directory with the statuses counted", () => {
    const v = showItems(rows, filter({ grouped: true }));
    const groups = v.items.filter((i) => i.kind === "group");
    assert.equal(groups.length, 2);
  });
});

describe("groupTags", () => {
  it("lists the statuses present, renamed after modified", () => {
    const tags = groupTags(
      new Map([
        ["added", 2],
        ["modified", 1],
        ["renamed", 1],
      ]),
      ["modified", "renamed", "added", "deleted"],
    );
    assert.deepEqual(tags, [
      { status: "modified", text: "1 modified" },
      { status: "renamed", text: "1 renamed" },
      { status: "added", text: "2 added" },
    ]);
  });
});

describe("statsText", () => {
  it("sums the lines and ignores binary files", () => {
    const rows = showRows([
      change("a", "modified", { added: 1200, deleted: 10 }),
      change("b", "added", { added: 5 }),
      change("c", "modified", { added: -1, deleted: -1 }),
    ]);
    assert.equal(statsText(rows), "3 files · +1,205 −10");
  });
  it("says one file, and no lines for none", () => {
    assert.equal(
      statsText(showRows([change("a", "added", { added: 1 })])),
      "1 file · +1 −0",
    );
    assert.equal(statsText([]), "0 files");
  });
});

describe("emptyText", () => {
  it("says why the list is empty", () => {
    assert.equal(emptyText(0, false), "No file changed");
    assert.equal(emptyText(0, true), "No file changed");
    assert.equal(emptyText(5, true), "No files match the filter");
  });
});

describe("header texts", () => {
  it("labels a parent with its first branch", () => {
    const p = {
      hash: "9f3e2a1x",
      short: "9f3e2a1",
      subject: "s",
      refs: [
        { name: "v1", kind: "tag" },
        { name: "main", kind: "branch" },
      ],
    };
    assert.equal(
      parentLabel(0, p as unknown as ParentView),
      "Parent 1 · 9f3e2a1 main",
    );
    assert.equal(
      parentLabel(1, { ...p, refs: null } as unknown as ParentView),
      "Parent 2 · 9f3e2a1",
    );
  });
  it("takes the body after the subject", () => {
    assert.equal(messageBody("Subject"), "");
    assert.equal(
      messageBody("Subject\n\nBody one\nBody two\n"),
      "Body one\nBody two",
    );
    assert.equal(messageBody("Subject\nbody right away"), "body right away");
  });
  it("collapses a long body to two lines", () => {
    assert.deepEqual(bodyPreview("a\nb"), { text: "a\nb", more: false });
    assert.deepEqual(bodyPreview("a\nb\nc"), { text: "a\nb", more: true });
    assert.deepEqual(bodyPreview("", 2), { text: "", more: false });
  });
  it("writes HEAD → branch for the branch HEAD points at", () => {
    assert.equal(refLabel({ name: "main", kind: "head" }), "HEAD → main");
    assert.equal(refLabel({ name: "HEAD", kind: "head" }), "HEAD");
    assert.equal(refLabel({ name: "v1", kind: "tag" }), "v1");
  });
});

describe("ListedFiles", () => {
  it("lists nobody's files until they arrive", () => {
    const l = new ListedFiles();
    const t = l.want("a", 0);
    assert.equal(l.listed, null);
    assert.equal(l.arrived(t), true);
    assert.deepEqual(l.listed, { hash: "a", parent: 0 });
  });
  it("drops the files of an older request: select, then open before the reply", () => {
    const l = new ListedFiles();
    const ta = l.want("a", 0);
    l.arrived(ta);
    const tb = l.want("b", 0); // the user moved to b
    assert.equal(l.listed, null); // opening now asks for nothing (not b with a's path)
    assert.equal(l.arrived(ta), false);
    assert.equal(l.arrived(tb), true);
    assert.deepEqual(l.listed, { hash: "b", parent: 0 });
  });
  it("a failed load leaves the list empty, not the previous commit's", () => {
    const l = new ListedFiles();
    l.arrived(l.want("a", 0));
    const tb = l.want("b", 0);
    assert.equal(l.current(tb), true); // the failure is shown
    assert.equal(l.listed, null);
  });
  it("a parent click asks again; an older parent's reply is dropped", () => {
    const l = new ListedFiles();
    const t0 = l.want("m", 0);
    const t1 = l.want("m", 1);
    assert.equal(l.arrived(t0), false);
    assert.equal(l.arrived(t1), true);
    assert.deepEqual(l.listed, { hash: "m", parent: 1 });
    assert.equal(l.wantedHash, "m");
  });
});

describe("dateText", () => {
  it("shows a date in the viewer's format, with its year", () => {
    const t = dateText("2026-12-09T10:30:00+07:00");
    assert.notEqual(t, "2026-12-09T10:30:00+07:00");
    assert.match(t, /2026/);
  });
  it("leaves text that is not a date as it is", () => {
    assert.equal(dateText("yesterday-ish"), "yesterday-ish");
  });
});
