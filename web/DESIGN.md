# Design of the Mitoshi web app

The interface is calm and monochrome: ink on paper, inverse in the dark theme. Color is kept for data, so the one place it appears in force is a chart, and there every color is a token in `src/ui/tokens.css`. A value that is not a token is not used.

## Chart palette

Eight categorical slots, `--viz-1` to `--viz-8`, stepped separately for each theme. A kind of step reads its color through `--kind-<kind>`, which is an alias of one slot, so a chart never names a hex.

| Slot | Kind | Light | Dark |
| --- | --- | --- | --- |
| `--viz-1` | setup | `#2e78ad` oklch(55% 0.110 244) | `#639df6` oklch(70% 0.145 259) |
| `--viz-2` | checkout | `#673cc3` oklch(49% 0.198 292) | `#814bc0` oklch(53% 0.177 302) |
| `--viz-3` | cache | `#939400` oklch(64% 0.141 110) | `#b69902` oklch(69% 0.141 95) |
| `--viz-4` | install | `#03a19b` oklch(64% 0.110 190) | `#05b4b5` oklch(70% 0.118 195) |
| `--viz-5` | build | `#ae630b` oklch(57% 0.130 61) | `#a2560f` oklch(53% 0.125 56) |
| `--viz-6` | test | `#786efc` oklch(62% 0.204 282) | `#2e6df0` oklch(57% 0.208 263) |
| `--viz-7` | lint | `#913183` oklch(48% 0.161 334) | `#b768a0` oklch(62% 0.123 339) |
| `--viz-8` | upload | `#338550` oklch(55% 0.115 152) | `#1c7b49` oklch(52% 0.117 155) |

The ninth kind, `other`, has no hue: it is a hatch of `--muted` (`--kind-other`), so it can never be mistaken for a slot.

How the slots were chosen, and what the test in `src/ui/palette.test.ts` holds:

- Eight hue families, none of them the failure red. The ones that sit close (setup, test and checkout in the blue to violet range; install and upload in the teal to green range) are kept apart by lightness and chroma, not by hue alone.
- The order is the order steps run in, so colors that touch in a bar differ the most. Neighbours in step order are at least 15 apart in OKLab (x100) in normal vision and at least 8 apart under protanopia and deuteranopia (Machado 2009, severity 1). Achieved: 16.3 and 9.8 in light, 20.0 and 13.1 in dark.
- Any two slots are at least 10 apart in normal vision and 6 apart under protanopia and deuteranopia. Achieved: 11.4 and 6.8 in light, 13.9 and 6.7 in dark. A pair that is not neighbours in the list can still touch in a real bar (cache beside build is the weakest pair, 6.8 in light), so the secondary encodings carry it: a 1 px gap of the panel color between segments, the legend that names every color, the step list and the bar's readout.
- Not tuned for tritanopia: the worst pair under it is about 3.
- Every slot is at least 3:1 against the panel (`--raised`) in both themes, and sits inside OKLCH lightness 0.43 to 0.78 (light) and 0.48 to 0.70 (dark).
- Every slot is at least 12 from `--danger` in normal vision and 6 under color blindness, so the failure ring is never lost against a bar.

The same slots color the series of the other charts, in a fixed order: `--chart-mem` is `--viz-4`, `--chart-io` is `--viz-5`, a balanced shard bar is `--viz-4`. CPU keeps the ink (`--chart-cpu`).

## States of a bar

Color says what a step was. The state of the job is said by shape, never by color alone.

| State | Drawing | Token |
| --- | --- | --- |
| Failed | 2 px ring with a 1 px gap, red duration, a cross in the row | `--bar-fail` (`--danger`) |
| Cancelled | diagonal hatch cut into the bar, dashed outline | `--muted` |
| Running | sheen, a 2 px head at the live edge, the dashed remaining time | `--fg` |
| Queued | flat grey lead segment, or the number left of the bar | `--bar-queue` |
| Skipped, not started | a text note, no bar | `--muted` |
| Critical path | 2 px outline, drawn outside the failure ring when both apply | `--accent-line` |
| Matrix group | thin summary bar with end caps in the accent ink, never grey; red when a shard failed | `--accent-line`, `--bar-fail` |

Neutral grey is kept for the queue and for the queue series of a trend (`--chart-queue`). A step kind is never a flat grey: `other` is a hatch.

## Lists of failures

A list of failures fills the width it is given: cards sit in a grid of `repeat(auto-fill, minmax(min(100%, <min>), 1fr))` and fall to one column on a narrow container, with `--gutter-card` between them and equal-height rows. The runs table keeps its table form on a wide panel and becomes that grid, 18rem a card, once it folds (`.failures-table`, container `dt`); the diagnosis causes use 20rem. The 22rem Diagnosis column is a sidebar and stays one column; it goes to a grid when the page stacks it under the list. On a run, failures of one job form a grid of `repeat(auto-fit, minmax(min(100%, 26rem), 1fr))`, so a lone failure takes the full width.

## Stacked tables

A stacked table (`Table stack`, container `dt`) shows its header row only while its container is wider than 52rem. Below that every row folds into a card whose cells carry their own label, and the header row is hidden for sight (`position: absolute`, 1 px box, `clip-path`, `opacity: 0`) but stays in the accessibility tree. `opacity: 0` is what tells the layout audit that nothing of the header is shown, so its cells, sort buttons and tooltip anchors are never measured against a box nobody sees.

On the Repositories table the name keeps priority over the health label. Between 52rem and 80rem the health of a row is the health dot before the name (the meaning is in its tooltip and its accessible name); from 80rem, and in the folded card, it is the label badge after the name. The dot and the badge are never both shown, and the name is a `ClipLink` that ends in an ellipsis instead of collapsing to nothing.

## Home panels

The home is a dashboard: the main facts are read at a glance, so every panel is bounded and every row is one line.

- Rows of panels are `auto` rows of two columns once the main container is 68.75rem wide (1100 px), one column below. The home no longer stretches its rows to the viewport (`--fit-body-rows: auto auto`, `--fit-body-align: start`); a panel is as tall as its body, and a list body is at least `--panel-list` (16rem), so loading, empty, error and full states keep the same geometry. A panel is about 19rem tall.
- Every table on the home is `.hm-table`: `table-layout: fixed`, `--dt-pad` of `--space-2`, rows of `--row-height`, figures right-aligned in `--text-meta` with tabular numerals. Column widths are the `--hm-*` properties on `.home`; the first column takes what is left.
- Text never wraps: a name, title or branch is a `ClipLink` (`src/ui/ClipLink.tsx`), one anchor that ends in an ellipsis and shows the full text in the kit tooltip on hover and on keyboard focus. The native `title` attribute is not used.
- Optional columns fold by the main container: below 44rem the table keeps the name, the figures that need action and the age; the Runs column of the health table shows between 44rem and 68.75rem, where one column is wide, and again from 90rem.
- Health by repository is six one-line rows (`RepoSummary layout="compact"`): mark, health dot, name, runs, failed in 24 h, success in 7 d, p50, a `--chip-height` sparkline of the last 20 runs and the age of the last run, which links to it. The order stays `homeHealth`: worst health first, then the most recent run, repositories that never ran last. The card layout is kept for the Dashboard view and the Repositories page keeps its stacked table.
- Slowest pipelines and Recent failures show six rows each, with `All pipelines` and `All failures` in the panel head (the second opens Pipelines already filtered to Failed). Recent failures drops the status icon (every row is a failure) and the second pipeline action (the title opens the run).
- The failure-rate chart has a plot of 12.5rem (`--chart-plot` on `.hm-chart`), so its body is as tall as a list body, and no note under it: the panel's `info` carries what it means and what is good. The rate itself is the Failure rate tile above, so the panel head repeats no figure.
- An age in a narrow column is `Age` (`5m`, `3h`, `2d` in a `time` element, spelled out for a screen reader).
