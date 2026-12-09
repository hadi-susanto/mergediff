import { defaultKeymap, historyKeymap } from "@codemirror/commands";
import { closeSearchPanel, findNext, findPrevious, gotoLine, openSearchPanel, search } from "@codemirror/search";
import { Compartment, EditorState, Prec, type Extension } from "@codemirror/state";
import { EditorView, keymap, lineNumbers, type Command, type KeyBinding } from "@codemirror/view";
import { loadLanguage, syntaxColours } from "./languages.ts";
import { editableHistory } from "./docload.ts";
import { newestWins } from "./util.ts";

/** A titled editor pane. */
export interface Pane {
  root: HTMLElement;
  view: EditorView;
  /** The header's title text (the file name or a label). */
  title: HTMLElement;
  /** Right after the title, for its controls (the copy-path control). */
  afterTitle: HTMLElement;
  /** The header's right end, for buttons (Save, Load in a diff). */
  actions: HTMLElement;
}

/** Holds each editor's language; filled in once the parser has loaded. */
const languageSlot = new Compartment();

/** Extensions every pane shares. */
function common(): Extension[] {
  return [
    lineNumbers(),
    lfOnly,
    syntaxColours,
    languageSlot.of([]),
    search({ top: false }),
    closeSearchKey,
    trackFocus,
  ];
}

/** The pane whose editor last had focus, the target of the search shortcuts. */
let lastFocused: EditorView | null = null;

// A click marks a pane as the target too, before focus moves to it.
const trackFocus = [
  EditorView.updateListener.of((u) => {
    if (u.focusChanged && u.view.hasFocus) lastFocused = u.view;
  }),
  EditorView.domEventHandlers({
    mousedown: (_e, view) => {
      lastFocused = view;
      return false;
    },
  }),
];

// Esc in the search panel closes it. Only this binding is taken from
// searchKeymap: the other search keys are window-wide (keys.ts) and follow
// each OS.
const closeSearchKey = keymap.of([{ key: "Escape", run: closeSearchPanel, scope: "editor search-panel" }]);

/**
 * The pane the search shortcuts act on: the last one focused or clicked,
 * else the one holding focus (e.g. in its search panel), else fallback.
 */
export function targetView(views: readonly EditorView[], fallback: EditorView): EditorView {
  if (lastFocused && views.includes(lastFocused)) return lastFocused;
  const active = document.activeElement;
  return views.find((v) => v.dom.contains(active)) ?? fallback;
}

/** The search shortcuts' actions for a window's panes. */
export interface SearchActions {
  find(): void;
  replace(): void;
  findNext(): void;
  findPrevious(): void;
  goToLine(): void;
}

/**
 * Search actions acting on the focused pane of views (the last focused one
 * when focus is elsewhere, e.g. on the toolbar), or on fallback before any
 * pane had focus. Replace focuses the replace field; read-only panes have
 * none (the search panel leaves it out), so there it is find.
 */
export function searchActions(views: readonly EditorView[], fallback: EditorView): SearchActions {
  const target = () => targetView(views, fallback);
  return {
    find: () => void openSearchPanel(target()),
    replace: () => {
      const view = target();
      openSearchPanel(view);
      const field = view.dom.querySelector<HTMLInputElement>(".cm-search input[name=replace]");
      if (field) {
        field.focus();
        field.select();
      }
    },
    findNext: () => void findNext(target()),
    findPrevious: () => void findPrevious(target()),
    goToLine: () => void gotoLine(target()),
  };
}

/** Loads a language; a load overtaken by a later pick resolves to null. */
const loadNewestLanguage = newestWins(async (id: string): Promise<Extension | null> => {
  try {
    return await loadLanguage(id);
  } catch (err) {
    console.error(`loading language ${id} failed`, err);
    return null;
  }
});

/**
 * Loads the language for id and applies it to every view. "", unknown ids
 * and load failures make the panes plain text (also switching back from a
 * language set before). When another language is asked for before this one
 * has loaded, the later one wins whichever loads first.
 */
export async function setLanguage(views: readonly EditorView[], id: string): Promise<void> {
  const loaded = await loadNewestLanguage(id);
  if (!loaded) return;
  for (const view of views) view.dispatch({ effects: languageSlot.reconfigure(loaded.value ?? []) });
}

// Only "\n" separates lines. CodeMirror would otherwise also split on a lone
// "\r", and saving would turn it into "\n".
const lfOnly = EditorState.lineSeparator.of("\n");

// Pasted or dropped CRLF text becomes LF like the rest of the document;
// lfOnly would otherwise keep each "\r" as a character.
const crlfPaste = EditorView.clipboardInputFilter.of((text) => text.replace(/\r\n/g, "\n"));

function paneShell(title: string, tooltip: string) {
  const root = document.createElement("section");
  root.className = "pane";

  const header = document.createElement("div");
  header.className = "pane-header";
  const titleEl = document.createElement("span");
  titleEl.className = "pane-title";
  titleEl.textContent = title;
  titleEl.title = tooltip;
  const afterTitle = document.createElement("span");
  afterTitle.className = "pane-after-title";
  const actions = document.createElement("span");
  actions.className = "pane-actions";
  header.append(titleEl, afterTitle, actions);
  root.appendChild(header);

  const host = document.createElement("div");
  host.className = "pane-editor";
  root.appendChild(host);
  return { root, host, title: titleEl, afterTitle, actions };
}

/**
 * Creates a read-only pane with a header and line numbers. The text is shown
 * as-is; selection and copying still work.
 */
export function createReadOnlyPane(title: string, tooltip: string, text: string, extensions: Extension[]): Pane {
  const { root, host, title: titleEl, afterTitle, actions } = paneShell(title, tooltip);
  const view = new EditorView({
    parent: host,
    state: EditorState.create({
      doc: text,
      extensions: [
        ...common(),
        EditorState.readOnly.of(true),
        EditorView.editable.of(false),
        // Not editable, so not focusable by default: Tab and a click still
        // reach it, to select, copy and search with the keyboard (arrows,
        // Ctrl+A; the editing commands do nothing in a read-only state).
        EditorView.contentAttributes.of({ tabindex: "0", "aria-readonly": "true" }),
        keymap.of(defaultKeymap),
        ...extensions,
      ],
    }),
  });
  return { root, view, title: titleEl, afterTitle, actions };
}

/**
 * Undo/redo bindings that run exactly once per keystroke.
 *
 * WebKitGTK delivers Ctrl+Z twice: as a keydown, which CodeMirror's keymap
 * handles, and as a native "historyUndo" beforeinput event, which history()
 * also handles (it needs to, for menu-driven undo). So one keystroke undid
 * two steps. When a history key binding has just run, the matching
 * beforeinput event is dropped; a beforeinput on its own still works.
 */
function singleUndo(): Extension {
  let lastKeyRun = 0;
  const mark =
    (run: Command): Command =>
    (view) => {
      lastKeyRun = Date.now();
      return run(view);
    };
  const bindings: KeyBinding[] = historyKeymap.map((b) => (b.run ? { ...b, run: mark(b.run) } : b));
  const dropDuplicate = EditorView.domEventHandlers({
    beforeinput(e) {
      if ((e.inputType === "historyUndo" || e.inputType === "historyRedo") && Date.now() - lastKeyRun < 500) {
        e.preventDefault();
        return true;
      }
      return false;
    },
  });
  return [keymap.of(bindings), Prec.highest(dropDuplicate)];
}

/** Creates an editable pane with undo history (merge Result, diff panes). */
export function createEditablePane(title: string, tooltip: string, text: string, extensions: Extension[]): Pane {
  const { root, host, title: titleEl, afterTitle, actions } = paneShell(title, tooltip);
  root.classList.add("pane-editable");
  const view = new EditorView({
    parent: host,
    state: EditorState.create({
      doc: text,
      extensions: [...common(), editableHistory(), singleUndo(), keymap.of(defaultKeymap), crlfPaste, ...extensions],
    }),
  });
  return { root, view, title: titleEl, afterTitle, actions };
}
