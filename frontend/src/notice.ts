// A small floating notice under an element ("Copied: main.go"), closed by
// its timer. One at a time: a new notice replaces the previous one. It is
// a role="status" element, so screen readers (and the AT-SPI e2e tests)
// see its text.

let current: { el: HTMLElement; timer: number } | null = null;

/** Removes the notice on screen, if any. */
export function hideNotice(): void {
  if (!current) return;
  clearTimeout(current.timer);
  current.el.remove();
  current = null;
}

/** Shows text under anchor for ms milliseconds. */
export function showNotice(anchor: HTMLElement, text: string, ms: number): void {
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
  current = { el, timer: window.setTimeout(hideNotice, ms) };
}
