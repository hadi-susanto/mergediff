// A small floating notice under an element ("Copied: main.go"), closed by
// its timer. One at a time: a new notice replaces the previous one. It is
// a role="status" element, so screen readers (and the AT-SPI e2e tests)
// see its text.

export interface NoticeOptions {
  /**
   * Close at once on the next key, mouse press or edit anywhere except on
   * the anchor itself (pressing the anchor again is the notice's answer).
   */
  closeOnInput?: boolean;
  /** Called once when the notice goes away (timer, input or a new notice). */
  onClose?: () => void;
}

/** Keys that only modify the next one: pressing them does not close the notice. */
const MODIFIERS = new Set(["Shift", "Control", "Alt", "Meta", "AltGraph"]);

let current: { el: HTMLElement; timer: number; done: () => void } | null = null;

/** Removes the notice on screen, if any. */
export function hideNotice(): void {
  if (!current) return;
  const { el, timer, done } = current;
  current = null;
  clearTimeout(timer);
  el.remove();
  done();
}

/** Shows text under anchor for ms milliseconds. */
export function showNotice(anchor: HTMLElement, text: string, ms: number, o: NoticeOptions = {}): void {
  hideNotice();
  const el = document.createElement("div");
  el.className = "notice";
  el.setAttribute("role", "status");
  el.textContent = text;
  document.body.appendChild(el);
  // Under the anchor, its arrow at the anchor's middle, kept inside the window.
  const a = anchor.getBoundingClientRect();
  const left = Math.max(8, Math.min(a.left + a.width / 2 - 18, window.innerWidth - el.offsetWidth - 8));
  el.style.left = `${left}px`;
  el.style.top = `${a.bottom + 7}px`;
  el.style.setProperty("--arrow-x", `${a.left + a.width / 2 - left}px`);

  const input = (e: Event) => {
    if (e.target instanceof Node && anchor.contains(e.target)) return;
    // A modifier alone is the start of a combination (Shift of Shift+F7).
    if (e instanceof KeyboardEvent && MODIFIERS.has(e.key)) return;
    if (current?.el === el) hideNotice();
  };
  const kinds = ["keydown", "mousedown", "input"] as const;
  if (o.closeOnInput) {
    // After the event that showed the notice has finished.
    setTimeout(() => {
      if (current?.el === el) for (const k of kinds) window.addEventListener(k, input, true);
    });
  }
  const done = () => {
    for (const k of kinds) window.removeEventListener(k, input, true);
    o.onClose?.();
  };
  current = { el, timer: window.setTimeout(hideNotice, ms), done };
}
