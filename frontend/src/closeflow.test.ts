import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { CloseFlow, type CloseFlowDeps } from "./closeflow.ts";

/** A deferred promise: resolve it from the test. */
function deferred<T>(): { promise: Promise<T>; resolve: (v: T) => void } {
  let resolve!: (v: T) => void;
  const promise = new Promise<T>((r) => (resolve = r));
  return { promise, resolve };
}

function flow(over: Partial<CloseFlowDeps> = {}): { flow: CloseFlow; quits: number[] } {
  const quits: number[] = [];
  const deps: CloseFlowDeps = {
    save: async () => ({ saved: true, left: 0 }),
    saving: () => false,
    edited: () => false,
    confirmDiscard: async () => true,
    quit: async (code) => {
      quits.push(code);
      return true;
    },
    ...over,
  };
  return { flow: new CloseFlow(deps), quits };
}

describe("CloseFlow", () => {
  it("saves and closes with 0, or 1 with conflicts left", async () => {
    const a = flow();
    await a.flow.saveAndClose();
    assert.deepEqual(a.quits, [0]);
    const b = flow({ save: async () => ({ saved: true, left: 2 }) });
    await b.flow.saveAndClose();
    assert.deepEqual(b.quits, [1]);
  });

  it("does not close when the save did not happen", async () => {
    const f = flow({ save: async () => ({ saved: false, left: 0 }) });
    await f.flow.saveAndClose();
    assert.deepEqual(f.quits, []);
    assert.equal(f.flow.isClosing, false);
  });

  it("ignores Cancel after a Save closed the window", async () => {
    const f = flow({ edited: () => true });
    await f.flow.saveAndClose();
    await f.flow.cancel();
    assert.deepEqual(f.quits, [0]);
  });

  it("ignores Cancel while a Save is in progress", async () => {
    const save = deferred<{ saved: boolean; left: number }>();
    const f = flow({ save: () => save.promise });
    const saving = f.flow.saveAndClose();
    await f.flow.cancel();
    save.resolve({ saved: true, left: 0 });
    await saving;
    assert.deepEqual(f.quits, [0]);
  });

  it("ignores Cancel while a save started elsewhere runs", async () => {
    const f = flow({ saving: () => true });
    await f.flow.cancel();
    assert.deepEqual(f.quits, []);
  });

  it("asks before discarding edits, and stays when told to", async () => {
    let asked = 0;
    const f = flow({ edited: () => true, confirmDiscard: async () => (asked++, false) });
    await f.flow.cancel();
    assert.equal(asked, 1);
    assert.deepEqual(f.quits, []);
  });

  it("opens the way again when the backend refuses to quit", async () => {
    let ok = false;
    const quits: number[] = [];
    const f = flow({ quit: async (code) => (quits.push(code), ok) });
    await f.flow.saveAndClose();
    assert.equal(f.flow.isClosing, false);
    ok = true;
    await f.flow.saveAndClose();
    assert.deepEqual(quits, [0, 0]);
    assert.equal(f.flow.isClosing, true);
  });

  it("runs one Save at a time", async () => {
    const save = deferred<{ saved: boolean; left: number }>();
    let saves = 0;
    const f = flow({ save: () => (saves++, save.promise) });
    const first = f.flow.saveAndClose();
    await f.flow.saveAndClose();
    save.resolve({ saved: true, left: 0 });
    await first;
    assert.equal(saves, 1);
  });
});
