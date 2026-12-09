import { Clipboard, Events, Window } from "@wailsio/runtime";
import type { NavRow } from "../bindings/github.com/hadi-susanto/mergediff/internal/gui/models";
import * as Backend from "../bindings/github.com/hadi-susanto/mergediff/internal/gui/windows";
import { Mode, type Texts, type View } from "../bindings/github.com/hadi-susanto/mergediff/internal/session/models";
import { showError } from "./dialogs.ts";
import { renderDiffView, type DiffPaneSpec } from "./diffview.ts";
import { renderDirView } from "./dirview.ts";
import { takeLandLast, type FileEdgeBackend } from "./fileedge.ts";
import { renderMerge, type Rendered } from "./merge.ts";
import { renderResolveView } from "./resolveview.ts";
import { renderShowView } from "./showview.ts";
import { renderLogView } from "./logview.ts";
import { renderCompareView } from "./compareview.ts";
import type { CharPair, CharSpan, MergeChunk } from "./model.ts";
import { languageMenu } from "./langmenu.ts";
import { setLanguage } from "./panes.ts";
import { installTheme, themeFromURL } from "./theme.ts";
import "./styles.css";
import { baseName, errorMessage, EXIT_ERROR, EXIT_OK } from "./util.ts";

/**
 * Prefix of the event the backend emits when a window's close button is
 * used; the window's name follows (closeRequestedEvent, internal/gui/events.go).
 */
const CLOSE_REQUESTED = "mergediff:close-requested:";
/** Prefix of the event telling a directory window a file was saved (internal/gui/events.go). */
const ENTRY_SAVED = "mergediff:entry-saved:";

/** Prefix of the event telling a list window a file window switched files (internal/gui/events.go). */
const CHILD_SWITCHED = "mergediff:child-switched:";

/** Prefix of the event telling a Conflicts window to refresh (internal/gui/events.go). */
const CONFLICTS_CHANGED = "mergediff:conflicts-changed:";

/**
 * A diff pane for a file. An empty path is a file missing on that side
 * (opened from a directory comparison): empty text titled "(missing)".
 */
function paneSpec(path: string, text: string, label = ""): DiffPaneSpec {
  if (label) return { title: label, tooltip: path, text };
  return path ? { title: baseName(path), tooltip: path, text } : { title: "(missing)", tooltip: "", text: "" };
}

/**
 * Calls handler when the backend emits event + this window's name
 * (per-window events: every window receives every event), with the
 * event's data, if any.
 */
function onWindowEvent(event: string, handler: (data: unknown) => void): Promise<void> {
  return Window.Name().then((name) => {
    Events.On(event + name, (ev) => handler(Array.isArray(ev.data) ? ev.data[0] : ev.data));
  });
}

/**
 * Calls handler with the path a file window opened from this list switched
 * to. A failure is only logged: the list then does not follow the switch
 * (cosmetic; the switched window works).
 */
function onChildSwitched(handler: (path: string) => void): void {
  onWindowEvent(CHILD_SWITCHED, (data) => {
    if (typeof data === "string") handler(data);
  }).catch((err) => console.error("listening for switched files failed", err));
}

/**
 * Tells the backend whether this window has unsaved edits. A failure is
 * only logged: the window's own close flow asks about its edits anyway,
 * and a list's close asks when it cannot tell (mayCloseList).
 */
function reportDirty(dirty: boolean): void {
  Backend.SetDirty(dirty).catch((err) => console.error("reporting edits failed", err));
}

/**
 * Routes this window's close button to handler (the backend's close
 * guard). If that fails, the close button would close the window without
 * asking about unsaved edits: say so.
 */
function guardClose(handler: () => void): void {
  onWindowEvent(CLOSE_REQUESTED, () => {
    // Unacknowledged, the backend lets the next close through after 2 s.
    Backend.CloseRequestSeen().catch((err) => console.error("acknowledging close failed", err));
    handler();
  })
    .then(() => Backend.GuardClose(true))
    .catch((err) =>
      showError(
        `The window's close button may close it without asking about unsaved changes (${errorMessage(err)}).\n\nUse Cancel or Close instead.`,
      ),
    );
}

/** Closes this window with code; false (after saying why) when the backend refused. */
function quit(code: number): Promise<boolean> {
  return Backend.Quit(code).then(
    () => true,
    (err) => {
      showError(`Could not close the window: ${errorMessage(err)}`);
      return false;
    },
  );
}

/** The generated Chunk type uses enums; the frontend logic uses string unions. */
function chunksOf(text: Texts): MergeChunk[] {
  return (text.chunks ?? []) as unknown as MergeChunk[];
}

/**
 * Puts the language picker in the status bar and applies the detected
 * language. Returns what a loaded file calls with its detected language:
 * the picker follows it unless the user picked one by hand.
 */
function installLanguage(rendered: Rendered, text: Texts, version: string): (id: string) => void {
  let byHand = false;
  const apply = (id: string) =>
    // Only logged: the panes stay plain text (cosmetic).
    setLanguage(rendered.views, id).catch((err) => console.error("loading the language failed", err));
  const picker = languageMenu(text.language, (id) => {
    byHand = true;
    apply(id);
  });
  const right = document.getElementById("status-right")!;
  eolText.textContent = text.eol;
  right.replaceChildren(picker.root, " · ", eolText, ` · UTF-8 · mergediff ${version}`);
  apply(text.language);
  return (id) => {
    if (byHand) return;
    picker.set(id);
    apply(id);
  };
}

/** The line endings in the status bar; a diff shows the focused pane's. */
const eolText = document.createElement("span");

/** The character differences of each pair, in one call (a pane's chunks). */
function charDiffs(pairs: CharPair[]): Promise<CharSpan[][]> {
  return Backend.CharDiffs(pairs).then((all) => (all ?? []).map((spans) => (spans ?? []) as unknown as CharSpan[]));
}

/** Sets the "theme" setting; it starts from the window URL (see internal/gui/options.go). */
const setTheme = installTheme(
  document.documentElement,
  window.matchMedia("(prefers-color-scheme: dark)"),
  themeFromURL(location.search),
);

/** A file window's way to the list's next / previous file (fileedge.ts). */
const edgeBackend: FileEdgeBackend = {
  adjacent: (dir) => Backend.AdjacentFile(dir),
  switchTo: (path) => Backend.SwitchFile(path),
};

/**
 * Calls handler on a per-window event; a failure is only logged: it fails
 * only with Window.Name, which guardClose reports.
 */
function listen(event: string, what: string, handler: (data: unknown) => void): void {
  onWindowEvent(event, handler).catch((err) => console.error(`listening for ${what} failed`, err));
}

/** What every list window's backend has (each spreads it and adds its own calls). */
const listBackendBase = {
  rowCopyChoices: (path: string) => Backend.RowCopyChoices(path).then((c) => c ?? []),
  copy: (text: string) => Clipboard.SetText(text),
  setNavOrder: (rows: NavRow[]) => Backend.SetNavOrder(rows),
  onChildSwitched,
  openChildren: () => Backend.OpenChildren().then((p) => p ?? []),
  guardClose,
  quit,
};

/** The status bar's left part. */
const setStatus = (text: string) => (document.getElementById("status-left")!.textContent = text);

/** A diff or scratch window; languageLoaded follows a loaded file's language. */
function renderDiffWindow(session: View, text: Texts, landLast: boolean, languageLoaded: (id: string) => void): Rendered {
  const scratch = session.mode === Mode.Scratch;
  const [leftPath = "", rightPath = ""] = session.paths ?? [];
  const left = scratch ? { title: "Left", tooltip: "", text: "" } : paneSpec(leftPath, text.left, text.leftLabel);
  const right = scratch ? { title: "Right", tooltip: "", text: "" } : paneSpec(rightPath, text.right, text.rightLabel);
  return renderDiffView({
    kind: scratch ? "scratch" : text.editable ? "files" : "readonly",
    left: { ...left, eol: text.leftEol || text.eol },
    right: { ...right, eol: text.rightEol || text.eol },
    chunks: chunksOf(text),
    compare: text.editable ? (l, r) => Backend.Compare(l, r).then((c) => (c ?? []) as unknown as MergeChunk[]) : undefined,
    charDiffs,
    saveSide: (side, content, force) => Backend.SaveSide(side, content, force),
    openFile: (side) => Backend.OpenFile(side),
    copyChoices: (side) => Backend.CopyChoices(side).then((c) => c ?? []),
    copy: (text) => Clipboard.SetText(text),
    languageLoaded,
    setTitle: (title) => {
      // The native title bar follows the window, not document.title.
      document.title = `mergediff — ${title}`;
      // Only logged: a stale title bar is cosmetic.
      Window.SetTitle(document.title).catch((err) => console.error("setting the title failed", err));
    },
    close: () => quit(EXIT_OK),
    guardClose,
    setDirty: reportDirty,
    status: setStatus,
    setEol: (eol) => (eolText.textContent = eol),
    edge: scratch ? undefined : edgeBackend,
    landLast,
  });
}

/** A merge window; null (after saying so) without its merge view. */
function renderMergeWindow(session: View, text: Texts, landLast: boolean): Rendered | null {
  const merge = session.merge;
  if (!merge) {
    showError("Nothing to merge", () => quit(EXIT_ERROR));
    return null;
  }
  return renderMerge(
    {
      paths: session.paths ?? [],
      base: merge.base,
      local: text.left,
      remote: text.right,
      chunks: chunksOf(text),
      initialResult: merge.initialResult,
      autoApplied: merge.autoApplied,
      localLabel: text.leftLabel,
      remoteLabel: text.rightLabel,
      editedOnDisk: merge.editedOnDisk,
      landLast,
    },
    {
      save: (result, force) => Backend.Save(result, force),
      quit,
      charDiffs,
      guardClose,
      setDirty: reportDirty,
      copyChoices: () => Backend.CopyChoices("result").then((c) => c ?? []),
      copy: (text) => Clipboard.SetText(text),
      edge: edgeBackend,
    },
  );
}

/** The list windows, by mode; the others show text panes. */
const listWindows: Partial<Record<Mode, (session: View, version: string) => void>> = {
  [Mode.DirDiff]: (session, version) => {
    const [left = "", right = ""] = session.paths ?? [];
    renderDirView({
      left,
      right,
      version,
      backend: {
        ...listBackendBase,
        entries: () => Backend.DirEntries().then((e) => e ?? []),
        progress: () => Backend.DirProgress(),
        stats: () => Backend.DirStats(),
        open: (path) => Backend.OpenEntry(path),
        recheck: () => Backend.DirRecheck().then((u) => u ?? []),
        unsavedEntries: () => Backend.UnsavedEntries().then((p) => p ?? []),
        onEntrySaved: (handler) => listen(ENTRY_SAVED, "saved files", handler),
      },
    });
  },
  [Mode.Resolve]: (session, version) =>
    renderResolveView({
      repo: session.paths?.[0] ?? "",
      version,
      backend: {
        ...listBackendBase,
        conflicts: () => Backend.Conflicts(),
        accept: (paths, side) => Backend.AcceptSide(paths, side),
        counts: (path) => Backend.MergeCounts(path),
        edited: (paths) => Backend.Edited(paths).then((p) => p ?? []),
        openMerge: (path) => Backend.OpenMerge(path),
        showChanges: (path) => Backend.ShowChanges(path),
        unsavedMerges: () => Backend.UnsavedMerges().then((p) => p ?? []),
        onChanged: (handler) => listen(CONFLICTS_CHANGED, "changes", handler),
      },
    }),
  [Mode.Show]: (_, version) =>
    renderShowView({
      version,
      backend: {
        ...listBackendBase,
        commit: () => Backend.ShowCommit(),
        changes: (parent) => Backend.CommitChanges(parent).then((c) => c ?? []),
        open: (parent, path) => Backend.OpenCommitFile(parent, path),
      },
    }),
  [Mode.Log]: (_, version) =>
    renderLogView({
      version,
      backend: {
        ...listBackendBase,
        info: () => Backend.LogInfo(),
        commits: (offset, n) => Backend.Commits(offset, n),
        count: () => Backend.LogCount(),
        commit: (hash) => Backend.LogCommit(hash),
        changes: (hash, parent) => Backend.LogChanges(hash, parent).then((c) => c ?? []),
        openFile: (hash, parent, path) => Backend.OpenLogFile(hash, parent, path),
        openCommit: (hash) => Backend.OpenLogShow(hash),
        rowCopyChoices: (hash, path) => Backend.LogRowCopyChoices(hash, path).then((c) => c ?? []),
        refresh: () => Backend.RefreshLog(),
      },
    }),
  [Mode.RevCompare]: (_, version) =>
    renderCompareView({
      version,
      backend: {
        ...listBackendBase,
        info: () => Backend.RevCompareInfo(),
        counts: () => Backend.RevCounts(),
        changes: () => Backend.RevChanges().then((c) => c ?? []),
        open: (path) => Backend.OpenRevFile(path),
        openLog: (which) => Backend.OpenRevLog(which),
        reload: () => Backend.ReloadRevCompare(),
      },
    }),
};

async function main(): Promise<void> {
  const landLast = takeLandLast();
  Backend.Settings()
    .then((settings) => setTheme(settings?.theme))
    // Only logged: the theme follows the window URL / system (cosmetic).
    .catch((err) => console.error("loading settings failed", err));
  let session: View;
  let version: string;
  try {
    [session, version] = await Promise.all([Backend.LoadSession(), Backend.Version()]);
  } catch (err) {
    showError(`Could not load the files: ${errorMessage(err)}`, () => quit(EXIT_ERROR));
    return;
  }
  document.title = `mergediff — ${session.title}`;
  const list = listWindows[session.mode];
  if (list) {
    list(session, version);
    return;
  }
  // Diff, scratch and merge windows show text panes.
  const text = session.text;
  if (!text) {
    showError(`Nothing to show for a ${session.mode} window`, () => quit(EXIT_ERROR));
    return;
  }
  let languageLoaded: (id: string) => void = () => {};
  const rendered =
    session.mode === Mode.Merge
      ? renderMergeWindow(session, text, landLast)
      : renderDiffWindow(session, text, landLast, (id) => languageLoaded(id));
  if (!rendered) return;
  setStatus(rendered.status);
  languageLoaded = installLanguage(rendered, text, version);
}

void main();
