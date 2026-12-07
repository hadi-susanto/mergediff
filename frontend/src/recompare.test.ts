import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { DELAY, Recompare, type Clock } from "./recompare.ts";

/** A clock whose time and timers move only when the test says. */
function fakeClock() {
  let t = 0;
  let seq = 0;
  const timers = new Map<number, { at: number; fn: () => void }>();
  const clock: Clock = {
    now: () => t,
    setTimeout: (fn, ms) => {
      timers.set(++seq, { at: t + ms, fn });
      return seq;
    },
    clearTimeout: (h) => void timers.delete(h as number),
  };
  /** Advances time, firing due timers in order. */
  const advance = async (ms: number) => {
    const end = t + ms;
    for (;;) {
      const due = [...timers.entries()].filter(([, x]) => x.at <= end).sort((a, b) => a[1].at - b[1].at)[0];
      if (!due) break;
      timers.delete(due[0]);
      t = due[1].at;
      due[1].fn();
      await flush();
    }
    t = end;
  };
  return { clock, advance, pending: () => timers.size, setTime: (v: number) => (t = v), now: () => t };
}

const flush = () => new Promise<void>((r) => setImmediate(r));

/** A comparison taking `took` ms of fake time, finished by the test. */
function runner(c: ReturnType<typeof fakeClock>, took = 10) {
  let calls = 0;
  let release: (() => void) | null = null;
  const run = () =>
    new Promise<void>((resolve) => {
      calls++;
      release = () => {
        c.setTime(c.now() + took);
        resolve();
      };
    });
  return {
    run,
    calls: () => calls,
    finish: async () => {
      release?.();
      release = null;
      await flush();
    },
    setTook: (ms: number) => (took = ms),
  };
}

describe("Recompare", () => {
  it("compares once, 300 ms after the last edit", async () => {
    const c = fakeClock();
    const r = runner(c);
    const rc = new Recompare(r.run, c.clock);
    rc.edited();
    await c.advance(200);
    rc.edited(); // typing on: the delay restarts
    await c.advance(200);
    assert.equal(r.calls(), 0);
    await c.advance(100);
    assert.equal(r.calls(), 1);
    await r.finish();
  });

  it("runs one comparison at a time; edits during one compare again after it", async () => {
    const c = fakeClock();
    const r = runner(c);
    const rc = new Recompare(r.run, c.clock);
    rc.edited();
    await c.advance(DELAY);
    assert.equal(r.calls(), 1);
    rc.edited();
    await c.advance(DELAY); // fires while the first is still running
    assert.equal(r.calls(), 1, "no second comparison in flight");
    await r.finish(); // it took 310 ms of fake time: the next waits 620 ms
    await c.advance(rc.wait);
    assert.equal(r.calls(), 2, "the edit made during it is compared after");
    await r.finish();
  });

  it("waits twice a slow comparison's time before the next", async () => {
    const c = fakeClock();
    const r = runner(c, 400);
    const rc = new Recompare(r.run, c.clock);
    await Promise.all([rc.now(), r.finish()]);
    assert.equal(rc.wait, 800);
    r.setTook(20);
    await Promise.all([rc.now(), r.finish()]);
    assert.equal(rc.wait, DELAY, "a fast one brings the delay back");
  });

  it("stops after a comparison over 1 s; F5 still compares", async () => {
    const c = fakeClock();
    const r = runner(c, 1200);
    let stops = 0;
    const rc = new Recompare(r.run, c.clock, () => stops++);
    await Promise.all([rc.now(), r.finish()]);
    assert.equal(rc.manual, true);
    assert.equal(stops, 1);
    rc.edited();
    await c.advance(5000);
    assert.equal(r.calls(), 1, "no automatic comparison any more");
    await Promise.all([rc.now(), r.finish()]);
    assert.equal(r.calls(), 2, "F5 compares");
    assert.equal(stops, 1, "told once");
  });

  it("manual mode: F5 during a comparison compares again after it", async () => {
    const c = fakeClock();
    const r = runner(c, 1200);
    const rc = new Recompare(r.run, c.clock);
    await Promise.all([rc.now(), r.finish()]);
    assert.equal(rc.manual, true);
    const first = rc.now(); // F5: running
    await flush();
    const second = rc.now(); // F5 again (the text changed): must not be lost
    await r.finish();
    await r.finish();
    await Promise.all([first, second]);
    assert.equal(r.calls(), 3);
  });

  it("F5 during an automatic comparison compares right after it", async () => {
    const c = fakeClock();
    const r = runner(c);
    const rc = new Recompare(r.run, c.clock);
    rc.edited();
    await c.advance(DELAY);
    assert.equal(r.calls(), 1);
    const f5 = rc.now();
    await r.finish();
    assert.equal(r.calls(), 2, "no delay: F5 asked for it now");
    await r.finish();
    await f5;
    await c.advance(DELAY * 3);
    assert.equal(r.calls(), 2);
  });

  it("F5 cancels a waiting automatic comparison", async () => {
    const c = fakeClock();
    const r = runner(c);
    const rc = new Recompare(r.run, c.clock);
    rc.edited();
    await Promise.all([rc.now(), r.finish()]);
    await c.advance(DELAY * 2);
    assert.equal(r.calls(), 1);
  });

  it("now() during a comparison resolves only after the comparison it asked for", async () => {
    const c = fakeClock();
    const r = runner(c);
    const rc = new Recompare(r.run, c.clock);
    const first = rc.now();
    let settled = false;
    const asked = rc.now().then(() => (settled = true)); // Load during a comparison
    await flush();
    await r.finish(); // the first run ends; the asked one starts
    assert.equal(r.calls(), 2);
    assert.equal(settled, false, "resolved before the loaded text was compared");
    await r.finish();
    await Promise.all([first, asked]);
    assert.equal(settled, true);
  });

  it("a failed comparison still runs the one asked for meanwhile", async () => {
    const c = fakeClock();
    let calls = 0;
    let fail = true;
    const rc = new Recompare(async () => {
      calls++;
      await flush();
      if (fail) {
        fail = false;
        throw new Error("compare failed");
      }
    }, c.clock);
    const first = rc.now();
    const asked = rc.now();
    await assert.rejects(first);
    await asked;
    assert.equal(calls, 2);
  });
});
