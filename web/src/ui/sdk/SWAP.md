# UI SDK in the kit: final state

The kit exports in `web/src/ui/index.ts` keep their names and props. Those in the table are thin shims whose implementation is a UI SDK wrapper in this folder, fetched only when the user shows intent. The rest stay in-house because the SDK costs more than it is worth on the first load.

## What is swapped

| Export                                                | Implementation     | Chunk loads                                                   |
| ----------------------------------------------------- | ------------------ | ------------------------------------------------------------- |
| `Dialog`                                              | `sdk/Dialog`       | first `open`                                                  |
| `Drawer`                                              | `sdk/Drawer`       | first `open`                                                  |
| `Palette`, `PaletteItem`, `PalettePlacement`          | `sdk/Palette`      | first `open`; the shell brings it while the browser is idle   |
| `Popover`                                             | `sdk/Popover`      | hover, focus or touch of the trigger; mounts on click         |
| `PopoverAt` (used by `Tabs`)                          | `sdk/PopoverAt`    | hover or focus of a tab with a list; mounts on open           |
| `Picker`, `PickerOption`                              | `sdk/Picker`       | same                                                          |
| `MultiSelect`                                         | `sdk/MultiSelect`  | same                                                          |
| `Combobox`, `ComboOption`                             | `sdk/Combobox`     | focus of the field                                            |
| `PanelMenu` (used by `Cell`)                          | `sdk/PanelMenu`    | same; `features/context` brings it while the browser is idle  |
| `RunPanelMenu`, `PanelTools` (used by `Cell`, `Stat`) | `sdk/RunPanelMenu` | same                                                          |
| `Filters` (used by `VariablesBar`)                    | `sdk/Filters`      | same                                                          |
| `ContextMenu` (used by `features/context`)            | `sdk/ContextMenu`  | while the browser is idle                                     |

`ui/lazy.tsx` holds the two helpers. `lazyOverlay` renders nothing until `open` is true, then mounts the implementation once its code is here, closed and opened in the same frame, and keeps it mounted so the exit animation can play. `lazyTrigger` renders a static trigger (same classes, same size, so no layout shift) until a click, then mounts the implementation once its code is here, already open (`openOnMount`) or opened by the same click. Neither waits inside a `Suspense`: React holds back what one has waited for by 300 ms. `controls` in `app/pages.ts` brings the code of the common ones while the browser is idle; hover, focus and touch only fetch the chunk, so a focused trigger never loses focus to a swap, and the SDK's own focus rules take over once the overlay opens. The click that opens it keeps its `detail`, so that a menu lights its first item for a key and none for a pointer.

`ui/pressPoint.ts` holds the point of a right click on a panel. The menu or popover that opens next takes it (`sdk/pressed.ts`) and hangs there and not from its button; it then closes when the page scrolls or changes its size. A press on the button itself leaves no point, so that what it opens stands below it.

## What stays in-house

`Switch`, `Tabs`, `Segmented`, `Avatar`, `Meter`, and everything not listed above (Button, Badge, Banner, Note, Cell, Row, Page, Stat, Sparkline, Icon, Kbd, Skeleton, Tooltip, Tip, SearchField, ...).

Measured on 2026-12-18 with `pnpm build`, initial JS (entry plus its modulepreloads), gzip, baseline 152,776 bytes, each swapped statically into the entry:

| Swapped alone | Added    |
| ------------- | -------- |
| Switch        | +15.8 KB |
| Avatar        | +12.6 KB |
| Meter         | +12.9 KB |
| Segmented     | +22.7 KB |
| Tabs          | +23.8 KB |
| all five      | +31.5 KB |

Every one of them pulls the SDK core into the first load, far over the 5 KB budget, and none can be lazy: they render on the first paint. Their wrappers were removed; they live in the git history (commit 504d4fe).

## Result

| Initial JS, Home route, gzip                                  | Bytes                     |
| ------------------------------------------------------------- | ------------------------- |
| Before (all in-house)                                         | 152,776                   |
| After                                                         | 150,941                   |
| All wrappers static in the entry (rejected, measured earlier) | +128 KB over the baseline |

Initial CSS gzip fell from 13,295 to 12,041 bytes. The SDK stylesheet (`sdk.css`, about 2.4 KB gzip) is part of the first bundle (`main.tsx`) since 2026-12-21: a stylesheet that arrives with the first overlay makes the browser style the whole page again at the click. For the same reason `registerOverlayProperties()` (`properties.ts`) registers the custom properties of the overlays while the page is still empty; the SDK would register them at the first use. `adoptOverlayStyles()` (`styles.ts`) writes the rules that the SDK adds at the first popover, dialog and drawer, for a sheet with a layer that is added or changed later makes the browser lay out the whole page again; `styles.test.ts` runs the SDK's own functions and fails when they write one more time. `vite.config.ts` has a `ui` group so the kit modules stay in one shared chunk instead of splitting into many small ones (that split alone cost +4.6 KB).

## Behaviour that differs from the in-house version

- **Dialog, Drawer, Palette.** The SDK content is a `popover="manual"` element in the top layer, not a native `<dialog>`. Focus is trapped, the page is inert, Escape and an outside press call `onClose`, focus returns to the opener. Open and close animate on opacity, translate and scale (`data-starting-style`, `data-ending-style`) and the content stays mounted until the exit ends, which is what `useLinger` and `data-closing` did by hand. The drawer slides itself and can be dragged shut. `Dialog` keeps the `AutoHeight` body; `Palette` does not animate its height. `isModalOpen()` (`ui/modalOpen.ts`) replaces the `dialog[open]` query for code that must know a modal is up.
- **Dialog size.** `md` is 30rem, `wide` 46rem, `lg` 72rem. At 600px (37.5rem) and below every dialog except the palette is a bottom sheet: full width, anchored to the bottom edge, rounded on top only, sliding up on `translate` alone.
- **Rows of the palette.** The caller finds and sorts (`find(text)`); the SDK `Command` gets the order as `items` with `filter={false}`, so the arrow keys and `aria-posinset` follow it whatever the order in the page is. Our CSS places each row with a transform by its index, which is why a row keeps its element while the order changes. Only the first rows are mounted until the list moves; the SDK follows `items`, mounted or not. Home, End, Enter, Ctrl Enter, Escape and Tab are handled before the SDK sees them.
- **Palette with a `placement`.** Without one it is the centred command dialog (the command palette). With `placement={{ kind: 'anchored', to, side }}` it is an SDK `Popover` opened without a trigger: `to` is a CSS selector for the element that opened it (the SDK reads it as `anchor`), `side` is `bottom` or `right`, it aligns to the start, flips and shifts inside the viewport with an 8 px collision padding, scales and fades from the anchor (`--transform-origin`), and has no backdrop. The panel is `--browser-width` wide and as tall as `--browser-height`, capped by the space the SDK reports (`--available-height`); the list scrolls inside it. Focus is trapped (`modal="trap-focus"`) and returns to the anchor on close (`finalFocus`). An outside press on the anchor itself is ignored so the opener can toggle it. With `placement={{ kind: 'sheet' }}` (a phone, where the navigation is a drawer and an anchor would unmount with it) it is the SDK bottom sheet with a dimmed backdrop and swipe to close; its geometry is the SDK's, our CSS only sets the width and the radii (`[data-presentation='sheet']` in `sdk.css`).
- **Drawer.** `side` (`start` or `end`) and `className` work; the content carries the `drawer` class and `data-side`, so `.drawer.help-drawer` still applies.
- **Dialog.** Class names `dialog`, `dialog-md`, `dialog-wide`, `dialog-lg`, `dialog-head`, `dialog-title`, `dialog-body` are kept on the SDK elements; the close button is the `btn btn-ghost btn-icon` with `aria-label="Close"`.
- **Popover.** The host is `div.popover[data-slot='popover-host']`. It flips and shifts at viewport edges. `AutoHeight` animates content size changes. `placement` maps to `side` and `align`: `start` bottom-start, `end` bottom-end, `right` right-start, `right-end` right-end.
- **PopoverAt.** A `Popover` without a trigger: a controller opens it below the element with the id `at`, which stays the one that has the press, the label and the state (`aria-expanded`), and gets the focus back. A tab can not hold a trigger of its own, because only tabs may stand in a `tablist`. A press on that element, and the focus going to it with the press, do not close the popover, so its owner can.
- **Picker.** A Command list; filtering is `contains` on `PickerOption.text`; `mark` replaces the icon when set. Without `searchable` the input is visually hidden but focusable. Home and End move the caret, not the highlight.
- **MultiSelect.** A multiple Listbox under the search box. ArrowDown in the search box moves to the list; Space or Enter toggles.
- **Combobox.** Opens on focus, typing and ArrowDown; Enter chooses the highlighted option; the list is capped at 50 and filtered by us. The static field is a real input that takes the caller's `inputRef`, so a shortcut can focus it before the chunk is in.
- **PanelMenu, RunPanelMenu.** The SDK Menu: arrow keys, typeahead, Home and End, Escape returning focus to the trigger. The menu closes on any action, so the trigger icon turns into a check for 1.6 s and a status region announces the result. The run panel's inspect view is the SDK `Dialog` with a `Copy JSON` button.
- **Motion.** Entering and leaving use `translate`, `scale` and `opacity` only, with the `--duration-*`, `--ease-*` and `--z-*` tokens. Menu, command and combobox items stagger in as the kit's did. `sdk.css` ends with a `prefers-reduced-motion` block that cuts every `[data-slot]` transition and animation to 0.01 ms.

## Cascade

`sdk.css` starts with `@import '@ui-sdk/core/layer.css'`, which declares the `ui-sdk` layer so our un-layered CSS always wins. Do not import `@ui-sdk/core/web.css`. `main.tsx` imports it for the first bundle and each implementation imports `./sdk.css` too, so a test of one alone has its rules; Vite emits it once.

## Not verified

The anchored and sheet palette (collision at 390 and 1920 px, the sheet geometry, the hand-off of focus from the command palette to the browser) was written without a browser. No browser run (rule: no local Chromium, and no vitest). Attribute names for state (`data-highlighted`, `data-selected`, `data-checked`, `data-visible`) come from the SDK docs. Check each swapped overlay by eye in light and dark at 1280x720, 1920x1080 and a phone width, including a click on a trigger before its chunk arrives, and `?viewPanel=<id>` on a fresh load.
