# Design of the Mitoshi web app

Near-black in the dark theme and white in the light one, with hairlines instead of boxes and one accent, violet. `src/ui/tokens.css` defines both themes. Space Grotesk sets titles and figures, Noto Sans sets interface text and JetBrains Mono sets logs, code and measurements.

Success uses green, failure red, running blue, queued amber and skipped muted ink. Labels, icons and patterns identify states alongside color. What moves, for how long and with which part of the kit is in [Movement](#movement).

## The look

Approved by the owner on 2026-12-22. A screen that breaks one of these is a defect, also when it looks good.

- **Flat panels that share their lines.** The page is `--canvas` and every panel lies on it without a radius, a shadow or a gap, with one hairline (`--line`) between two of them. The vertical line of a panel continues the line of the figures above it. Only what floats over the page has a radius, an edge and a fill of its own: the cards of the menu, an open menu, a dialog, a drawer, a toast.
- **What can be clicked shows it before the pointer comes.** Three forms and no fourth: a **box** (quiet fill `--control`, hairline `--control-edge`) does something or opens a menu; an **underline** goes somewhere; **plain muted text** is a fact and is never clickable. What does nothing when it is clicked has neither.
- **A click answers where it was made.** A job opened on the canvas opens beside the canvas, a tab of a run never leads to a page outside the run, a form opens in the place of the details of its list. A dialog is only for a question that has to stop everything, such as the confirmation before a run is started again or cancelled.
- **Nothing moves away from the pointer.** What opens has its room already or lies over the page; a panel, a scrollbar or a menu never pushes what stands beside it.
- **Violet is the accent, everywhere and always**: button, link, selection, focus, logo. Any other color means a state. In the pipeline, and only there, the work of the reader is blue (`--work`), because violet beside the cache colors could not be told apart: cache hit teal (`--hit`), cache miss orange (`--miss`), getting ready grey (`--idle`).
- **A state is a tag.** `Badge` with a tone, never a bare colored word, and never on top of other text.
- **No line holds one button.** The actions of a page stand at the end of its row of tabs (`AtTabsEnd`), where they fold to icons on a phone (`short`).
- **Room at the edge.** Content never touches the edge of the window or of its panel (`--gutter-page`, `--pad-card`).
- **Not used:** gradient text, a glow, a colored edge on one side of a box, a card in a card, a line of small capitals over a title, an emoji or a glyph as an icon, monospaced text that is not code or data, `backdrop-filter` over the screen.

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

CPU uses ink (`--chart-cpu`). Memory and balanced shards use teal (`--chart-mem`), darkened in light mode for contrast on sunken surfaces. Disk uses amber (`--chart-io`). CPU and memory areas fade from 42% to 2% opacity.

## States of a bar

Color says what a step was. The state of the job is said by shape, never by color alone.

| State | Drawing | Token |
| --- | --- | --- |
| Failed | 2 px ring with a 1 px gap, red duration, a cross in the row | `--bar-fail` (`--danger`) |
| Cancelled | diagonal hatch cut into the bar, dashed outline | `--muted` |
| Running | sheen, a 2 px head at the live edge, the dashed remaining time | `--running` |
| Queued | amber lead segment, or the number left of the bar | `--bar-queue` |
| Skipped, not started | a text note, no bar | `--skipped` |
| Critical path | 2 px outline, drawn outside the failure ring when both apply | `--accent-line` |
| Matrix group | thin summary bar with end caps in the accent ink, never grey; red when a shard failed | `--accent-line`, `--bar-fail` |

The queue series of a trend (`--chart-queue`) uses the same amber as the lead segment. The failure ring keeps its own red to stay distinguishable from the step colors under simulated color blindness. A step kind is never a flat grey: `other` is a hatch.

## Chart forms

A page never draws a chart of its own. It picks the form that answers the question of the reader from `src/lib/chart`, and gives it data and a color. The forms share one frame, axis, tooltip, legend and keyboard, so a chart learned on one page is read on every other.

| The question | Form | Not for |
| --- | --- | --- |
| How did a measure go, and how far does it spread? | `TimeSeries form="line"`, with a `band` from the median up to p95 | two measures of different units: those are two charts |
| How much was it all together, over time? | `TimeSeries form="area"` | more than one series: areas hide each other |
| How many, or what share, in each interval? | `TimeSeries form="bars"` | more than three series side by side |
| What was a total made of, over time? | `TimeSeries form="stack"`, the part that needs attention on the baseline, where heights compare | more than five parts |
| When does it happen? | `HeatGrid`: weekday by hour, job by day | reading an exact value: the readout and the table say it |
| How is one measure spread? | `Histogram`, its edges named at one even step | fewer than about 20 values: a table says more |
| Which ones stand out in two measures at once? | `Scatter` | a ranking |
| Where does it all go, over many parts in two levels? | `Treemap`, for values that are sizes: money, minutes, bytes | rates and medians, which do not add up |
| Which are the worst? | `RankBars`: one line per row, the name cut before the figures and whole in its tooltip, one bar each, a short `note` beside the value | an order that has no meaning |
| What share of one whole? | `Donut` for up to five parts, `ShareStack` and `Meter` in a row or a card | change over time |
| Which way does a figure go? | `Trendline` or `Sparkline` beside the figure, without an axis | a value that must be read |

**A measure has one color on every page**, so a reader knows the chart before the title.

| Measure | Color |
| --- | --- |
| Duration | `--viz-1`, its band the same color at a low strength |
| Failures and the failure rate | `--failure` |
| Waiting for a runner | `--chart-queue` |
| Cost | `--chart-mem` |
| Runs by how they ended (`resultSeries`) | from the baseline up `--failure`, `--muted` for cancelled or skipped, `--chart-passed`, `--running` |

Passed runs are most of every stack, so their green is a soft one (`--chart-passed`, the success green at 55% on the panel) and the failures stand out. The order is not free: it keeps neighbours at least 15 apart in OKLab (x100) in normal vision and 6 under protanopia and deuteranopia, which failed beside passed is not. `src/ui/palette.test.ts` holds it. The 2 px gap, the legend and the readout carry what color cannot.

What every form does, so a page does not have to:

- **One axis, from zero.** Never a second scale. `floor` keeps a tiny rate from filling the plot. A `limit` is a dashed line with its name and its number, and `marks` name what happened at a moment.
- **Nothing measured is not zero.** A bar leaves its place empty, a line runs on to the next measured value and has a dot on each one while they are few, and a measured zero is a 2 px mark on the baseline. The tooltip says which one it is (`note`).
- **The legend is a row of switches** from two series up. An entry that is off gives its room to the others, and the last one off brings all of them back. `total` is the figure of a series over the whole range, so the panel head does not repeat it.
- **One tooltip**, value and name per series, only on the chart the reader points at. The other charts of the page with the same axis show the same moment with their crosshair.
- **The keyboard reads it.** The plot takes the focus once: arrows, Home and End go through it, Esc leaves, Enter picks where picking does something. A live region says what the tooltip shows.
- **The period before** is a thin dotted line in the color of its series (`before`), never a second set of bars.
- **Marks move from the old value to the new one** (see [Movement](#movement)), and the previous chart stays while new data is on the way.
- **A range with nothing in it** says so inside the plot. A panel whose chart could not have data at all shows an empty state in place of the chart.

### The menu of a panel with a chart

The menu offers **Show as table**, **Download picture** (PNG and SVG) and **Download CSV** for whatever chart stands in the panel. A chart says what it draws with `useChartSource`, which every form does and a chart that a feature draws itself has to do (the footprint of a job, the histogram of the logs). Without that call a panel has no such entries.

- The table and the CSV hold every value the chart has, also of a series that is switched off. A table writes a value as the tooltip does. A CSV has plain numbers with their unit in the header, times in UTC, an empty cell where nothing was measured and an apostrophe before a text that a spreadsheet would run as a formula.
- The picture is the chart as it stands, with its title and its legend, in the colors of the theme. It is drawn from the marks on the page: nothing is asked from the server or from anywhere else, and the SVG needs no style sheet and no font file. Series that are off, the crosshair and the tooltip are not in it.

## Movement

What is new on a page fades in where it stands, and nothing else moves unless its movement says something: this row went there, this block made room. No movement is something to look at, and none is measured: a click must never pay for an effect. The kit does it, so a page is built from the parts of the kit and has no animation of its own.

| What changes | What moves | Part of the kit |
| --- | --- | --- |
| The page | The new page fades in, whole in its first frame. Nothing of the old one is kept or copied | `fadeIn` (`src/ui/fade.ts`) |
| The code of a page or a tab that is still on the way | The one on screen stays and can be used until the new one is here (`go`, `src/app/navigate.ts`). Code comes while the browser is idle (`src/app/warm.ts`), so this is rare | `part` (`src/lib/part.ts`) |
| A tab, a view, an attempt, a filter | What was swapped fades in; the mark of the strip slides to the new choice | `useFade`, `useSlide` in `Tabs`, `Segmented`, `AttemptStrip` |
| The item of the menu | The active mark slides to it | `useSlide` |
| Something that opens, closes or grows | Its content fades, and the blocks under it glide to their new place | `Collapse`, `glideUnder` |
| The order or the rows of a list | A row that stays glides, a new one fades in, one that left fades out | `Table`, and `useFlip` for any other list |
| A figure | Its digits roll, up for more and down for less, when it changes on a page that stands. On a page that opens, and for a first value, it is just there | `Stat` |
| The data of a chart | The marks rise once, by a rule of the stylesheet, then go from the old value to the new one | the chart forms, `Donut`, `Trendline`, `ShareStack`, `Meter` |
| A placeholder that becomes content | It is not seen for its first 120 ms, so what is here already never blinks; what takes its place fades in | `Skeleton`, `placeholder` |
| A dialog, a drawer, a menu | It fades in and out where it was called, and keeps its content until it is gone | the overlays |
| A run that goes on | Only the clock, the bar of a running job and the counts, each by itself (`src/features/run/Moving.tsx`) | `useNow` |

- **Time.** `--duration-leave` (110 ms) for what makes room for something else, half of the time of what comes, so two texts are never readable one over the other and the place is never empty; `--duration-out` (150 ms) for what closes, `--duration-in` (160 ms) for what answers the pointer, `--duration-settle` (220 ms) for what comes or glides, `--duration-morph` (300 ms) for the marks of a chart. Nothing takes more than 320 ms. `MOTION` and `EASE` of `src/lib/motion.ts` are the same values for a movement that code starts. Only a mark that means "this is under way" runs longer, in a loop, and it goes when the thing ends: a spinner, the dot and the bar of a live run, the line of a fetch.
- **A page at rest costs next to nothing.** One iteration of a loop holds at least ten rounds, because the browser tells React about the end of each and that wakes the page (`src/ui/endless.test.ts`). A time in words is read again once a minute, and an answer that says the same as before draws nothing (`src/api/quiet.ts`).
- **Only `transform` and `opacity`** move, and colors change in place. The layout takes its final size at once and the movement starts from where things stood. So the new content can be read and clicked from the first frame, nothing waits for a movement, and a click in the middle of one starts the next from what is on screen.
- **No layout shift.** `e2e/motion.e2e.ts` changes a tab, a view, a filter, a range, a search and more, records every `layout-shift` the browser reports, also the ones right after a click that it would forgive, and expects none. It also holds the longest movement, the properties that move, that nothing still moves at rest, and that a table of 300 rows moves only the rows on screen.
- **Nothing moves for a reader who asked for less** (`prefers-reduced-motion`). The rule in `base.css` stops every movement of a stylesheet, and code asks `prefersReducedMotion()` first.
- **When not.** A clock that ticks, a log that grows and text that is typed change in place. A page that opens fades in once and its blocks take their place while it fills. A list that loses more than 12 rows at once is another list: only the new one fades in. A row of more than 1,500 elements goes at once, because showing it again costs more than the fade is worth. View transitions of the browser are not used: they copy the whole page twice.

Four things the browser does, and why the kit is built as it is:

- React moves the node of a row when a list is sorted, and a node that moves starts its CSS animations again. An entrance never sits on something inside a row.
- A glide starts in the same task as the change that caused it, from a layout effect. From an animation frame or a resize observer the browser counts the move as a layout shift, although nobody sees one.
- A box that scrolls or clips counts as shifted even when a transform holds it in place, so the movement goes on a plain box around it.
- An entrance fills `backwards`, never `both`: `both` keeps the effect and its layer after the end.

## A list and what is open

A list whose rows have more to say than fits in them answers a click where the click was, in one of two forms.

- **Beside the list**, where the page is one thing: the Failures and the Insights of a repository. `PickList` (`src/features/fleet/PickList.tsx`) stands at the left and the chosen row is the panel at the right, in the columns of the Workflows view (`.pick-frame`), so the line between the two does not move from tab to tab. Each row is a link: the choice is in the address (`?open=`, a short key, never the text of a log), so it can be shared and Back returns to it. The first row is open by itself and stays open while newer rows arrive above it (`usePicked`).
- **In its row**, on the pages of the whole fleet, where the panel at the side has another question, and in every window under 70rem (`BESIDE`). The row has a chevron, which says so before the pointer is on it.
- What is open reads the same in both (`openRow.css`): the log lines of a failure on the whole width, the facts and the runs it failed under them. A run is named by its title, as a link, never by its id; six of them, then a button for older ones.
- The only link that leaves the page says so: "Open the run".

On a run, failures of one job form a fill grid with a 26rem minimum, so a lone failure takes the full width.

## Stacked tables

A stacked table (`Table stack`, container `dt`) shows its header row only while its container is wider than 52rem. Below that every row folds into a card whose cells carry their own label, and the header row is hidden for sight (`position: absolute`, 1 px box, `clip-path`, `opacity: 0`) but stays in the accessibility tree. `opacity: 0` is what tells the layout audit that nothing of the header is shown, so its cells, sort buttons and tooltip anchors are never measured against a box nobody sees.

On the Repositories table every row has two lines: the name over its open pull requests, the health over its reason, the runs over what is running now, the duration over its workflow and change, the last run over its age. So a repository that starts a run, is read or breaks never moves its neighbours. The name and the reason are clipped texts that end in an ellipsis instead of collapsing to nothing.

A sortable numeric column is as wide as its label plus the 12 px arrow, and that is the floor of its track: `SUCCESS 7 D` and its arrow take 89 px, so its track in `.rp-table` is at least 6rem (and `OPEN PRS` at least 5rem). A track below that makes the sort button stick out of its header cell, which the layout audit reports as `escapes-container`.

## Panels

A panel (`Cell`) is bounded. Its head stays in view and its body scrolls inside a maximum height, so a long list or a large component can never stretch a card, a row of cards or the page.

Bounded is not light: every row a panel scrolls past is still in the page. The diffs of a pull request with more than 1,000 rows (`WHOLE_ROWS`) keep only the rows within two screens of the reader (`useNearView`, `src/lib/useNearView.ts`), and the rest hold their exact height, so nothing moves. Shorter ones stay whole, so the find of the browser sees every line. `web/e2e/bigPullRequest.e2e.ts` limits the page to 20,000 elements with 300 files and 47,850 lines.

| Size | Body maximum | Token | Use |
| --- | --- | --- | --- |
| `s` | 16rem | `--panel-max-s` | one list of six rows, a few tiles |
| `m` | 24rem | `--panel-max-m` | a chart with its axis and readout, a list with a filter |
| `l` (default) | 32rem | `--panel-max-l` | a long list, a table, a form |
| `fill` | the screen, to the bottom | `--panel-list` floor | the main panel of a page that fits the screen: it takes what is left, to the bottom even when empty or short, and scrolls inside when the content is longer |
| `grow` | none | none | the last panel of a page that scrolls: all of its content, and at least to the bottom of the screen |
| `flow` | none | none | the content of its page; needs `reason`, a sentence of 8 characters or more |

- The cap is on the **body**, never on the section. The head and the border are extra, and the body minimums (`--panel-tile` 4.5rem, `--panel-list` 16rem, `--panel-chart` 12rem) are never taller than `--panel-max-s`, so a minimum can not push a panel past its own cap (`src/ui/Cell.test.tsx` holds it). A `size="s"` list panel is exactly 16rem of body in every state: loading, empty, error and full.
- An unspecified panel is `l`. Pass `size` only to go smaller. A chart body is the plot, the axis, the readout and the padding (about 16rem with the 11rem plot), so a chart panel takes `m` or the default, never `s`. A page that wants more than 32rem splits the panel or pages the list; it does not lift the cap.
- `flow` is for the one panel that is the content of its page (a long table the page itself scrolls). It writes `data-panel-size="flow"` and `data-panel-reason`, lifts the cap and keeps `overflow-y: visible` so a sticky header still sticks to the page. Anything else that needs it is a design to change, not a size to lift.
- The body scrolls with `overflow-y: auto` and no reserved gutter: a panel that fits looks as before. `scroll` keeps the old `scrollbar-gutter: stable both-edges` with the head padded by `--scrollbar`, for a panel whose content flips between short and long. Sticky table headers stick to the body scroller of a panel, and to the page in a `flow` panel. The thumb of a panel body is always painted (`base.css`), so a list that is cut reads as cut.
- A panel in fullscreen has no cap. A feature may cap a panel more tightly with its own `max-block-size` on `.cell`; a cap on the section is read by the guard like the body cap.
- A list shows `LIST_ROWS` (6) rows by default: `capped(items, limit)` returns `{ rows, hidden }`. The way to the rest is the one `seeAll={{ to, label }}` link in the head actions, after `actions` and before the menu, outside the scroller. It is set only when `hidden > 0`. There is no footer link.
- The menu of a panel stands at the right padding of its head, on the line of the title. It is always there: in the muted ink at rest and in the full one under the pointer, with the focus and while it is open, so a touch screen and a keyboard get the same button as a mouse. The head keeps its width free (`.cell-head:has(> .panel-menu)`), so it never takes a line of its own: the title gives way first.
- A chart keeps its height from `--chart-plot` (11rem by default, set on `:root`), never from the panel. A feature that needs another plot height sets `--chart-plot` on its own element, which wins over the root value. The plot rows are fixed, so a stretched panel leaves room under the chart instead of stretching it.

### One scroll on a screen

On a desktop window either the panels scroll or the page does, never both (owner rule, 2026-12-21). A wheel turned over a list then always moves what the reader expects.

- **A frame** is a tab made of panels that fits the screen. `.panel-frame` (`src/ui/parts.css`) gives its panels what is left under the head of the page, side by side in the columns of `--frame-cols`; each is `size="fill"` and scrolls inside, with a floor of `--panel-floor` (10rem). Failures, Jobs, Timeline, Logs, the Summary, the history of a test, the tabs of Home, and the Overview, the runs by workflow, the failures, the insights and the charts of a repository are frames. One tall panel may stand beside two stacked ones (`grid-row: span 2`); they end together. A page with one main list needs no frame: its panel is `fill` in the page itself.
- **A document** has more than one screen can hold: the trends of the fleet, queue, cost, delivery, the test profile, a pull request, one test, the cards of Settings. The page scrolls and every panel is whole: `flow`, or `grow` for the last ones. A long list on it is cut to its first rows with a link or a note, not given a scroll of its own.
- **Figures over lists** are a frame only when the window has room under the figures (`useRoomForLists`: 64rem wide and 58rem tall, 48rem for the Tests tab, which has less above its list). On a smaller one the frame gets `is-whole`: the page scrolls, the lists of the Logs page, of the Tests tab and of a test history are whole, and the Summary shows six jobs, failed ones first, with a link to the Jobs tab.
- Under 52rem of the page container (a phone, a tablet) the panels of a frame stand one above the other, every panel shows all it has and only the page scrolls. The kit does it for every `Cell`; a feature never brings the inner scroller back there.

### The last panel reaches the bottom

On every page the main or last panel reaches the bottom of the screen, empty, short or full, and no empty band is left under it (owner rule, 2026-12-20).

- A `Cell` of `size="fill"` has `flex: 1 1 0`, a floor of `--panel-list` and a ceiling of the screen less two controls (`100dvh`). Its body grows with it and scrolls inside, from 52rem of page on.
- The page grows down to it through `.fill-host` (a flex column whose last child grows; `.fill-host > :last-child:not(.cell)`), `.fill-grid` (every `.cell[fill]` of a row grows) and `.fill-last` (a grid whose last row takes the rest, `grid-auto-rows: minmax(min-content, 1fr)`). A row of panels with a collapsible head uses `Row fill`, which stretches its body through `.panel-row.is-fill`. The rules are in `src/ui/parts.css`; `minmax(0, 1fr)` rows stay forbidden (`row-squeeze`).
- Two or more panels in a column: only the last is `fill` or `grow`; the others keep their size. Panels that sit side by side are all of one size, so the row ends together.
- A page whose last element is not a panel (the pull request page) says so in `bottomGapWaivers` of `e2e/pages.ts`, with a reason; the waiver is dropped when the page fills.

### The scroll stays where the reader left it

A click inside a page never moves the page: another attempt, job, view or filter is drawn in place. Another page, and another tab of a run or of a repository, opens at the top; back and forward return to where that page was left (`src/app/scroll.ts`).

- `restoreScroll` keeps one offset per history entry. `scrollIdentity` says which part of the address names a page; a selection in the address (`job`, `retry`, `q`) does not.
- While a part of the page is swapped, `#content-floor` holds the page as long as the reader has scrolled. Without it the page is short for one layout and the browser puts it back at the top, which it does for a focused tab on a page with container queries.
- A strip shows its active tab by moving the strip alone (`revealInline`). `scrollIntoView` also moves the page, so it is only for a click that asks to go somewhere.
- `e2e/keepScroll.e2e.ts` holds the pointer, the arrow keys, another tab and back.

### The heads

- **Every title stands at one height.** `h1.page-title` is as tall as a control, with or without a switch, filters or actions beside it, so the title does not jump from one page of the menu to the next.
- **The page of a thing names it once**, in the path line of the top bar: `vtc > Pull requests > #691`. A name that stands in the path is not written again under it. `HeadBar` (`src/ui/HeadBar.tsx`) puts its state, its facts and what can be done with it beside that name, or in one row under it when there is no room: from 100rem of window, or from 64rem when the name is `short`. The open tab is not in the path; the strip says it. On a phone a long name takes lines of its own above the facts; under a `short` one the facts and the actions share one row while they fit.
- **The head, the tabs and the filters stay in place** while the page scrolls: they are the children of `PageBars`, with one hairline under each row and no gap between them.
- **The filters of a tab and the actions of its page stand at the end of its strip** (`tools` of `SectionTabs`, `AtTabsEnd`), before the switch of its views. With `short` the actions of a page fold to their icons on a phone, so no line holds one button. When the tabs leave no room they take a row of their own, and a tab that reads no filter shows none.
- **Many filters are one button.** From three filters on (two on a phone) `VariablesBar` shows the first one and a **Filters** button: pick what to filter by, then the options, or type to search the options of all of them (`ui/Filters`). What is on stands beside it as a chip that changes it, with Clear; the chips grow to the left, so the row under the pointer does not move. A phone has no room for the chips and counts them in the button. A page with one or two filters folds nothing.
- **The head of a panel is at most two rows.** Up to 48rem the count stays beside the title, and the controls go to a row of their own that starts at the left edge.
- **The arrow of a sorted column of figures comes before its label**, so the label and the figures share the right edge.

`e2e/heads.e2e.ts` holds the height of the titles, the filters of a phone, the head of a panel and the sorted column, and that the runs of every repository are drawn on one line in one width.

### The guard

The bottom-gap check of `e2e/layoutChecks.ts` fails a page whose last panel stops more than `--space-6` above the bottom of the screen while the page itself does not scroll. The double-scroll check fails a page that scrolls while a panel on it scrolls too, from 60rem of content width. The row-overlap check compares the parts of a row that lie in the same layer: an open menu may cover the row it hangs from, and the lines inside the menu are compared with each other. Two checks keep a panel bounded; both use the layout allowlist and carry the rule name `unbounded-panel`.

- `pnpm check:layout` (`scripts/layoutRules.ts`) reads every stylesheet. It flags, in a rule whose subject is `.cell`, `.cell-body`, `.cell-scroll` or `.cell-body-*`: `max-block-size` or `max-height` of `none`, `unset`, `initial` or `revert`; `overflow` visible on a body; a literal `height`, `block-size`, `min-*` or `max-*` over 32rem. A selector that has `:fullscreen` in it is exempt. A deliberate case goes in `scripts/layoutAllowlist.ts` with a reason, which is how the `flow` and `grow` rules in `kit.css` are kept.
- `e2e/layoutChecks.ts` (run on every page, theme and width of the layout audit) measures each visible `.cell`: it is reported when neither the section nor its body has a computed `max-block-size` (from 52rem of page on; under it every panel is as tall as what it holds), when it is taller than `max(60vh, its declared maximum)` (the declared maximum is the body cap plus the head and the border, and counts only up to the size of `l`, so a section a grid row stretches past its body is reported), or when a `flow` panel has no reason. A panel inside `[data-layout-ignore]` is skipped, as for every other check.

## Panel grids

Every grid of panels, cards or stat cells fills its rows at every width: no region of a grid stays blank beside a card, and the cards of a row share one height.

- The primitive is `.fill-grid` (`src/ui/base.css`): a wrapping flex row whose children grow from a basis of `--fill-min` (14rem by default; the feature sets it on its own selector). Each row is as full as the width allows, a short or lone last row grows to take the remaining width, and the children of a row stretch to the tallest. A child with `cell-full` takes a whole row of its own (`flex-basis: 100%`). The hosts are `.repo-grid` (22rem), `.fail-list` (26rem), `.ig-grid` (20rem), `.st-cols` (26rem) and `.masonry` of the shards (26rem). A strip of figures (the stat strip of a pull request, one card) keeps fixed column counts: as many columns as figures, four under a 64rem page container (so seven read four and three), two under 36rem; it is not a grid of panels.
- `repeat(auto-fill | auto-fit, minmax(...))` is not used for panels: an `auto-fill` grid keeps empty tracks and either one leaves a short last row beside a full one. `pnpm check:layout` reports it as `ragged-grid` when the track minimum is 12rem or more; the form grids of Policy and the Settings thresholds are allowlisted with a reason.
- A page that lays its panels in a grid with fixed columns (`.pane-graph.has-detail`, `.pane-failures`) must place a `span="full"` panel itself: `.cell-full` spans every column, so a panel that is meant to sit in the first column says `grid-column: 1` (or `auto`), and the panel after it then lands in the next column instead of under it with an empty band beside it.
- Two layout checks of `e2e/layoutChecks.ts` run on every page, theme and width: `empty-band` reports a row of panels that ends more than 48 px before the content edge while another row reaches it (or a packed row that leaves empty tracks), and `row-height-mismatch` reports panels of one row whose heights differ by more than 8 px, except a row with a sticky panel and a tall panel that ends with the ones stacked beside it.

## Pull request screens

A pull request page answers one question first: can it merge, and if not, why.

- The Overview opens with the merge box (`PrVerdict`, one `Card`): the verdict and one sentence with every blocking reason, beside three condition rows (Checks with the rollup bar, Review, Branch). When checks fail, up to four failing checks follow in the card, each with a link to its run's Failures tab and the diagnosis excerpt (six lines around the focus line) in a box of fixed minimum height.
- The stat strip compares the wall time and cost with the median of up to ten successful runs of the same workflow on the base branch, from the runs the server already holds; each workflow head carries its own delta.
- **A missing measurement is a dimmed field under one card, not a missing field.** The stat strip always has its seven fields. The ones with no telemetry (`quiet` cells) stay in their grid cells as placeholder values, blurred (`filter: blur(2px)`) and at 45% opacity, in a layer that is `aria-hidden`; one raised card (`.pr-stats-lock`) is centred over them and says "Telemetry unavailable", names the missing fields and, when the resource fields are missing, says "Add the sampler step to collect resource usage." beside a "Copy for AI" button (`CopyButton`) that copies `samplerPrompt(repo, missing)`: the two sampler steps, the repository and the sampler guide, for an AI agent to open a pull request. The measured fields keep their real values, un-dimmed, in their own cells. The two groups are subgrids of the strip (`.pr-stats-set`, `.pr-stats-locked`), so the columns line up across them and the strip keeps its seven columns (four under a 64rem page container, two under 36rem); the card sits in the same grid cell as the placeholders, so it never changes the geometry between states beyond its own height. Nothing animates.
- Below, the description (Markdown through the help parser: no raw HTML, only http(s) links, `#123` linked to the issues) and Workflows sit beside Details (labels, size, timing, reviewers, closed issues) and Top findings. The page scrolls and each panel is whole; the description and Top findings are `grow`, so both columns end together, at least at the bottom of the screen.
- **Tests** (`PrTests`) stands under Workflows when a run of the latest commit has test reports, or when its workflow had them before. Without any there is no panel, not an empty one. Each tool of each run is a section in the form of a workflow: its state, the counts that decide a review as badges, the base it is compared with, one `Note` for each thing that may be missing, and its tests, new failures first: six of them, the next ones up to 50 behind one row, and a count of the others. What does not decide (added, removed, flaky before too) is one muted line, which ends with the link to the comparison of the run, where every list is whole. A row opens its test there.
- **That panel does not push what somebody reads.** The description keeps its skeleton until the server has said which runs have test reports, 2.5 s at most, so both come in one step. Only when the server cannot tell by then does the panel come in later.
- **Everything that can be opened says so.** Each workflow has an "Open pipeline" button, and each job row ends with a chevron, or with the external mark when the check lives in another app. A job in Workflows, and a finding on a job, open the run's Timeline with the job selected; the timeline scrolls the selected row into view. A check whose run this server does not follow still opens here.
- **Pipeline** is a tab, with the runs of the latest commit as its count. On the left the runs of the branch by commit, the latest first: one run for each workflow (the newest that was not cancelled or skipped), what needs a look first, and the others behind "Show n other runs". The latest commit and the one with the selected run are open. On the right the Timeline of the selected run, the same component as on the run page, under the name of the run and with "Open run". The address keeps the run (`?tab=pipeline&run=`), and a job opens the run page with that job.
- **A latest commit without CI is said, not hidden.** Checks reads "No CI run on this commit", as a warning, and counts the checks of other apps apart, so a check of a bot never looks like a green pipeline. Workflows says why (a conflict, or the usual causes) and has one primary button, "Open last pipeline". The stat strip is not drawn, because there is nothing to measure.
- The header actions take review and merge actions as children of `PrHeaderActions`, before "Open on GitHub".
- Files changed is a two-pane split: a file tree (WAI-ARIA tree, a filter, status glyph and +/- per file) beside the diffs in tree order, each pane scrolling on its own with sticky file headers. A click scrolls to the diff; the active file follows the scroll. Under a 52rem panel the tree opens in a drawer from a "Files" button. Panel controls (Files, Collapse all) sit in the panel header, never in a toolbar row inside the body.
- The list grids give the title `minmax(0, 1fr)`, the repository at most 11rem, Updated 5.5rem and Checks 13rem; the checks cell is one line of bar and count, plus one clipped line naming failing required checks.

## Alerting rules

A rule is a row of three columns: the id (4.5rem, monospace), the text (`1fr`: title and state, a summary of at most `--measure`, the parameters) and the actions (`auto`: the YAML snippet toggle, aligned to the end), with `--space-4` between columns. The snippet opens under the text and the actions, across the last two columns. Under 40rem the row is one column: id, text, then the toggle at the end. Under the text sit the strip of the last runs with its sentence (`EffectBox`) and what can be done with the row; the switch is part of the state. A form of a rule or a sink is a `Dialog` with its preview at the end, so nothing under it moves.

## Settings tabs

- Cards in a Settings tab never scroll inside: each is `size="grow"`, or `flow` with a reason, so the page scrolls and no content is clipped.
- Detectors is a `.fill-grid` of one card per detector (`--fill-min` 21rem, three across on a wide screen, one on a phone). A card carries the name, the category and the id, an icon-less switch (`hideLabel` keeps its name for assistive tech), one sentence on what it flags, a strip of the last 30 finished runs with what it says about each (`EffectBox`, and `DraftBox` while a number is typed), its thresholds in one column with a name in words, the unit, the usual range and the default, and `Reset detector`. A number that does nothing for a detector is not shown. Cards of a row share a height; the save bar stays sticky under the grid.
- Extensions is two `grow` cards: what is installed (one row per extension: name, version, state, what it adds, its problems with file and line, what it did) and `Write one`, a template to copy. 3 to 2 from 68.75rem, one column below.
- Display is three cards side by side (`.st-cols`, `--fill-min` 21rem: three columns from about 72rem, two, then one). A stepped card was rejected: Appearance, Time and numbers and Dashboard are independent groups read at a glance, a step hides two of them, and the three together fit one screen at 1440. The shortest card keeps blank space under its rows rather than breaking the equal row height.
- Integrations cards carry the brand mark of the tool (`features/integrations/Brand.tsx`): inline monochrome SVG on `currentColor`, `role="img"` with the brand as its name. Marks come from Simple Icons (CC0: GitHub, Model Context Protocol, PagerDuty, Opsgenie) and Phosphor (MIT: Slack, Microsoft Teams); a sink kind with no brand (webhook, generic, incident.io) and the concepts with no brand (clients, tools, run data source, the sinks summary) use the kit icons. The marks identify the integration and imply no endorsement.
- A card subtitle sits under its badge and wraps to two lines (`line-clamp`) instead of ending in an ellipsis on one.

## Home panels

Home answers one question per tab: what needs me now (Overview), how did it go over time (Trends), which repository needs a look (Health), how do the runs split (Breakdown). Each tab fits one screen; Dashboard is a [board of panels](#a-board-of-panels), and Extensions is what the operator added.

- **Every tab is a frame** (`.panel-frame.hm-frame`). Overview and Trends are two equal columns; Health and Breakdown are a list of seven parts beside two charts of five, stacked, and the list ends where the second chart ends. A list of six rows or fewer stands over the charts in the whole width instead (`isShort`): beside them it would leave its column empty. A plot is never under 4.5rem, so a window of 1366 by 625 shows every panel. On a phone or a tablet the panels stand one above the other, the list first.
- **One message, once.** A range without a run says so in one panel that takes the whole tab, not in each of its panels. The same panel says that nothing could be read, with a way to try again: a list that failed is never shown as an empty one (`joinLists`). When only some repositories could not be read, one line over the figures names them, two and a count when there are many.
- **The figures** are one row of four `Stat` cards, each with its small chart in the color of its measure, and a strip of four without one. A card whose trend has no value yet keeps the room of the chart with its baseline (`Stat`, `spark`), so the row has one shape from the first paint.
- **A list shows as many rows as its panel has room for** (`useRowRoom`, `fitRows`) and its last line says how many are left and leads to them (`MoreLine`): with 1,000 repositories Home draws a screen of rows, not 1,000. On a narrow page the number is fixed: eight, and six for what needs attention.
- **Needs attention** (`attention.ts`) is one row for each workflow and branch with a failure in the range, not one per run: what still fails first, the default branch before the others, then what has passed since. Its state says how many failed in a row and since when, counted over every run the page holds. Cancelled and skipped runs neither break a row of failures nor end it. At most 25 rows, which scroll in the panel; the rest is on Failures.
- **Health by repository** (`HealthTable`) is one line for each repository: name, why it has its health, runs, failed in 24 h, passed in 7 d, median, the last 20 runs and the age of the last run, which leads to it. The order is `homeHealth`: what is failing, red for longest first, then what needs attention, both as the Repositories page orders them; then the one that ran last, repositories that never ran at the end. Columns fold by the panel (`hm-body`), not by the page: median and the last runs from 35rem, runs from 44rem, why from 54rem. In that column the name of the workflow is cut before what happened to it.
- **Slow and fragile** draws every repository of a small fleet. Of a large one it draws the sixty where a long duration and many failures meet, and says so beside the title.
- **Runs by workflow** says how the runs ended, all of them in one bar and then one bar for each workflow, on one scale from failed to running, the workflow with most failures first. Two rings said the same with less.
- **When runs start** (`rhythm.ts`) counts whole weeks only, so no weekday is there more often than another. The panel is not there at all when it would mislead: a range shorter than a week, fewer than 50 runs, or a repository whose list was cut off (50 runs are read for each) inside the week.
- **Run duration distribution** (`durationBins`) uses one round width for every span, more spans the more runs there are, and one open span at the end when the slowest 2% are far from the rest.
- Every table on Home is `.hm-table`: `table-layout: fixed`, `--dt-pad` of `--space-2`, rows of `--row-height`, figures right-aligned in `--text-meta` with tabular numerals, the last column on the padding of the panel. The first column takes what is left.
- A name, title or branch is a `ClipLink` (`src/ui/ClipLink.tsx`), one anchor that ends in an ellipsis and shows the full text in the kit tooltip on hover and on keyboard focus, only when it was cut (`whenCut` of `Tooltip`) or when the tip says more than the text; in a panel narrower than 26rem the title of a run wraps instead. The native `title` attribute is not used. A repository of the chosen organization drops its owner (`shortRepo`), and its picture: the same one on every row says nothing (`RepoMark`).
- The runs of the fleet are read and summed once for the whole page (`useFleetView`), and `Held` gives every panel the same skeleton and error.
- The Dashboard tab (`Dashboard.tsx`) is a chunk of its own, fetched when the pointer or the focus reaches the switch, and the only place with a repository as a card (`RepoSummary`). The two stylesheets that other pages share (`run/parts.css`, `runs/runs.css`) stay with the page, in the first chunk: rules of `run.css` have the same weight and count on coming after them.

### A board of panels

The Dashboard tab is a board (`src/features/board`): panels side by side that always fill the room there is, without a gap, an overlap or a scroll of the page.

- **The board is a tree of splits** (`src/lib/board.ts`), like the panes of an editor: a row or a column of parts, each a panel or another split, with sizes that are shares of one. So every change leaves a full board. At most 24 panels, six splits deep.
- **The layout is computed, never read back** (`src/lib/boardLayout.ts`): the tree, the size of the board and the least room of each kind of panel give whole pixels. The stage (`stage.ts`) writes them into the styles of the panes; React hears of it only when the board itself is another one.
- **The least room** is 9 by 4.75rem for a figure, 16 by 8 for a chart and 15 by 7 for a list. A panel in a small place shows less: the toolbar, the link, the count and the `i` leave its head one after the other, and a figure gives up its small chart, then its line of text. A title wraps; it is never cut.
- **The line between two panels** can be pulled at any time, by mouse and by touch. It rests at halves, thirds and quarters (within 8px; Alt lets it stop anywhere), a double click makes both sides even, and Escape puts it back. While it is pulled a chart stretches what it has drawn, and it draws itself anew when the pointer rests (`src/lib/hold.ts`).
- **Maximise** covers the board with one panel until Escape or Restore; a double click on its head does the same. **Minimise** leaves a bar with its name. A panel that is covered or minimised asks for no data (`Activity`).
- **Under 52rem of width the board is one column**, two figures to a row, and only the page scrolls.
- **A panel of a page is a panel of a board** through its place (`PanelPlaceProvider`): the `Cell` or `Stat` in it takes the name of the place, fills it, names the repository it is held to, and its menu starts with what the board does with it. A component that draws several panels draws the one that is meant. `HeldRepoProvider` lets every hook inside answer for that one repository.
- **The catalogue** (`catalog.ts`) names every panel and the question it answers; `boardParts` in `src/app/pages.ts` holds the code that draws them, one piece for each page they come from.
- An age in a narrow column is `Age` (`5m`, `3h`, `2d` in a `time` element, spelled out for a screen reader).

## Repository and fleet panels

Every panel of a repository page and of a fleet page follows the panel contract above, and every row is one line.

- Sizes. A page-primary list or form (fleet and repository Runs, Audit events, Policy rules, the Access bindings editor, Alert thresholds, a local directory's runs) is `flow` with a reason, so the page scrolls and a sticky head sticks to the page. Fleet and repository Pull requests, and the Files changed panel of a pull request, are `fill`: they reach the bottom of the screen, empty or not, and scroll inside. The description of a pull request and its Top findings are `grow`, its Workflows, Tests and Details `flow` (bounded lists); everything else is the default `l`. Panels that share a grid row share a size, so a row never stretches one past its own cap.
- A preview panel shows a fixed number of rows and links to the page that lists them all.
- **The Overview of a repository fits the screen.** Eight figures, then Recent runs and Needs attention side by side, on the lines of the figures: three columns to one from 84rem, two to two below. Both are `fill`, so each scrolls in its panel: up to 20 runs and 12 concerns, 8 and 5 under 64rem of window, where the page scrolls. Needs attention (`concernsOf`) names what still fails, then the workflows whose newer runs take at least 10% and 10 seconds longer, then what has passed since. The charts are in Trends and nowhere else.
- **Trends of a repository is one bar and one view.** The bar holds the count of runs, the comparison with the period before and the view: Charts, Workflows, Health, Jobs, Runners, Queue, and Extensions while one adds a panel. The figures of the Overview are not repeated. The six charts are a grid of three by two that fits a window of 1366 by 625; a chart there is never under 4.5rem of plot. The tables fill their view with one line per row, and the figures have fixed columns, so every bar of a table has one scale.
- **The runs by workflow are a list with the open workflow beside it**, its runs or its file, from 60rem of window. Under that the page shows one of the two, with `All workflows` to go back.
- A table whose columns cannot fold into a stacked card (Access providers, bindings and people, Policy rules) is `sticky="wide"`: its head is pinned while the page container is wider than 56rem, and below that the table scrolls sideways inside its own wrapper (`.is-sticky-wide`, `parts.css`) and the head scrolls with it. A plain `sticky` table lets the table overflow its wrapper, so it must fit at every width where it is used.
- A table in a capped panel is `sticky` so its head stays, and sits first in the body so nothing scrolls above it. The sticky head only works when the table is the first child of the cell body (or of `.tr-slot` on Trends, which has its own rule).
- One-line rows are a `.ln-table` (`src/features/bounded.css`: `table-layout: fixed`, `--row-height` rows, `--dt-pad` of `--space-2`, figures in `--text-meta`). `RunLines` (`src/features/runs/RunLines.tsx`) is the runs table in that form. Optional columns drop by the page container: Duration below 40rem, Findings below 48rem, Workflow below 72rem. With `branch` it also names the branch from 60rem of the panel, or from 44rem without the workflow (`workflow={false}`, for a list whose rows all have the same one). Group rows (`.dt-group`) head a section inside one table.
- Text is clipped with an ellipsis and the full text opens in the kit tooltip: `ClipLink` for a link, `ClipText` (`src/features/fleet/ClipText.tsx`) for plain text, `tabbable={false}` inside a link or a button. The native `title` attribute is not used for text; a plain cell with an explanation uses `Tip`.
- A grid that holds a table or a code block (`.al-sections`, `.al-section`, the `.collapse` of a YAML snippet) declares `grid-template-columns: minmax(0, 1fr)`. An implicit `auto` column takes the widest min-content of its items (the 520 px of a YAML line), so the whole section grows past its panel; `minmax(0, 1fr)` pins the track to the panel and the table or the code scrolls inside its own box.
- A log row keeps the count of hidden lines (`(+6 lines)`) as its own `lg-more` item beside the ellipsized first line (`lg-first`), never inside it, so the count is always shown and is not a child that sticks out of a clipped parent.
- A list inside a card that has other content (the followed repositories of Settings, the sources of an integration) takes the class `bound-list`: `--panel-max-s` tall, scrolling inside.
- An insight is a one-line row (severity, detector, title, yield) that opens in place to what happened, the evidence, why it matters and the fix. The first one is open; the rest are closed. The list keeps `scroll` (a stable scrollbar gutter) because opening a row can push its body past the cap, and the rows must not move sideways when the scrollbar appears.
- Two panels in one row share the row height (grid stretch, no `align-items: start`); the shorter one keeps its rows at the top and does not stretch its content.
- Settings cards sit in a fill grid with a 26rem minimum (`.st-cols`) and share the height of their row, so the cards of a row end together; a short last row grows to the full width. A card that sits alone in the panel, outside a grid, is at most `--st-card-max` (48rem) wide.

## Fleet pages

Insights, Failures, Logs, Repositories and Pull requests answer for every followed repository as soon as they open. None of them asks for a repository first.

- **One shape.** The head carries the filters of the bar (repository, workflow) and the actions; four figures say how things stand; one main list under them says what to do about it. Where there is room for lists (`useRoomForLists`) the list and what stands beside it are a frame and scroll inside; without it the page scrolls and the list is cut to its first rows with a button for more.
- **Filters of one page live in its address** after the hash (`useHashQuery`): `#/insights?severity=high&new=1`. A link, a saved bookmark and the back button keep them, and a change replaces the address without moving the page.
- **A chart is a filter.** A bar of `RankBars` with `onPick` narrows the page and shows itself as pressed; the others go pale and keep their value, so the reader can still compare. A chart is not narrowed by the filter it sets.
- **Coverage is said, never hidden** (`ReadMore`): how many runs of the window were read, and a button for the next ones. Reading costs GitHub requests, so it never starts on its own; when GitHub holds them the button is off and the sentence says until when.
- **A tile is a filter too.** Failed runs, Red now and Flaky failures link to the page with that filter set. A filter that no control in the panel head shows stands as a chip over the list, with a button to remove it.
- **The kinds of failure keep one colour each** (`failKindColor`), the ones a job of that kind has elsewhere: tests, build and lint as in the timeline of a run. Neutral grey is for what nobody can blame on a kind: other causes and runs not read yet.
- **CSV** (`saveCsv`) and **Copy all for AI** take the list as it is filtered.

| Page: panel | Size | Behaviour |
|---|---|---|
| Insights: By impact | `fill`; `grow` without room | the ranked list, 50 rows at a time in a frame and 14 without room; the row of a list of several repositories names its repository and mounts its details when it is first opened |
| Insights: Savings by detector, Savings by repository | `fill` | two halves of the side column, at most eight bars each and a line for the rest; without room `m` and `grow` |
| Failures: Causes, Failed runs | `fill`; `grow` without room | one panel with a switch, so the rows of both have the same columns: kind, repository, what failed, how often or when. 50 rows at a time in a frame, 14 without room, 300 at most |
| Failures: Over time | `fill`; `m` without room | failed runs stacked by kind and day, or a grid of weekday by hour whose cells filter the page |
| Logs: Matching lines over time | `l` | the histogram of the query, above the frame |
| Logs: Fields, Lines | `fill`; `grow` without room | the same two panels in a repository and in the fleet. The fleet opens with `level:error`, names the repository of a line without its owner and puts the day before the clock when the lines span more than one |
| Failures: What fails most | `fill`; `grow` without room | at most eight bars for jobs, steps or tests; the panel's table has the rest |
| Repositories: Followed repositories | `fill`; `grow` without room | one row for each repository, 100 at a time in a frame and 20 without room, 300 at most. The number of runs has a column of its own and the bars of every row stand on the same slots (`RunBars`), so two rows can be compared; what is running is said under the bars. Under 61rem the trend goes, under 52rem a row is a card |
| Repositories: Runs over time, Slow and fragile | `fill`; `m` and `grow` without room | beside the list from 84rem, else in one row under it. `Slow and fragile` (`Scatter` with `named`) needs three repositories to compare; one or two show the duration over time instead. Neither is narrowed by the filters of the list |

## The menu and the tabs

A menu is read many times a day, so it is short, it names questions and it never moves.

- **At most ten entries**: Home, then three groups with a name and a line between them, and nothing to fold (`navGroups`, `src/shell/nav.ts`; a test fails on the eleventh). The menu is a card that floats beside the page, with a second card under it for the requests left on GitHub and the account. It has one width that nobody has to drag; on a low window its rows get lower, so the whole menu shows without a scroll.
- **Only what the reader chose is added to it**: the runs they follow, under **Following**, with a ring that fills and the result once it ends. The runs that go on and what failed are counts beside Runs and Failures, never lists: with 1,000 repositories a list in the menu is noise. A new page is first a view of the entry that answers the same question: Runs (CI, Local), Tests (Browser, Flaky, Profile, Interface), Performance (Trends, Queue, Cost, Delivery, Tuning).
- **The views of an entry are a switch beside the title** (`PageViews`, fed by `navSwitchOf`). The title is the name of the entry and neither moves when the view changes (`e2e/menu.e2e.ts`). A repository picked on one view stays picked on the next one that can show it. A page with views of its own (Home) passes `views` to `Page`, so every head has the same shape: title, switch, filters, and the actions at the end.
- **A view is still a page.** It keeps its address, its help and its breadcrumb, and the command palette lists it under its full name (`label`, "Queue time"). The switch uses the short one (`short`, "Queue").
- **A count in the menu asks for attention now**: the runs in progress and the failures. A total that is only information (repositories, open pull requests, findings) belongs on its page.
- **At most seven tabs on a page.** Views of the same thing are one tab with a switch at the end of the strip (`SectionTabs`): the pipeline of a run as a canvas or a timeline; the jobs of a run as a list, shards or the workflow file; the runs of a repository, all of them or by workflow; the pages of a Settings tab. The strip has one height with and without a switch, so the panel under it does not move. On a narrow page the switch goes under the strip.
- **A switch without room is a picker.** When the segments no longer fit, `Segmented` and `SectionNav` give way to the `Picker` of the kit with the chosen one on its button, so the list looks and works like every other one (`SegmentHost`). No option is cut off, and no native select stands outside a form.

## Names and click targets

- The browser tab says `> ~/mitoshi` on every page, never the name of the page. A screen reader hears the name of the page when it changes, from the breadcrumb.
- One name per concept. A list of workflow runs is **Runs** everywhere (the sidebar item, the repository tab, the page title, the breadcrumb, the help). The jobs of one run and what waits for what are its **Pipeline**, a tab of the run page with two views: **Canvas** (a box for each job, a line to each one it waits for) and **Timeline** (a bar for each job on one axis). The slowest workflows of the home are Slowest workflows, not pipelines. The route ids are `runs` (repository tab and page) and `graph` (run tab); `#/pipelines`, `#/r/<repo>/pipelines` and `?tab=pipeline` still open the same screens and the address is rewritten to the new one (`canonicalHash` in `src/app/route.ts`).
- A row with one destination is one click target. The primary link of a table row or a list item takes the class `row-link`: its `::after` stretches over the row (`inset: 0`, the row is `position: relative`), the row takes the `--sunken` hover and the keyboard ring is drawn on the stretched box. The link stays a real anchor, so a middle click, a copy of the address and a screen reader still work. Buttons, other links, labels and inputs inside the row stay above it (`--z-float`) and keep their own click. A pinned table head is one layer higher (`--z-lift`), so none of them shows through it while the rows go by.
- A row that holds several destinations (the runs of a failure cause) or whose link is already the whole row has no `row-link`. `pnpm check:layout` lists every keyed `<tr>` or `<li>` with an in-app link and no `row-link`; an exception needs an entry with a reason in `scripts/rowAllowlist.ts`.
- A breadcrumb that would link to the page already open has no link (`crumbsOf`).
- A link to the provider says **Open on GitHub**, visible text and name alike, on the run, the repository, the artifacts, the workflow file and a job.
- A time written as "3 h ago" is a `RelativeTime`: its tooltip gives the local time and the UTC time, to the second (`absoluteTime`). A bare relative time is a defect.
- A figure tile that has a page behind it takes `drill={{ to, label }}` on `Stat`: the value becomes the stretched `row-link` of the tile, and the head, the info tip and the menu stay clickable above it. Home drills In flight to the running runs, Failure rate to Failures and Estimated cost to CI cost.
- Every figure tile, in the top row and in the supporting strip alike, sets its value in `--text-display` with tabular figures; a tile never has a smaller primary value because it sits in a strip. A drilled value takes the ink of its tone, is not underlined at rest, and underlines while its tile is hovered or the link has the keyboard focus.
- The status and the search of a runs list live in the address (`#/runs?status=running&q=deploy`, `#/r/<repo>/runs?...`), read through `useRunsFilter`, so a link opens the list already filtered and the back button keeps it. The search text is held in the component too, so typing never waits for the page to catch up with the address.
- An address that names no page opens the Not found page (`#/nowhere`, an unknown repository tab, a malformed run link) with the path that was asked for and the way back; `#/pulls` and `#/audit` stay aliases of `prs` and `settings/audit`. A visually hidden polite status says the name of the page on each navigation.
- The sidebar gives each entry an icon of its own (a test fails on a repeat) so the rail reads by shape, and the collapsed rail shows the label and the count in a tooltip on hover and on focus. A link is named by its text, never by an `aria-label` that replaces it.
- A control whose chunk loads on first use (`lazyTrigger`) hands the keyboard focus and the open to the real trigger with a real click, so the first keyboard open puts the focus in the list like any later one (`e2e/lazyFocus.e2e.ts`).
- A list the ranking can interleave (the command palette) keys each section by its first row, never by the group name (`paletteSectionKey`); a group that comes back twice with one key leaves rows of an earlier query on screen (`e2e/palette.e2e.ts`).
- **One tooltip.** `Tooltip` and `Tip` only keep their words; one layer draws the one that is open (`TooltipLayer`), so a row costs its words and nothing else. A screen reader gets them from `aria-description` on the element itself, never from hidden text beside it. A tooltip names or explains, it never holds the only way to do something.
- **The right button offers what can be done with the thing under it** (`src/features/context`): open, open on GitHub, copy as text for an agent, filter, run again. It adds no action that has no button elsewhere, and a text that is selected, a field and a link of the browser keep the menu of the browser.
- **An action that was refused says why** in the corner of the page (`Toast`), in the words of the server, and the button is back as it was. Nothing fails in silence.
- A label is the click target of its control: it wraps the control or names it with `htmlFor`, and the control keeps its own box. A settings row whose control is a picker is one `<label>` (`Row` with `opens`), so a click on the name or the hint opens the list.
- A control that cannot act in the demo (ending a session) is disabled with a tooltip that says why, never left to fail on click.

## Run panels

The run page and the Logs page follow the panel contract above: every `Cell` has a size, and the list or chart inside it never sets the height of the panel.

| Panel | Size | What holds the height |
| --- | --- | --- |
| Summary: Jobs, Top insights | `fill`; `grow` without room under the figures | a frame under the figures: each scrolls inside, Jobs under its sticky header. Without room the page scrolls: Jobs shows six rows, failed jobs first, and links to the Jobs tab; Top insights shows six rows (`LIST_ROWS`) and `seeAll` opens the Insights tab |
| Jobs tab: the list, and Steps, Logs or Tests of the open job | `fill` | a frame of two columns, 2 to 3; the kit body of each scrolls and the headers stay |
| Jobs tab: footprint | in the Steps panel | the chart is 200 px at any width and stands beside the steps from 64rem of the panel, above them below that |
| Jobs tab, Timeline: the rows, and the open job beside them | `fill` | `.tl-scroll` holds the job rows and a sticky axis; the legend and the keys stay under it. The job detail is a column of 18 to 24rem whose body scrolls |
| Failures: why it failed, and the log | `fill` | a frame of two columns, 2 to 3; an excerpt is cut at 12rem. While the page asks what failed, and when that could not be read, the panel says so |
| A log | fills its panel | `.log-scroll` scrolls the lines under the toolbar, which stays in view |
| Compare, Workflow file, Artifacts | `fill` | the table or the file scrolls inside |
| Insights, Shards | `flow`, `grow` | the page scrolls and every card is whole |
| Logs: Fields, Lines | `fill`; `grow` without room under the chart | a frame of 16rem and the rest. Without room the page scrolls and both lists are whole; on a phone Fields keeps to 22rem, so the lines stay near |

- **One scroller per panel.** The kit body is the scroller. A feature adds an inner scroller only when part of the body must stay in view (the Timeline legend, the log toolbar), and then the inner scroller takes what the panel leaves it. A feature never ties a panel to the screen: a frame does that.
- **A summary row is a brief row, not a card.** Top insights is `InsightBrief`: severity, the title cut to one line, and the saving (`saves ~12 min`), in rows of `--control-height` under a header row. The sentence of the finding is the row's kit tooltip; the full card (comparison bars, the fix, the details) lives on the Insights tab, where each group shows three cards and a `Show N more` button.
- **Job detail facts and controls.** Wall and queue time always show. CPU and memory show when the sampler measured the job; otherwise one quiet kit `Note` (`CPU and memory are not measured for this job: the sampler step is not on it.`, with a link to the sampler docs) takes the place of the two empty cells. The controls are one row: the Steps and Findings switch at the start, the Logs and Diagnosis links at the end; the row wraps only when the column is too narrow for both, and a lone link that wraps sits at the start.
- **No native title.** A cut job name, step, finding, link or log line shows its full text in the kit `Tooltip` (focus and hover, 600 ms, one at a time), and the dot, the ratio flag and the saturation badge use the kit `Tip` or an accessible name. The `title` of `PanelHead`, `StatusIcon` and `Badge` is the kit's own and is not touched here.
- **A chart has a fixed height.** The footprint chart is measured for its width (`useElementSize`) and drawn 200 px tall, so it does not grow with its column. The job grid takes two columns (steps and a 26rem chart) from 64rem of its panel, one column below.
- **Run title.** The run title is cut at two lines; the kit tooltip carries the whole title when it is long.
- **Run header.** The title block (status icon, title and the meta line below it) keeps at least 26rem (`.run-title`, `flex: 1 1 26rem`); when the actions do not fit beside it they wrap to a second row under the title instead of squeezing it. What the analysis is based on (the Data jobs, history and samples marker) is said on the Insights tab, beside the figure it explains, not on the head of every tab. The actions are Open on GitHub and Results for AI, always visible, and one More menu (`Popover` with `Menu`) that holds Cancel run while the run goes and Run workflow when the run names its file; a finished run keeps Rerun beside the menu. The menu closes before the confirmation dialog opens.
- **A finding is a card.** Each finding of the Insights tab is its own card: `--raised` background, 1 px `--line`, `--radius-card`, `--space-4` padding, and `--space-3` between cards (`.insight-list`).

## End-to-end tests

The Tests tab of a run, the page `#/tests` and the history of one test, for a browser suite and for every other stack. The first screen answers three questions in this order: what broke, is it new, where do I look.

| Panel | Size | What holds the height |
| --- | --- | --- |
| Run, Tests tab: What broke, Changes, Specs (or Packages, Classes, Files), All tests, each beside the open test | `fill`, 2 to 3; under 52rem of page the list is whole and the page scrolls | each side scrolls in its own body; the figures, the note and one row with the views, the search and the filters stay above them |
| Run, Tests tab, Live: Specs so far, Machines | `fill`; on a window under 64rem by 44rem Machines is `grow`, and so is Specs so far when the window is wider than 60rem | both keep one size while results arrive. Without room the page scrolls: up to 60rem of width the specs stay a box of constant height that scrolls inside, and Machines ends the page |
| One test: Error, Steps, Screenshots and video, Attempt details | `flow`, each with its reason | the side of the test scrolls under its head and its attempts; each panel is as tall as its content and the last one of a column takes the height that is left |
| One test: Screenshot comparison | `flow` for one comparison, `l` for more | one comparison is never cut; several scroll in the kit body |
| Replay of a test: Page, Steps, Details | `fill` | the page is as large as its panel allows; the lists scroll in the kit body. On a window under 80rem by 50rem Steps is a tab of Details; in a page under 52rem Page stands over Details, which is never lower than 24rem, so a phone scrolls the page |
| `#/tests`, Overview: five charts over time and the flaky tests by band | `m`, chart body | a chart fills its body; three beside each other from 72rem of page, two from 52rem |
| `#/tests`, Overview: suites, failing tests, errors, slowest tests | `grow` | five rows and `All N`; two beside each other from 52rem, and a last one without a neighbour has the whole width; they end the page |
| `#/tests` and a repository: the list of a section, or the tests of one error | `fill`, list body | the kit body scrolls and `Show N more` asks for the next page of the server |
| Test history: results, projects | `fill`; the strip `flow` | a frame under the head and the figures: the strip over the projects beside the results, which scroll. A test of one project has no projects to compare: its strip has the whole width over the results, or stands beside them on a window under 46rem of height. Under 52rem the page scrolls and both lists are whole |
| Run, Tests tab: Changes | as the other views of the tab | each list folds behind its title and shows 25 tests at a time; one with more than 10 starts folded, except the new failures |

- **The Tests tab is always there.** A run without a report says how to add one, so the tab does not come and go while a run is read. A run with several sources (each stack, the live results, the tests as each job told them) gets one `Segmented` at the end of the tab strip of the run (`AtTabsEnd`), so it costs no row; with one source there is no switch. With several stacks the first choice is All, and the tab opens on it.
- **Every stack has the same page, in its own words.** What holds a test is a spec only for Playwright, Cypress, WebdriverIO and RSpec: a package for Go, a class for .NET and Java, a file for pytest and Vitest. `stacks.json` has the names and the words, and a Go test holds it to the table of the server. Several stacks with different words say Groups, and the line under each test starts with its stack. A package or a class is named without the start that all of them share; a file is named whole.
- **A test is read the same way in every list.** The first line has its result, its name, its marks, a sign for pictures and its time; the second says where it belongs (suite, file, project) and how many attempts it took; a failure adds the first words of its error. What is true of every test of a list, such as a matrix that runs each one on several machines, is told once in the note above and not on each row. The tooltip of a row speaks only when the row had to cut its name or its place.
- **A run of 50,000 tests opens like a small one.** The page holds the 5,000 tests that tell most, failures first, while the figures and the files count all. The Tests view of such a run asks the server for each filter, a pause of 250 ms after the last key, and shows 300 rows at most with the count of the rest; a cause counts the tests that are not listed. Each view keeps the page under 20,000 elements (`e2e/anyStack.e2e.ts`).
- **The past of a test is one strip.** A column is a run, the newest at the end: its height is the duration, its colour and the sign under it the result, a line crosses at the median and a flag marks the first of the present failures. The newest 60 always fit, also on a phone, so the last one is never out of sight; the list has the others. Runs in which the test never ran have no duration and no scale. The page reads no time range, so the top bar offers none.
- **A quarantined failure is there and is not red.** It has the mark Quarantined and the failed icon in the quiet colour, and the Failed figure is red only when another test failed. Once the quarantine ended the mark says so in amber and the failure is red again.
- **A run that goes shows what came so far.** When a sampler follows its browser suite, the tab opens on Live: four figures that say `so far`, the specs that ended, and the machines. It never says that all passed. Failed is the first choice of the list when a test failed, and All shows every spec. The tab moves to the report once the run ended and its report is read; a reader who watched keeps the live list as `While it ran`, where a test opens in the report when that has it, and a run that left no report keeps it as the only one.
- **A result that arrives moves nothing.** The two panels keep their size from the first spec to the last, a machine is a row of constant height whatever it says, the text under a figure fits one line at 390, and running times have figures of one width. A spec goes on top of the list, and the browser holds what the reader has in view; only the group of a spec may be its anchor (`overflow-anchor`), because it gives up an anchor inside a row. When the report of a machine arrives its rows stay where they are: a test only becomes a link.
- **A long suite keeps the page light.** The live list starts with 100 rows of specs and tests, and a button adds 100. Rows that arrive later push none off its end. The page never holds more than 500 of them and 200 machines, and one line counts what is not listed. It takes what the machines send at most once a second, however many there are, and draws only the rows that changed.
- **A machine says what it does, or why nothing shows.** The spec at work and since when; `No result yet, they may come all at once` for a runner that tells its specs at the end; `Waiting for the next spec`; `Suite ended, no report yet`; `Its report is here`; no more than `Suite ended` once the report of the whole run is here, because that one names the shards it lacks; `Last heard 4 min ago` after two minutes of silence; `Job ended before its suite`; `Not heard from yet` for a shard without a word. The words fit beside the counts on a phone. It never says that nothing runs when it cannot know. A machine that went quiet counts neither as one at work nor as a spec that runs.
- **What broke comes first.** The tab opens on What broke when a test failed and on Specs when none did. A cause with one test is that test with its error under it; one that broke several names the error once, with its age and its count, over their rows. New failures come before known ones, failures before flaky tests, and a quarantined failure last, in every view. A file or a package opens its tests under its row; the first is open, and so are the few that a filter leaves. The four figures are the first filter: each lists its tests, and pressed again it lists all of them. Work by machine, the copy for an agent and the CSV are in the menu at the end of the row.
- **One row stands over a list** (`ListBar`): the ways to read it, the search, the filters behind one button (`ui/Filters`) and a menu with the rest. From 96rem of window what is on stands beside the button as chips; under that the button counts it. The row never takes a second line: a phone has the search behind a button, and gives up the count of what is left and Clear, which the filters have too.
- **A test opens beside its list.** From 72rem of window the list keeps its place and its scroll, and the first failure is open from the start, so its error and its picture need no click. Under that the test covers the list from the side, and Escape gives the list back as it was. The address takes `test` and `retry`, so a link opens the same attempt. It opens on the last failed attempt, where the evidence is. The head says since when the test fails, how often it did and its newest results, one mark each. `j` and `k` go to the next and the previous failure of the list on screen; they are off while typing or in a dialog.
- **A test draws only the panels it can fill.** With steps, Error and Steps stand on the left and Screenshots and video over Attempt details on the right, 4 to 3. Without steps (Cypress, a JUnit file) there is no Steps panel: Error over Attempt details on the left, and the pictures get the wider column, up to 48rem. Each column is one element, so its panels stack and no panel stands beside a hole. An error of more than 40 lines, or one without pictures, has the whole width. The widths are those of the side the test has, not of the page. Under 50rem there is one column in the order error, pictures, steps, details, and from 36rem the pictures stand beside the error. What the tool never reports is one line at the end of Attempt details, not a row of `n/a`; a fact that only another attempt has stays, as `n/a`.
- **An attempt is named after what tells it apart.** That is its number, or the machine when the test ran on several; a machine that retried has the number beside it. The attempts are one row that scrolls sideways, a name past 24rem is cut there, and Attempt details has it whole. A test with one attempt has no such row. The details claim only what holds for the machine of the attempt.
- **The error is whole.** Its panel has no cap, because the code frame is what the reader came for. Only a text of more than 60 lines starts with its first 30 and a button for the rest. The calls stand behind Stack trace, also when the tool wrote them into the message.
- **Steps are folded.** A step with others inside is a button with their count and `aria-expanded`. At the start only the way to the first step that failed is open, so the list is short; it has no scroll of its own, and `Go to the failed step` stands in its head when more than eight rows come before that step. As the list gets narrower it drops the start of a step (34rem) and then its bar (24rem), so the names keep their room.
- **One name for a state.** Failed, Flaky, Not run, Skipped, Passed, in that order everywhere, each with its own icon. Beside a result come the marks: New, Known or No history for a failure, then Broken, On retry, Mixed (one commit both failed and passed the test), 2+ machines and Expected failure; Quarantined, or Quarantine ended, comes before all of them. A retry that passes and a commit with mixed results are two signs and are never added up.
- **A test with pictures says so before it is opened.** Its row ends with the image icon, and a test without any says why in Attempt details, with the option of its tool that saves them.
- **A fact the report cannot tell is not a zero.** A figure reads `Not available` and a cell reads `n/a`; both say how to get the fact (the blob report of Playwright, the result writer for Cypress). The notes of a run (a lost shard, a limited report, an artifact that was not read) are one `Note`: two are spelled out and the rest are in its tooltip.
- **What the change did is one table with a fold per list.** Above it stand the base with its age, the figures as `before → here`, and one `Note` for each thing that may be missing. The lists follow the questions of a reviewer: new failures, failures with nothing to compare with, newly flaky, known failures, quarantined ones, fixed, the other flaky tests, added, removed, in changed files. Several stacks share the lists, under one row per stack with its base and its figures. An empty list is left out; one that nobody can know is told in a sentence, never as a zero, and one that may be longer counts `3+`. The line under a test says its result before when it changed. A test that is gone opens in the base run, where it still is; every other one opens here. The page stays under 20,000 elements with every list open: a list grows by 25 tests, and once 300 are on the page its last row asks to fold another list first. `ComparedLists` draws the same in the assistant.
- **Comparison of images.** `ImageCompare` has three views: side by side, a slider and the difference, and offers only the ones its images allow. The slider is an `input type="range"` over the pair, so the arrow keys move it. Under 32rem the two images stand one above the other. An image that cannot be shown is one line with its reason, and the other one stands alone; there is no empty frame.
- **Pictures, small and large.** `MediaViewer` shows the first screenshot large and the others as rows with a small picture, six before `Show N more`. A file named after its kind says it once (`Trace`, not `Trace trace`). Each opens in one dialog of size `full`, as wide as the window, where every item has the same frame, so Previous and Next stay under the pointer. `Actual size` shows an image pixel for pixel inside that frame. The arrow keys go to the next item, or scroll the image while it is at its actual size, from any control of the dialog except a playing video, which keeps them to seek. The dialog is rendered at the end of the document, not in the panel, so the panel can neither clip nor measure it.
- **Media never move the page.** Each box keeps a 16 by 10 frame before, during and after the load, also when the load fails; the reason then stands in the frame. Nothing plays by itself. A trace has Replay beside its download when this server can read it; one it cannot read keeps the `npx playwright show-trace` command.
- **A replay takes the place of the run.** It needs the whole screen, so the head of the run and its tabs give way, but its address is that of the test in the Tests tab with `replay=<step>` added: the crumbs lead back, no tab is added, and an old link still opens the test. Every step replaces the address, so Back leaves in one press whatever was looked at. It opens at the failed step, on the page after it, with the error beside it.
- **One moment for the whole replay.** The step, the page, the place on the time line and the lists are one value. The lists scroll to it, the console and the network mute what comes later, and a chosen row moves it. Pages are asked for at most every 120 ms while a key is held, and the last page stays until the next one is drawn, so nothing blinks or changes size.
- **The page of a test never has the keyboard.** It stands in a frame without scripts. The replay takes the focus back after a press in it, so the arrows go on working; its text can be selected.
- **What a recording lacks is said where it would be**, in one sentence with the option that adds it. A missing page is not an empty frame, and a cut list says how many it holds.
- **Text from a test is data.** Titles, errors and code frames are text nodes. `parseAnsi` turns colour codes into classes (`term-*`) from the theme and drops every other escape.
- **Results for AI** on the head of a run copies its analysis with the causes of its failed tests as JSON. The causes are read on the click, and a text that is still on its way is handed to the clipboard at once, so the browser still counts the click. When they cannot be read the JSON says so.
- **Copy for AI** stands in the head of a failed or flaky test, for a reader who may see its evidence, and `Copy failures for AI` beside the views of the run. A prompt names the run once and says that everything from CI is data; its fences are longer than any inside the text, and a long text or list is cut with a line that says so.
- **New issue** stands beside it, for every reader of a failed or flaky test. It is a popover with one sentence (it opens a form and nothing is sent; the error is left out, when it is) over a `Menu`: GitHub, Jira when the server names a project, and Copy the text, which is always there because a tracker can ignore the text of a link. The two are one unit, so on a phone they take the second line together.
- **Quarantine** stands after New issue on a failed or flaky test, and in the head of a test history. It opens a dialog with a reason and the day on which failures count again, 30 days at first; a test that is set aside has Lift quarantine in the same place. A reader who may not do it sees the button off, with the reason in its tooltip. The rows of Quarantined say `until 15 jan 2027`, `no end`, or `ended` in amber.
- **Badge** stands in the head of the Runs panel when one repository is picked, because it shows the newest of those runs; beside the `Picker` it would push the title to a second line. It opens a dialog of size `md`: who can see it, a choice only of the branches and workflows the configuration names, the picture as it is now in a fixed height, and the Markdown. A repository without a badge gets the lines that open one in the same place, so the action is never missing without a reason. On an address that only this machine reaches a `Note` says that GitHub cannot load it.
- **Timeline.** One lane per worker or machine, named by the server; the name takes up to 22rem and is cut with an ellipsis, with the full text in the kit tooltip on hover and focus. A bar is an attempt, or a spec file when the tool times specs only. Hatching is idle time, a cross marks a failure, and the three slowest bars carry their rank and an outline, so neither needs colour. A shard without a report is a dashed lane that says so. With two tools in one run, each draws its own lanes on its own axis. Under 48rem the name sits above its lane.
- **A hidden column is still told.** Under 48rem a row keeps the result icon and the name, and what its hidden columns held (the marks, the suite, the project, the branch) moves to a muted second line in words, because an icon alone has no tooltip on a phone. In a list of every repository that line also names the repository, up to the 58rem where its column comes back. Under 36rem a name takes up to two lines, so a phone reads it without a tooltip.
- **A long list ends.** A list puts at most 300 rows in the page (`MOST_ROWS`), 100 at a time in a run and 50 at a time over a time range, so a suite of thousands of tests never makes it slow. Then one muted line says that the first 300 are shown and where the rest is: the filters and the CSV file. A cause that broke more than 11 tests shows the first 10 and a button for the others, so the next cause stays in sight. `web/e2e/longLists.e2e.ts` holds every list to its rows and the page to 20,000 elements.
- **A narrow page scrolls instead of its panel.** On a phone the figures and filters take most of the screen, and a list held to what is left would be a slit: the list of the Tests tab is whole, and the list of `#/tests` is as tall as its rows, up to one screen. Under 23rem the four figures stand two by two.
- **The overview of the results asks one question per panel.** The figure of a chart stands in its head, so there is no row of tiles over the charts. The charts share one axis and one crosshair, the buckets without a run stay empty, and a click on a bucket opens its runs. Failed is `--danger`, flaky `--warn`, and passed a quiet mix of `--success`, so a clean week is not a wall of green. `Tests in a run` shows its change only for one repository, because a median over several suites does not tell growth. A ranking shows five rows as bars of one colour with what the number stands on under the name, and its head links to the whole list.
- **One row of filters for every section.** Stack, Branch, Project, Tag, System and Author, each a chip that says its value; one is there once the runs of the time range have two values of it, and Stack always, so the row keeps its height while the page loads. The chips give up width before the row takes a second line, and under 40rem the row scrolls sideways. The search of a list of tests and the bands of the flaky ones stand in the head of that list. An empty list behind a filter says so and offers to clear them.
- **An error is a row like any other.** The Errors tab names an error by its first line and says under it what it was about; the whole text is in its tooltip and over the tests it opens. Failures stand first, because the list is in their order. As the page gets narrower the columns go in this order: the first date, the time lost, the runs, then the tests and the last date; the page of the error has them all. Without the `export` permission a row reads `Error` with the start of its id and keeps its counts, and its tooltip and a note on its page say what is missing.
- **CSV stands in the head of the list it saves**, as a link, so the browser names and keeps the file. It asks with the parameters of the page and holds every row of the time range; its accessible name says which list.
- **How many machines is one sentence.** It stands over the legend of the Timeline, with the best number, its time, the difference and the machine time, and the reason when more do not help. The button beside it opens every number in a dialog of size `wide`, rendered at the end of the document: a table with the run as it was first, then one row a number, its bar on one scale for all rows. A dashed line crosses the bars at the time the run took, and the best number has a badge, so neither needs colour. The scale ends at three times that time, and a longer bar fades out at its end. Up to 16 numbers are all there; for more, round numbers with the present one, the best one and the one where the limit begins, and a button for the rest, or for about 100 of them past 160. On a phone the bar takes the row under its numbers. The lines under the table say how the numbers come about, and how far the same arithmetic is from the time the run took. A run without a forecast has one muted sentence with the reason, and no button.
- **Still reading is a wait, not an error.** While the server reads the artifacts for the first time the panel says so over its skeleton and asks again by itself; unit tests of the run stay one click away.
- **No repository opens by itself.** `#/tests` shows every followed repository, whatever section the address asks for; the `Picker` in the header narrows it. `route.test.ts` holds the bare address to that.
- **Empty states.** A longer time range is offered first, then the setup guide. A server without a store gets the command that adds one.
- **Results of the assistant** reuse the rows of these pages. They sit in a `page` container of their own (`.genui-e2e`), so a narrow chat gets the phone layout of the rows, not a squeezed table.

## Interface and accessibility

Two views of the Tests tab, the map of one view of the application, the page `#/tests/interface` and a part of the pull request (`src/features/interface`). They answer two questions: which control needs a test, and which accessibility problem is new.

| Panel | Size | What holds the height |
| --- | --- | --- |
| Run, Tests tab, Interface: Views, Controls, each beside the open view | `fill`, 2 to 5 with at least 18rem for the list; under 52rem of page the list is whole and the page scrolls | each side scrolls in its own body; the figures, the note and one row with the two lists, the search and the filters stay above them |
| Run, Tests tab, Accessibility: Problems, Fixed, To review, each beside the open problem | `fill`, 3 to 2 with at least 24rem for the problem; as Interface under 52rem | as Interface |
| The open view: map, controls | two parts of one pane, 4 to 3 with at least 20rem for the controls, from 46rem of the pane; under that the map stands over the controls | each part scrolls under its own bar; one above the other they share one scroll |
| `#/tests/interface`: Controls in use, Newest runs | `m`, side by side from 52rem and at least 23rem tall, so a longer legend moves nothing; `flow` with a reason without room | the chart fills its panel and the table scrolls in the kit body. Without room the page scrolls and the table is whole |
| `#/tests/interface`: Least covered views, Recurring problems | `fill` in a frame, in the same two columns; `grow` without room | the kit body scrolls. Without room the page scrolls and both lists are whole |

- **A view and a problem open beside their list**, as a test does, with the same parts (`ListBar`, `Beside`, `ListRow` and `OpenHead` of `src/features/e2e`). From 72rem of window the first row is open from the start: the view that needs a test most, or in Controls the first control picked out on the map of its view. Under that it covers the list from the side, and Escape gives the list back as it was.
- **A view is called by the words of its address** (`viewTitle`): `Run, tests, interface` for `#/run/:owner/:repo/:run/:attempt?tab=tests&tool=interface`. A list never shows the start that all addresses share; a parameter is told only where it ends the path and alone sets the view apart from its list (`Orders :id`). The address stands whole, in mono, under the name of the open view, in the tooltip of a row and beside a view that no test opened. A control without a name `Leads to` the view of its link.
- **A row says what is needed first.** Under the name of a view stand its new controls without a test, then how many are in use. The bar of the share shows while the list has 24rem.
- **Problems stand together under their rule**, the new and the worst rule first, eight of each before `Show N more of this rule`. The head of a rule says once what all its problems share, their severity and their state. A list without a problem is left out of the switch.
- **A run that goes says `so far` in its figures**, not in a note. The note is amber only when a part of the files is missing.
- **An address keeps its end.** A view that is too long for its row loses the middle of its address (`ViewName`), because the last step or the last parameter tells it from its neighbours; the tooltip has all of it.
- **The map reads without colour.** A used control is a filled box with a solid line, an unused one is empty with a dashed line, and a problem is a triangle in the corner. The same small box marks a control in every list, so one key explains both. A box has its name when there is room for it; its tooltip and its accessible name say what the control is and what is known about it.
- **The boxes of a map fit together.** It draws the page as the one test with the most controls in front of it had it. What stood there at other times is a layer (`Other states`), and so is each dialog, menu or popover; under such a layer the page stays as faint outlines. A control that is chosen in the list opens its own layer and window size.
- **The map is one stop for the keyboard.** It is a `listbox`: left and right follow the reading order and reach every box, up and down go to the nearest one, Home and End to the ends, and Enter opens the control. The list scrolls to what the map chose and the map to what the list chose; the part in use stays still.
- **A small box lies over a large one**, so what is inside can be pointed at. The map draws at most 1000 boxes and says so; the list has every control.
- **A control opens on its tests**: those that used it or, when none did, those that open the view and could use it. A test that the run lists is a link, and Back returns to the open control.
- **No score.** The figures are counts and one share, and each says of what. Only what the base can tell is called new; without a base the figures read `Not available` with the reason. What the tool leaves for a person to judge is in no figure and has its own list.
- **The fleet page opens no repository by itself.** The chart has one line for each workflow, at most eight, coloured in the order of their names, so a new number never changes a colour. The table beside it carries the swatch of each line and is its legend.
- **In a pull request** the interface follows the comparison of the browser tests, in the same panel: one sentence with what needs a look, then how the whole stands, with the links to both views. A count of zero is left out, unless all are zero.

## Flaky, queue, cost and webhook panels

- Flaky tests is `flow` with a reason (the ranking is the page) over Quarantined, which is `grow`; the Queue charts and lists are `m`, its two tables about the number of runners are `flow` (at most 12 labels and 10 numbers) and the last one is `grow`; the cost tables are whole (`flow`, and `grow` for the last two); the Price table form is `flow` with a reason; the loading, error and defaults cards are `s`. Rows are one line: `ClipText` or `ClipLink` with the extra facts (suite, file, reason, repository) in the kit tooltip.
- The cost tables and the queue lists show at most 15 and 12 rows (`capped`) with a note that says how many are left out. They have no `seeAll` because no other page lists more; the CSV holds every cost row. A cost stack has at most five parts: the four largest names and the others together. The budgets show four, the one for everything first, then the repositories nearest to theirs.
- The repository list of the webhook health card takes `bound-list`.
- `PanelHead`, `StatusIcon`, `Badge` and `KeyValueList` use the kit tooltip, not the native `title`. The panel title and the key open it only when they are cut; `StatusIcon` keeps its `aria-label`; a `Badge` with a `title` is a `Tip`, so it is also reachable by keyboard.

## Performance panels

Trends, Queue, Cost, Delivery and Tuning answer for every repository at once. They start on all of them, and a repository or a workflow is chosen in the head and kept in the address.

- **Documents and frames.** Trends, Queue, Cost and Delivery are documents: figures, then the chart they come from, then the tables. In Tuning, Next changes and What if are frames (`useRoomForLists`: 34rem and 54rem of height), and Runner sizes, Waste and the list of workflows are one `fill` list.
- **A figure opens what it was counted from.** The four figures of Delivery change the list at the end of the page, and the list says which figure it stands behind. A figure without a source reads `n/a` in the muted ink with the reason under it, never 0.
- **The small print is inside its panel** (`Evidence`, `.pf-note`): how many runs were read, what is missing, which definition is used. It follows the figures it explains and never stands alone at the end of a page.
- **Every change to try stands beside today.** What if shows the figure with the change, a badge with the difference in words (`6m 01s, 31% less`, `no change`) and today's figure under it. Better and worse have a color and a word.
- **The timeline of a planned run.** One lane a job, in the order they start. The thin grey bar is today and the bar under it, in `--viz-1`, is the run with the changes. The rest is drawn as in the timeline of a run: an amber lead segment is the wait for a runner, and the critical path has the outline in `--accent-line` and a bold name. The critical path is also written out as text under the lanes, so color is never alone. Under 32rem of the panel the name and the time stand over the bar.
- **An idea is a switch** (`Switch`), so it can be taken back where it was taken. A change made by hand is a removable chip over the timeline. Both live in the address.
- **A suggestion is one row**: what to do, where, what it saves, how sure. It opens in place to how the number was made, what to check first and the YAML. Savings are never added up, because two changes to one job overlap; the panel says so.
- **The map of the runner time** is colored by the kind of step, the same color for a kind on every page. The table beside it (a switch in the head) holds every value, because the smallest boxes have no room for text.
- **Tables of four or more columns** stand side by side only where each half has about 43rem (`.pf-grid.is-tables`, from 86rem); narrower, one stands over the other. Under 52rem a row is a card.

## First-run setup

The setup page (`#/setup?token=...`, `src/features/setup`) is the first thing a person sees on a new team server. It lives outside the shell, like sign-in, and reuses the login frame (`.lg-page`, `.lg-card`, the mark and the wordmark); only the card is wider (`min(100%, 32rem)`, `.ghs-card`).

- One bounded card, three steps: Choose the owner, Create the GitHub App, Finish. The first two are the person's; the third is reached by the server state (`app_created`, `done`), never by a button. A server that has the app always shows the third step, whatever the person had open.
- The progress is three bars (`.ghs-bars`, `--line-strong`, `--accent-line`) and a caption in words, `Step 2 of 3: Create the GitHub App`. The state is never color alone: the current bar is drawn twice as thick (`transform: scaleY(2)`), the list is an `ol` with `aria-current="step"`, and every item carries its name and `(done)` for a screen reader. A step is a heading (`h2`, focusable) and focus moves to it when the person moves between steps, not on first load.
- Fixed geometry. The card has the same parts in every state: the progress row, a body that is at least `--panel-list` (16rem) tall, and a footer line. Loading, a bad link, a failed call and every step keep that box (the progress row and the footer are reserved with a no-break space and hidden while empty), so the card does not jump when the answer arrives. The actions sit at the foot of the body; a step with one button right-aligns it. A failure of the create call replaces the facts of the step in place (the kit `ErrorState`, compacted to `--space-3` of padding), it never adds a row.
- Primitives, no new ones: `Segmented` for organization or personal account, `TextField` (mono) for the organization with its hint and error linked by `aria-describedby`, `KeyValueList` for what will be created, `Button` and `LinkButton` for actions, `Banner` for the reason of a failed return, `GuidedEmpty` for a link that does not work, `ErrorState` for a server that does not answer, `Skeleton` for the wait. `LinkButton` gained `variant` (ghost by default) so a link can be the primary action of a state.
- Copy says what happens and what is never shown: the app key stays on the server, the facts show the owner, the organizations, the server address and a read-only access line. The expiry of the link is one muted line under the card (`This setup link works until 14:32.`).
- The organization is prefilled with the first one the server lists. A personal account has no field: GitHub creates the app under the account signed in there and the server ignores any owner, so the step says so and the create call sends none. Switching to a personal account drops the typed organization and switching back restores the server's. The error of the organization shows only after Continue, and focus goes to the field.
- Motion: a step enters with the existing `view-in` keyframes (opacity and translate) and the bars scale on transform; the global reduced-motion rule removes both. The Create button spins its refresh icon with the existing `is-spinning` while it prepares and while it opens GitHub, and says so in a polite status line.
- After the return from GitHub the card says what is left, in order: install the app (a link when the server gives one), restart the server. `Check again` is the one action. A check that finds the same state says so in a reserved line; a server that does not answer says it may be restarting; a check that gets no setup back (404, or something that is not a setup) turns the card into `Mitoshi is ready` with `Sign in` only when the config of a normal server answers, and into the expired link state otherwise (the link lasts one hour and the server may still be in setup mode).
- Never shown: the token (it lives in the hash, is sent only with the status call and the create call and is not written to any text or log), the manifest, any key, secret or id GitHub returns. The reader keeps a fixed set of fields, so a field the server adds cannot reach the page.
- A server that has no configuration yet may not answer `GET /api/config`; on a setup link the app then boots with an empty team config instead of the unreachable page, and the setup page names what is wrong. A link the server opens as a path (`/setup?token=`, after GitHub) is rewritten at boot to `#/setup?token=` in the same folder.

## Empty states of a team server

A team server says why a person sees no repository (`empty_reason` of `GET /api/config`), and `NoFollowedRepos` is the one place that turns it into a state, so Home, Repositories, Flaky and Integrations all agree. A reason this build does not know falls back to the generic text, and a local server ignores the reason.

| Reason | Title | Action |
| --- | --- | --- |
| `signed_out` | Sign in to see your repositories | Sign in (primary, `#/login`) |
| `no_github_access` | No repository to show: your GitHub account can't read any repository of `<org>`, ask an org admin for access, and `Signed in as <login>` | Switch account (ends the session, opens sign-in) |
| `nothing_followed` | No repository followed yet: an administrator sets `org:` in the server configuration and restarts it | Read the configuration reference |
| `not_linked` | Link your GitHub account | Link GitHub account (primary, `/auth/link`) |

- The organization is `org` of the config, else the first owner of `repos`, else `this organization`. The login line is left out for `sso` (a company identity that is not linked) and for nobody.
- An empty state never opens a repository for the person: it only explains, and offers the one action that fixes it.
- The state is one `GuidedEmpty` in the body of the panel that is empty, so the panel keeps its minimum height (`--panel-list`) and its geometry.

## Code blocks

Every snippet with a Copy action is the one `CodeBlock` (`src/ui/CodeBlock.tsx`) on the `--code-surface` token. The code and the button are two grid columns, so the text never runs under the button: one line centres Copy against the code, several lines pin it to the top. The code area scrolls on its own, in both axes up to 20rem tall, with a thin scrollbar and a visible focus ring; Copy turns to Copied and a polite status announces it. Under 36rem of page width Copy moves under the code and right-aligned, so the code keeps the full width. A feature never styles its own snippet box.
