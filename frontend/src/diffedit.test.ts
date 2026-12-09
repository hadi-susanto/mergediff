import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { history, undo } from "@codemirror/commands";
import { EditorState } from "@codemirror/state";
import {
  asksOnClose,
  CODE_NOT_SAVEABLE,
  editable,
  errorCode,
  exclusive,
  hasLoad,
  hasSave,
  Modified,
  saveEnabled,
  saveErrorDisplay,
  unsavedEntriesText,
  saveWithOverwrite,
  changeReporter,
  CODE_CHANGED_ON_DISK,
} from "./diffedit.ts";
import { errorMessage } from "./util.ts";

describe("pane buttons per window kind", () => {
  it("files: editable, Save while modified, asks on close", () => {
    assert.ok(editable("files") && hasLoad("files") && hasSave("files") && asksOnClose("files"));
    assert.equal(saveEnabled("files", false), false);
    assert.equal(saveEnabled("files", true), true);
  });
  it("scratch: editable, Save always enabled (refused by the backend), never asks", () => {
    assert.ok(editable("scratch") && hasLoad("scratch") && hasSave("scratch"));
    assert.equal(saveEnabled("scratch", false), true);
    assert.equal(asksOnClose("scratch"), false);
  });
  it("Show changes: read-only, no Save", () => {
    assert.ok(!editable("readonly") && !hasLoad("readonly") && !hasSave("readonly") && !asksOnClose("readonly"));
  });
});

describe("Modified", () => {
  const editor = (doc: string) => {
    let state = EditorState.create({ doc, extensions: [history()] });
    const m = new Modified(state.doc);
    const type = (insert: string) => {
      state = state.update({ changes: { from: state.doc.length, insert }, userEvent: "input.type" }).state;
      return m.update(state.doc);
    };
    const undoOnce = () => {
      undo({ state, dispatch: (tr) => (state = tr.state) });
      return m.update(state.doc);
    };
    const retype = (text: string) => {
      state = state.update({ changes: { from: 0, to: state.doc.length, insert: text } }).state;
      return m.update(state.doc);
    };
    return { m, type, undoOnce, retype, doc: () => state.doc };
  };

  it("an edit makes the pane modified, undoing it clean again", () => {
    const e = editor("one\n");
    assert.equal(e.m.modified, false);
    assert.equal(e.type("two"), true, "state changed");
    assert.equal(e.m.modified, true);
    assert.equal(e.type("three"), false, "still modified: no change to report");
    e.undoOnce();
    e.undoOnce();
    assert.equal(e.m.modified, false);
  });

  it("retyping the saved text by hand is clean", () => {
    const e = editor("same\n");
    e.retype("other\n");
    assert.equal(e.m.modified, true);
    e.retype("same\n");
    assert.equal(e.m.modified, false);
  });

  it("saving makes the current text the reference", () => {
    const e = editor("a\n");
    e.type("b");
    e.m.markSaved(e.doc());
    assert.equal(e.m.modified, false);
    e.undoOnce();
    assert.equal(e.m.modified, true, "undoing past a save is an edit again");
  });
});

/** A rejected bound call as @wailsio/runtime builds it. */
function callError(message: string, cause?: unknown): Error {
  const err = new Error(message);
  err.name = "RuntimeError";
  if (cause !== undefined) (err as Error & { cause: unknown }).cause = cause;
  return err;
}

describe("save errors", () => {
  it("read the code and the bare message", () => {
    const err = callError("saving scratch text is not supported yet", { code: CODE_NOT_SAVEABLE });
    assert.equal(errorCode(err), CODE_NOT_SAVEABLE);
    assert.equal(errorMessage(err), "saving scratch text is not supported yet");
    assert.equal(errorCode(callError("boom", {})), undefined);
    assert.equal(errorCode(callError("boom")), undefined);
    assert.equal(errorCode("boom"), undefined);
    assert.equal(errorCode(null), undefined);
  });

  it("a refusal goes to the status bar, and a dialog only on a click", () => {
    const err = callError("saving scratch text is not supported yet", { code: CODE_NOT_SAVEABLE });
    assert.deepEqual(saveErrorDisplay("Left pane", err, "click"), {
      status: "Left pane: saving scratch text is not supported yet",
      dialog: true,
    });
    assert.deepEqual(saveErrorDisplay("Left pane", err, "key"), {
      status: "Left pane: saving scratch text is not supported yet",
      dialog: false,
    });
  });

  it("any other failure gets both, from a key too", () => {
    const err = callError("write /x/a.txt: permission denied", {});
    for (const trigger of ["click", "key"] as const) {
      assert.deepEqual(saveErrorDisplay("Right pane", err, trigger), {
        status: "Right pane: could not save: write /x/a.txt: permission denied",
        dialog: true,
      });
    }
  });
});

describe("unsavedEntriesText", () => {
  it("names one file, or lists several", () => {
    assert.equal(unsavedEntriesText(["a/b.txt"]), "a/b.txt has unsaved edits.\n\nClose anyway and discard them?");
    assert.equal(
      unsavedEntriesText(["a.txt", "b.txt"]),
      "2 files have unsaved edits:\na.txt\nb.txt\n\nClose anyway and discard all of them?",
    );
  });
});

describe("exclusive", () => {
  it("runs one call per key at a time", async () => {
    let release!: () => void;
    const gate = new Promise<void>((r) => (release = r));
    const calls: number[] = [];
    const save = exclusive(async (i: number) => {
      calls.push(i);
      await gate;
      return true;
    }, false);
    const first = save(0);
    assert.equal(await save(0), false); // busy: not run
    const other = save(1); // another pane runs
    release();
    assert.equal(await first, true);
    assert.equal(await other, true);
    assert.deepEqual(calls, [0, 1]);
    assert.equal(await save(0), true); // free again
  });
  it("frees the key when the call fails", async () => {
    const f = exclusive(async () => {
      throw new Error("x");
    }, "busy");
    await assert.rejects(f(0));
    await assert.rejects(f(0));
  });
});

describe("saveWithOverwrite", () => {
  const changed = () => Object.assign(new Error("changed"), { cause: { code: CODE_CHANGED_ON_DISK } });

  it("saves once when the backend accepts", async () => {
    const calls: boolean[] = [];
    const ok = await saveWithOverwrite(
      async (force) => void calls.push(force),
      async () => assert.fail("asked"),
    );
    assert.equal(ok, true);
    assert.deepEqual(calls, [false]);
  });

  it("asks on changedOnDisk and saves with force on yes", async () => {
    const calls: boolean[] = [];
    const ok = await saveWithOverwrite(
      async (force) => {
        calls.push(force);
        if (!force) throw changed();
      },
      async () => true,
    );
    assert.equal(ok, true);
    assert.deepEqual(calls, [false, true]);
  });

  it("keeps the file on no", async () => {
    const calls: boolean[] = [];
    const ok = await saveWithOverwrite(
      async (force) => {
        calls.push(force);
        throw changed();
      },
      async () => false,
    );
    assert.equal(ok, false);
    assert.deepEqual(calls, [false]);
  });

  it("rejects other failures without asking", async () => {
    await assert.rejects(
      saveWithOverwrite(
        async () => {
          throw new Error("disk full");
        },
        async () => assert.fail("asked"),
      ),
      /disk full/,
    );
  });
});

describe("changeReporter", () => {
  it("reports only changes, starting from false", () => {
    const got: boolean[] = [];
    const report = changeReporter((v) => got.push(v));
    for (const v of [false, true, true, false, false, true]) report(v);
    assert.deepEqual(got, [true, false, true]);
  });

  it("does nothing without a report function", () => {
    changeReporter()(true);
  });
});
