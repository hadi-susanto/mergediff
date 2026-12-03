// When an editable diff compares its texts again (diffview.ts): 300 ms
// after the last edit, one comparison at a time. A slow comparison waits
// longer before the next, and a very slow one stops the automatic
// comparison for the window (F5 still compares). DOM-free with an
// injected clock; tested in recompare.test.ts.

/** Time and timers, injected so tests control them. */
export interface Clock {
  now(): number;
  setTimeout(fn: () => void, ms: number): unknown;
  clearTimeout(handle: unknown): void;
}

export const browserClock: Clock = {
  now: () => performance.now(),
  setTimeout: (fn, ms) => setTimeout(fn, ms),
  clearTimeout: (h) => clearTimeout(h as ReturnType<typeof setTimeout>),
};

/** Delay after the last edit before comparing (ms). */
export const DELAY = 300;
/** A comparison slower than this doubles its time as the next delay. */
export const SLOW = 250;
/** A comparison slower than this stops automatic comparing. */
export const TOO_SLOW = 1000;

export class Recompare {
  private timer: unknown = null;
  private running = false;
  private pending = false; // edited during a comparison
  private asked = false; // F5 during a comparison: compare again right after it
  private delay = DELAY;
  private stopped = false;
  private readonly run: () => Promise<void>;
  private readonly clock: Clock;
  private readonly onStop: () => void;

  /**
   * run compares the texts and shows the result; its time decides the
   * next delay. onStop is told once when automatic comparing stops.
   * (No parameter properties: node --test only strips types.)
   */
  constructor(run: () => Promise<void>, clock: Clock = browserClock, onStop: () => void = () => {}) {
    this.run = run;
    this.clock = clock;
    this.onStop = onStop;
  }

  /** Automatic comparing stopped (a comparison took over TOO_SLOW). */
  get manual(): boolean {
    return this.stopped;
  }

  /** The current delay after an edit (ms). */
  get wait(): number {
    return this.delay;
  }

  /** The texts were edited: compare after the delay, unless manual. */
  edited(): void {
    if (this.stopped) return;
    if (this.timer !== null) this.clock.clearTimeout(this.timer);
    this.timer = this.clock.setTimeout(() => {
      this.timer = null;
      void this.start(false);
    }, this.delay);
  }

  /** Compare now (F5, Refresh), whether automatic or not. */
  async now(): Promise<void> {
    if (this.timer !== null) {
      this.clock.clearTimeout(this.timer);
      this.timer = null;
    }
    await this.start(true);
  }

  /** now: asked for (F5), so one asked for during a run is never dropped. */
  private async start(now: boolean): Promise<void> {
    if (this.running) {
      if (now) this.asked = true;
      else this.pending = true;
      return;
    }
    this.running = true;
    const t0 = this.clock.now();
    try {
      await this.run();
    } finally {
      this.running = false;
    }
    const took = this.clock.now() - t0;
    if (took > TOO_SLOW && !this.stopped) {
      this.stopped = true;
      this.pending = false;
      this.onStop();
    } else if (!this.stopped) {
      this.delay = took > SLOW ? Math.max(DELAY, 2 * took) : DELAY;
    }
    if (this.asked) {
      // The text may have changed since this run started (its result was
      // then thrown away): compare again now, even in manual mode.
      this.asked = false;
      this.pending = false;
      await this.start(true);
    } else if (this.pending) {
      this.pending = false;
      if (!this.stopped) this.edited();
    }
  }
}
