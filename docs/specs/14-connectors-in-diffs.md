# Feature 10 — Connectors in 2-way diffs

> **Status: DONE (2026-12-09).** Split from the combined connectors-and-titles spec on 2026-12-09 (the titles are `15-window-titles.md`). The mockups were approved 2026-12-09; D1, D2, D3 and D6 are confirmed. Both phases are done; see "As built".

Instructions for Claude Code. Read this file together with `CLAUDE.md` and `docs/architecture.md`; everything in them (working rules, error handling, tests, versioning) still applies. Where this file and they disagree, this file wins, and you update them to match as part of the work (Phase 2).

## Goal

The right pane's line-number gutter of every 2-way diff draws a filled band from each changed chunk on the left to its place on the right, as the merge window's strips do (`gutter.ts`), without a new column between the panes. An added chunk fans out from a single point on the left; a deleted chunk narrows to a point on the right; a changed chunk joins its two ranges. Today an added or deleted chunk shows only a thin line on the empty side, with nothing tying it to the lines on the other side.

## Design reference

`docs/mockups/mergediff-diff-connectors-{light,dark}.png` (approved 2026-12-09; rendered from the app's own `styles.css`). As with every mockup, a first visual reference, not a pixel target: this text wins where they differ.

- No strip between the panes: the two panes keep their equal widths and the pane border is the only divider. The connectors fill the right pane's line-number gutter, which is at least 44 px wide; the right pane's line numbers stay right-aligned and are drawn over the bands, so a changed chunk's numbers sit on its band.
- A band's left edge meets the right edge of the left pane's lines; its right edge ends where the right pane's line highlight begins.
- Three chunks: changed (blue, 2 → 3 lines, with character highlights), deleted (grey, 2 lines → a point between right lines 46 and 47), added (green, a point after left line 51 → 3 lines).
- The empty side keeps today's 2 px line where the lines would go; the band's point meets it.
- The window title in the mockup is today's; titles change in `15-window-titles.md`, independently of this spec.

## Before you start

1. **Use the Task tool to track progress.** At the start of each phase, break it into tasks; mark each task in progress when you start it and completed when it is done and verified.
2. **Branch:** `feature/connectors-in-diffs`, from an up-to-date `main`. The first commit adds this spec and the two mockups. Do not merge the branch yourself.
3. **Commits:** one small commit per step. The **last commit of each phase** is `gofmt`-clean with `make check` green; `make e2e` runs only when the maintainer says so (it opens windows).
4. **No new dependency.**
5. One phase at a time; stop at the end of each with a short summary.
6. This spec and `15-window-titles.md` are independent and may merge in either order. Both change `scripts/e2e` (this one adds a check, that one changes the title matches), and both touch the docs files: whichever merges second rebases and converts the other's e2e lines.

## Phase 1 — Connectors in 2-way diffs

**Where:** every window `diffview.ts` builds: a file diff (command line, `git difftool`), a directory-diff child, scratch mode, and the read-only diffs of Show, Log, Compare and Resolve ("changes"). The merge window is unchanged.

1. **A connector layer.** Generalise `gutter.ts` so the drawing works between any two panes, not only side ↔ Result: split the drawing (SVG layer, scroll / resize listeners, one redraw per animation frame, `connectorPath`, `isVisible`) from the merge-only parts (apply / ignore buttons, resolved fading, `Tracked`). Keep `ButtonStrip`'s behaviour exactly as it is (its e2e checks must pass unchanged). Proposed shape: a `ConnectorLayer` class that takes the two views, the element it draws into and a function returning the bands to draw, `{kind, left: Range, right: Range}[]`; `ButtonStrip` builds on it. The layer's width and top are read from the element it draws into (the merge strip's body, or the right pane's `.cm-gutters`, which grows with its line numbers: observe it), its coordinates are relative to that top, and it culls against the visible part given by the caller (the strip's height, or the right scroller's rectangle). Names are the implementer's call.
   **Check first (D6):** the gutter placement of step 4 depends on the SVG and the numbers stacking inside CodeMirror's sticky gutters as described there. Try it on a diff of `testdata/dev` files before building the rest; if it cannot be made to work in WebKitGTK, WebView2 and WKWebView, stop and report, with the strip-between-the-panes layout as the fallback.
2. **Bands from the diff chunks.** A DOM-free function (in `connectors.ts` or `highlight.ts`) turns the diff's chunks into bands: each non-unchanged chunk becomes one band whose kind is `added` (left range empty), `deleted` (right range empty) or `modified`. Pixel positions come from `lineTop` (`scrollsync.ts`), as in the merge strips; an empty range is a point at the top of the line after it (end of document: the bottom of the last line). Colours are the existing `.md-conn.md-added|md-modified|md-deleted` classes.
3. **When bands show.** Bands follow the shown comparison only: after an edit (`compared = false`) the layer draws nothing until the next comparison (D3), so a band never points at stale lines. A read-only diff always has its comparison.
4. **Layout: in the right pane's gutter.** `#panes` stays two `1fr` columns; no strip column and no spacer header cell are added, and each pane keeps its width. In the right pane only (`panes.ts` / `diffview.ts` mark it, e.g. a `pane-connected` class):
   - its line-number gutter is at least 44 px wide (`min-width` on `.cm-lineNumbers`), the numbers staying right-aligned next to the text;
   - an SVG is added as a child of the right editor's `.cm-gutters` element (`position: absolute; left: 0; top: 0; height: 100%; pointer-events: none; z-index: 0`) and draws the bands **under** the line numbers: `.pane-connected .cm-gutter` is `position: relative; z-index: 1`, so the numbers paint over the SVG. CodeMirror's `GutterView` only adds and removes its own `.cm-gutter` children, so the SVG survives. The gutters keep their opaque background and stay sticky, so text scrolled sideways never shows under them (a transparent gutter with the SVG behind the editor was tried and fails there, see "As built");
   - a band runs from x = 0, the left pane's right edge, to the gutter's right edge, where the line highlight begins. The SVG scrolls vertically with the document (it is inside the scroller), so its coordinates are relative to the top of `.cm-gutters`, and only the bands touching the visible part (the scroller's rectangle) are drawn; the left pane's lines are placed with its own `documentTop`, so a redraw follows either pane's scroll.
   The pane headers' copy-path, Load and Save controls stay where they are. The merge window's panes are not touched. Scroll sync is unchanged (it is already chunk-aligned, which is what makes the bands readable).
5. **Tests.** `node --test`: the chunk → band function (added, deleted, modified, a chunk at line 0, a chunk at the end of the document, no chunks). Extend `connectors.test.ts` for a zero-height side if it is not covered. `scripts/e2e`: in `diffedit.sh` (or a new `connectors.sh`), check that the connector layer exists in a file diff and in scratch mode, and that typing in a pane removes the bands until the next comparison (the layer's SVG path count over AT-SPI is not exposed: give it a hidden live text such as `3 connectors` for the check, or use a pixel probe as `theme.sh` does; implementer's call, say which under "As built").

**Acceptance:** `make check` green; `make dev` (a diff of `testdata/dev` files) and scratch mode show the bands as in the mockup in both themes; scrolling, resizing and editing redraw them; the merge window looks and behaves as before.

## Phase 2 — Docs

- `CLAUDE.md`: Goal and Features (Feature 10); the connectors sentence in "Layout and behaviour" covers the 2-way windows; the mockups list.
- `docs/architecture.md`: the connector classes (file map, `gutter.ts` / `connectors.ts`), the right pane's gutter layout.
- `docs/history.md`: a "Feature 10" entry. This file's status and "As built".

**Acceptance:** `make check` green; docs updated as above.

## Decisions (all confirmed)

- **D1 (gutter width, confirmed 2026-12-09):** the right pane's line-number gutter is at least 44 px, as the merge strips and the mockup, and grows when its line numbers need more (the bands then widen with it). Narrower (e.g. 32 px) gives the right pane more room but flattens steep bands.
- **D2 (copy buttons, confirmed 2026-12-09):** the diff tool has no `«` / `»` copy-to-the-other-side buttons for the connectors, in this feature or as a planned follow-up (JetBrains has them). If they are ever wanted, they need a place that takes clicks: the gutter overlay is `pointer-events: none`.
- **D3 (stale bands, confirmed 2026-12-09):** after an edit the bands disappear until the next comparison rather than being mapped through the edit. That comparison starts 300 ms after the last keystroke (`recompare.ts`, `DELAY`; longer when comparisons are slow) or at once on F5 / `Ctrl+Enter`; when automatic comparing has stopped for a large file, only F5 brings the bands back. Mapping would need chunk tracking in both panes, which the merge window does only for Result.
- **D6 (where the connectors live, confirmed 2026-12-09):** in the right pane's line-number gutter, under its numbers, instead of a separate 44 px strip between the panes. It adds no column and no divider, so the panes keep their widths. Costs: a changed chunk's numbers sit on its band, and a band's curve can touch the number of a neighbouring line (see the mockups); and the layer is not a sibling of the panes but an SVG inside CodeMirror's gutter element, so it needs the stacking in Phase 1, step 4. If that does not work on all three web engines, fall back to the strip between the panes (44 px, chrome colour, a border on each side, an empty header cell as tall as the pane headers; each pane loses half its width), and update the mockups and this spec first.

(The numbering skips D4 and D5: they belong to `15-window-titles.md`.)

## Finishing

1. Before the PR: `git fetch && git rebase origin/main`, `make check`; `make e2e` when the maintainer says so.
2. Push and open a pull request into `main` as `hadi-susanto` (`gh auth switch -u hadi-susanto` first if needed), with the summary of both phases as its description.
3. **Stop.** Do not merge the PR yourself.

## As built

- **Gutter check (Phase 1, step 1), 2026-12-09:** tried in headless Chrome with the real CodeMirror panes and the app's `styles.css`, on a short and a 100-line document, with vertical and horizontal scrolling, in both themes. An SVG behind the editor with transparent `.cm-editor` / `.cm-gutters` backgrounds failed: text scrolled sideways, and the line backgrounds, showed through the gutter and over the bands. An SVG inside `.cm-gutters` (step 4) works: the gutter stays opaque and sticky, the numbers paint over the bands, and the left pane's own offset is handled by its `documentTop`. `make e2e` (WebKitGTK) passed on 2026-12-09; WebView2 and WKWebView not yet seen.
- **Classes:** `ConnectorLayer` (`connectorlayer.ts`) draws; `ButtonStrip` (`gutter.ts`) and `addDiffConnectors` (`diffconnectors.ts`) say what and where. `connectorPath` keeps its `sideOnLeft` parameter: the layer always passes the left pane's span first, which equals the remote strip's mirrored call (a test pins it).
- **Bands:** `diffBands` and `shownBands` live in `highlight.ts`, next to `diffClass`. `Comparison` gained an optional `redraw` callback, called when a comparison is shown and on every edit.
- **e2e probe:** a visually hidden `role="status"` text after the right editor, "N connectors" ("1 connector"), read by `scripts/e2e/connectors.sh` with `ui find`; it reads "0 connectors" before any comparison. No pixel probe.
