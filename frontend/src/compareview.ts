// Compare window (mergediff compare): two Git revisions. The header holds
// both commits (A left, B right, the merge base between them for A...B) and
// the commit counts, each a link to a log window; below it the files that
// differ, in the Show window's list. Opening a file shows it at A (or the
// merge base) against B in a read-only diff window (Backend.OpenRevFile).

import type { FileChange, RevCompareInfo, RevCounts, RevSide } from "../bindings/github.com/hadi-susanto/mergediff/internal/session/history/models";
import { changeListWindow, type ChangeListBackend } from "./changelist.ts";
import { dateText } from "./commitpanel.ts";
import { countLinks, middleText, noteText, pathsText, sideChip } from "./compare-core.ts";
import { showError } from "./dialogs.ts";
import { el } from "./dom.ts";
import { statsText } from "./show-core.ts";
import { EXIT_ERROR, errorMessage, num } from "./util.ts";

/** What the compare window needs from the backend and the window. */
export interface CompareBackend extends ChangeListBackend {
  info(): Promise<RevCompareInfo>;
  /** Waits for the commit counts. */
  counts(): Promise<RevCounts>;
  changes(): Promise<FileChange[]>;
  /** Opens the log of a count: "ahead" (A..B) or "behind" (B..A). */
  openLog(which: string): Promise<void>;
  /** Resolves the names again and reads everything again (F5). */
  reload(): Promise<void>;
}

export interface CompareViewOptions {
  version: string;
  backend: CompareBackend;
}

const HINT =
  "Double-click or Enter to open the file diff · F7 / Shift+F7 next / previous file · click a count to open the log · F5 reload";

/** One revision's block: caption, chip and hash, subject, author and date. */
function sideBlock(caption: string, s: RevSide): HTMLElement {
  const block = el("div", "cmp-side");
  block.append(el("div", "cmp-caption", caption));
  const line = el("div", "cmp-rev");
  const chip = sideChip(s);
  if (chip) {
    const c = el("span", `ref ref-${chip.kind}`, chip.text);
    c.title = s.name;
    line.append(c);
  }
  const hash = el("span", "mono cmp-hash", s.short);
  hash.title = s.hash;
  line.append(hash);
  block.append(line);
  const subject = el("div", "cmp-subject", s.subject);
  subject.title = s.subject;
  block.append(subject);
  const date = el("span", "", dateText(s.date));
  date.title = s.date;
  const meta = el("div", "cmp-meta");
  meta.append(s.author, " · ", date);
  block.append(meta);
  return block;
}

/** Builds the compare window into the page (index.html's toolbar, panes and status bar). */
export function renderCompareView(o: CompareViewOptions): void {
  const b = o.backend;
  const { files, status } = changeListWindow({
    version: o.version,
    hint: HINT,
    noneText: "No differences",
    backend: b,
    extraKeys: {
      refresh: () => {
        b.reload()
          .then(load)
          .catch((err) => showError(`Could not reload: ${errorMessage(err)}`));
      },
    },
  });
  document.getElementById("toolbar")!.classList.add("toolbar-compare");
  const head = el("div", "cmp-head");
  const sides = el("div", "cmp-sides");
  // A live region: the counts arrive after the window opens.
  const counts = el("div", "cmp-counts");
  counts.setAttribute("role", "status");
  head.append(sides, counts);
  document.getElementById("toolbar-left")!.replaceChildren(head);

  let generation = 0; // what arrives for an older load is dropped

  const renderCounts = (info: RevCompareInfo): void => {
    counts.replaceChildren();
    for (const l of countLinks(info)) {
      const count = el("b", "", num(l.n));
      if (l.active) {
        const a = el("button", "cmp-link");
        a.type = "button";
        a.append(count, ` ${l.text} ▸`);
        a.title = `Open the log of ${l.which === "ahead" ? info.aheadRange : info.behindRange}`;
        a.addEventListener("click", () => {
          b.openLog(l.which).catch((err) =>
            showError(`Could not open the log: ${errorMessage(err)}`),
          );
        });
        counts.append(a);
      } else {
        const span = el("div", "cmp-count");
        span.append(count, ` ${l.text}`);
        counts.append(span);
      }
    }
    const extra = [pathsText(info), noteText(info)].filter((t) => t);
    if (extra.length)
      counts.append(el("div", "cmp-note", "· " + extra.join(" · ")));
  };

  const renderHeader = (info: RevCompareInfo): void => {
    const middle = el("div", "cmp-middle");
    const m = middleText(info);
    if (m) {
      middle.append(el("div", "", "merge-base"));
      const base = el("div", "mono", m.base);
      base.title = info.base?.hash ?? "";
      middle.append(base);
      if (m.multiple) {
        const multi = el("div", "cmp-multiple", m.multiple);
        middle.append(multi);
      }
    }
    middle.append(el("div", "cmp-arrow", "→"));
    sides.replaceChildren(
      sideBlock("LEFT · A", info.a),
      middle,
      sideBlock("RIGHT · B", info.b),
    );
    renderCounts(info);
  };

  const load = async (): Promise<void> => {
    const mine = ++generation;
    let info: RevCompareInfo;
    let changes: FileChange[];
    try {
      [info, changes] = await Promise.all([b.info(), b.changes()]);
    } catch (err) {
      if (mine === generation)
        showError(`Could not compare: ${errorMessage(err)}`);
      return;
    }
    if (mine !== generation) return;
    renderHeader(info);
    files.setChanges(changes);
    status.setRight(statsText(files.rows() ?? []));
    if (!info.counts.known) {
      b.counts()
        .then((c) => {
          if (mine === generation) renderCounts({ ...info, counts: c });
        })
        .catch((err) => {
          if (mine === generation)
            showError(`Could not count the commits: ${errorMessage(err)}`);
        });
    }
  };

  load()
    .then(() => files.list.focus())
    .catch((err) => showError(`Could not compare: ${errorMessage(err)}`, () => b.quit(EXIT_ERROR)));
}
