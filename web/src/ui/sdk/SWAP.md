# Swapping the in-house kit for the UI SDK wrappers

Every file here exports the same names and props as its twin in `web/src/ui`. Prop types are imported from the twin, so a change there is a compile error here, not drift.

## How to switch

In `web/src/ui/index.ts`, point each export at `./sdk/<Name>` and import `./sdk/sdk.css` (the barrel `./sdk/index.ts` already does). `sdk.css` starts with `@import '@ui-sdk/core/layer.css'`, which declares the `ui-sdk` cascade layer so our un-layered CSS always wins. Do not import `@ui-sdk/core/web.css`.

| Export                                                | Switch to            | Built on                |
| ----------------------------------------------------- | -------------------- | ----------------------- |
| `Dialog`                                              | `./sdk/Dialog`       | dialog                  |
| `Drawer`                                              | `./sdk/Drawer`       | drawer                  |
| `Popover`                                             | `./sdk/Popover`      | popover                 |
| `Combobox`, `ComboOption`                             | `./sdk/Combobox`     | combobox                |
| `MultiSelect`                                         | `./sdk/MultiSelect`  | popover + listbox       |
| `Picker`, `PickerOption`                              | `./sdk/Picker`       | popover + command       |
| `Palette`, `PaletteItem`                              | `./sdk/Palette`      | dialog + command        |
| `Tabs`, `tabIds`, `TabItem`                           | `./sdk/Tabs`         | tabs                    |
| `Switch`                                              | `./sdk/Switch`       | switch                  |
| `Segmented`                                           | `./sdk/Segmented`    | segmented-control       |
| `Avatar`                                              | `./sdk/Avatar`       | avatar                  |
| `Meter`                                               | `./sdk/Meter`        | progress                |
| `PanelMenu` (imported by `Cell.tsx`)                  | `./sdk/PanelMenu`    | menu + the SDK `Dialog` |
| `RunPanelMenu`, `PanelTools` (imported by `Stat.tsx`) | `./sdk/RunPanelMenu` | menu + the SDK `Dialog` |

Not wrapped, keep as is: Button, LinkButton, Badge, Banner, Note, ErrorState, Cell, Row, Page, PanelHead, Stat, ShareBar, RollupBar, Sparkline, Trendline, Icon, Kbd, Skeleton, Empty, Tooltip, Tip, SideTip, tooltipStore, SearchField, useFirstLoad.

After the swap, delete the replaced twins (and `useModal` once nothing imports it), move the wrappers up, and drop the matching rules from `kit.css`, `parts.css` and `motion.css` (`.dialog*`, `.drawer`, `.popover*`, `.picker*`, `.combo*`, `.palette*`, `.segmented*`, `.switch*`, `.tab*`, `.meter*`, `.avatar*`, `.menu*`, `.cell-menu-pop`). Keep `.popover-trigger`, `.chip-*`, `.cell-menu`, `.panel-menu*`, `.btn*` and `.inspect-*`: the wrappers still use them.

## Prop and behaviour differences

Props are identical for all 14 exports. These behaviours differ:

- **Dialog, Drawer, Palette.** The SDK content is a `popover="manual"` element in the top layer, not a native `<dialog>`; `useModal` is not used. Focus is trapped, the page is inert, Escape and an outside press call `onClose`, focus returns to the opener. Open and close animate on opacity, translate and scale (`data-starting-style`, `data-ending-style`), and the dialog stays mounted until the exit ends. The drawer slides itself and can be dragged shut. Children of Dialog and Drawer render only while open, as before.
- **Dialog close button.** A `DialogClose` styled with the existing `btn btn-ghost btn-icon` classes, `aria-label="Close"`.
- **Popover.** The wrapper is `div[data-slot='popover-host']` instead of `div.popover`. It flips and shifts at viewport edges (ours clamped by `max-block-size`). Opens and closes with the SDK focus rules: Escape, outside press and focus-out close it. `placement` maps to `side`/`align`: `start` bottom-start, `end` bottom-end, `right` right-start, `right-end` right-end.
- **Picker.** Now a Command list. Filtering is `contains` on `PickerOption.text`; the highlight starts on the first match, and the input keeps focus (arrow keys, Enter, Escape). Without `searchable` the input is visually hidden but still focusable so the keyboard works the same. Home and End move the caret in the input instead of the highlight (ours moved the highlight).
- **MultiSelect.** Now a multiple Listbox under our search box. ArrowDown in the search box moves focus to the list; Space or Enter toggles an option; `Select shown` and `Clear` are unchanged. The list is a real `aria-multiselectable` listbox, our checkbox list was not.
- **Combobox.** Opens on focus, typing and ArrowDown, as before. Enter chooses the highlighted option (`autoHighlight`). Escape closes the list; a second Escape is up to the caller (ours also blurred the input). The result list is still capped at 50 and filtered by us (`filter={false}`).
- **Palette.** `query` and `onQuery` stay controlled and filtering stays with the caller (`filter={false}`). Items run through `onAction`, which closes first and then calls `onSelect`, as before. A visually hidden dialog title carries `label`.
- **Tabs.** Arrow keys, Home and End are handled by the SDK; selection follows focus (automatic activation), as before. Our `id` and `aria-controls` stay on each tab so existing panels keep working. The active underline is a `TabsIndicator` that slides, not a per-tab border.
- **Switch.** A `role="switch"` button with a thumb instead of a checkbox input. A form that read the old checkbox must read `checked` from props.
- **Segmented.** A SegmentedControl (a radio group) with a sliding indicator driven by `--segmented-control-indicator-left`. `label` is the group's `aria-label`.
- **Avatar.** Same output, still `aria-hidden`. The `initials` helper is duplicated here until the twin is deleted.
- **Meter.** Built on Progress: `role="progressbar"`, `aria-valuenow` and the indeterminate state (`value` null) come from the SDK. `tone` is `data-tone`; `marker` is unchanged. The fill still animates on `transform: scaleX`.
- **PanelMenu, RunPanelMenu.** The menu is the SDK Menu: arrow keys, typeahead, Home and End, Escape returning focus to the trigger. The menu closes on any action, so `Copy for AI` and `Share link` no longer change their own label in place; the trigger icon turns into a check for 1.6 s and a status region announces the result. The run panel's inspect view is the SDK `Dialog` (large) with a `Copy JSON` button, not a separate `<dialog class="inspect">`.

## Motion

Entering and leaving use transform and opacity only (`translate`, `scale`, `opacity`), except the tab underline and the popover width, which animate `inline-size` and `translate` on a 2 px element. `sdk.css` ends with a `prefers-reduced-motion` block that cuts every `[data-slot]` transition and animation to 0.01 ms.

## Not verified here

No browser run (rule: no local Chromium). Attribute names for state (`data-highlighted`, `data-selected`, `data-checked`, `data-visible`) come from the SDK docs and `web.css`. Check each wrapper by eye in light and dark at 1280x720, 1920x1080 and a phone width before the swap.
