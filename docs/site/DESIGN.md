# Design of the Mitoshi site

The site is a tool for people who read CI output for a living. It is calm and exact: warm paper and ink as the base, one brand colour for what you can act on, and green, amber and red only where a pipeline tells you how it went. It uses the same palette, radii and fonts as the product, so the site and the app read as one brand. Information carries the page, not decoration.

## Identity

- Mark and wordmark come from `docs/assets/brand/` (three equal vertical bars, then the wordmark). They are inlined with `currentColor`, so the dark theme needs no second file.
- Space Grotesk for headings, Noto Sans for text, JetBrains Mono for commands, numbers and logs. The same three faces as the product.
- Base colours are the product's: warm paper (`#f5f5f2`) with a raised surface (`#fbfbf9`) and a sunken one (`#ebebe6`) in the light theme; the dark theme starts from `#0e1116`. Ink is `#0e1116` (light) and `#f5f5f2` (dark).
- Meaning is never carried by colour alone: shape, fill pattern and a text label always say it too.

## Palette

Colour is a role, not a decoration. Every colour below is a token in `app/app.css`, with a light and a dark value, and each text and fill pair passes WCAG AA (4.5:1 for text, 3:1 for graphics) in both themes. The accent tint (`--accent-soft`) sits on the page or on a raised surface, never on a sunken band, because muted text on it would fall under 4.5:1 there.

| Role | Tokens | Used for |
| --- | --- | --- |
| Page | `--paper` | The page and the header |
| Raised | `--raised` | Panels, screens, command boxes, cards, the table: anything that sits on the page |
| Sunken | `--sunken` | Banded sections, the bar of a screen, the track of a segmented control, table headers |
| Ink | `--ink`, `--ink-soft`, `--muted`, `--faint` | Text from headline to caption; `--faint` only for line numbers |
| Lines | `--line`, `--line-strong`, `--wash`, `--wash-strong`, `--dot` | Hairlines, hover washes, the dot grid behind the hero and the closing call |
| Brand accent | `--accent`, `--accent-fill`, `--accent-on-fill`, `--accent-soft`, `--accent-glow` | The one brand colour: primary button, links, focus ring, selection, the selected control, key figures, the live state (hatched, moving), the active step of the data path |
| Success | `--ok`, `--ok-soft` | A passed check, a finished lane (solid), an added line, an allowed person |
| Warning | `--warn`, `--warn-soft` | A modelled opportunity: the slowest shard in the findings |
| Failure | `--danger`, `--danger-soft` | A failed check or shard (solid), the log line that broke, a denied person |
| Info | `--info`, `--info-soft` | Reserved; follows the product |
| Charts | `--chart-cpu`, `--chart-mem`, `--chart-io` | CPU in ink, memory in the accent blue, disk in amber, as in the product |

Rules for colour:

- **One secondary colour.** The accent is the only chromatic colour outside the status colours. It marks what you can act on or what is live; it never marks a state of success or failure.
- **Solid is finished, hatched is running.** A finished bar or segment is a solid fill: green when it passed, red when it failed. A running one is hatched blue, with stripes that drift continuously, so a live run is never mistaken for a done one. Amber (`--warn`) is a modelled opportunity, drawn solid. Every legend says the same.
- **Status colour is always doubled.** Passed is a filled disc with a check and a solid green bar, running is a half-filled ring that turns and a hatched blue bar, failed is a square with a cross and a solid red bar, queued is a dashed ring. Every one has its text label next to it (Finished, Running, Failed).
- **Filled status chips and bars carry `--paper` text**, which passes 4.5:1 on `--ok`, `--danger`, `--warn` and `--accent` in both themes. Soft fills carry the status colour or `--ink`, never `--muted`.
- **Primary actions use `--accent-fill`.** The product's own primary button is ink. If the site should match it exactly, set `--accent-fill` to `--ink` and `--accent-on-fill` to `--paper`; nothing else changes.
- **Hatch tokens**: `--hatch-run` is the one running pattern (a 135 degree stripe on a `--stripe` tile, in the accent) and sits on an `--accent-soft` fill with an accent hairline; `--hatch` and `--hatch-dense` tell two chart series apart and never mean a status.
- **Focus** is a 2 px accent outline at 3 px offset; **selection** is a tint of the accent. A selected control is told apart by a raised fill and an accent ring, not by colour alone.

### Mapping from the product

The product tokens live in `web/src/ui/tokens.css`. The site reuses their values, under its own names.

| Product token | Site token | Note |
| --- | --- | --- |
| `--canvas` | `--paper` | Warm paper, was white |
| `--raised` | `--raised` | Same name, same value |
| `--sunken` | `--sunken` | Same name, same value |
| `--fg`, `--fg-soft` | `--ink`, `--ink-soft` | Dark theme uses `#f5f5f2` and `#dcdcd6` |
| `--muted` | `--muted` | `#5a6270` light, `#8a919c` dark |
| `--line`, `--line-strong` | `--line`, `--line-strong` | `--line-strong` stays at 30% on the site (22% in the product) for a firmer edge |
| `--dot` | `--dot` | The same 1.5 rem dot grid, on the hero and the closing call only |
| `--ok`, `--warn`, `--danger`, `--info` and their `-soft` | the same names | Same values in both themes |
| `--chart-cpu`, `--chart-mem`, `--chart-io` | the same names | Same values in both themes |
| `--shadow-key` | `--shadow-key` | The thumb of a selected control |
| `--accent` (ink in the product) | `--accent` (blue) | The one deliberate difference: the site adds a chromatic accent, taken from the product's memory chart blue (`#0b62b8` light, `#7cc8ff` dark) |
| `--radius-key` | `--radius-chip` | 0.375 rem: every button and control |
| `--radius-bubble` | `--radius-panel` | 0.75 rem: panels, screens, command boxes |

## Tokens

Every color, size, radius, space, text size and duration is a token declared in `app/app.css`. A value that is not a token is not used.

| Group | Tokens |
| --- | --- |
| Surfaces and ink | `--paper`, `--raised`, `--sunken`, `--ink`, `--ink-soft`, `--muted`, `--faint`, `--wash`, `--wash-strong`, `--line`, `--line-strong`, `--dot` |
| Accent and status | `--accent`, `--accent-fill`, `--accent-on-fill`, `--accent-soft`, `--ok`, `--warn`, `--danger`, `--info` and each `-soft`, `--neutral-soft`, `--chart-cpu`, `--chart-mem`, `--chart-io` |
| Patterns | `--hatch`, `--hatch-dense`, `--hatch-run`, `--stripe`, `--dots`, `--dot-pitch`: the way to tell two series apart without color, and the one running fill |
| Radius | `--radius-panel`, `--radius-chip`, `--radius-pill`, `--radius-bar`, `--radius-inner`, `--radius-nest` |
| Depth | `--shadow-raise` (the hero screen), `--shadow-key`, `--ring`, `--ring-accent`, `--ring-ok`, `--ring-danger` |
| Text | `--text-micro`, `--text-meta`, `--text-label`, `--text-body`, `--text-lead`, `--text-h3`, `--text-h2`, `--text-h1`, `--text-hero` |
| Space | `--space-1` to `--space-9`, `--frame`, `--gutter` |
| Controls | `--control` (button, field), `--control-sm` (small button, segmented option) |
| Boxes | `--layout`, `--col-chips`, `--bar-h`, `--lane-h`, `--lane-label`, `--lane-state`, `--icon`, `--icon-card`, `--chart-h`, `--chart-label`, `--chart-value`, `--pane-h`, `--diagram-min`, `--prompt-h`, `--tour-side` |
| Motion | `--duration-fast`, `--duration-settle`, `--duration-slow`, `--duration-stripes`, `--duration-pulse`, `--duration-spin`, `--duration-travel`, `--ease-settle`, `--ease-glide` |

### Radius relations

One radius family, three steps, and a rule for nesting.

- `--radius-chip` (0.375 rem): every button, icon button, segmented control and chip. There is no pill button.
- `--radius-panel` (0.75 rem): every box that holds content, including the command box and the setup prompt card.
- A control inside a box takes `--radius-nest` (the panel radius minus the box padding) so the corners stay concentric: the copy button in a command box and in the prompt bar.
- A segmented option inside its track takes `--radius-inner` (the chip radius minus the track inset).

## Primitives

One primitive per pattern.

| Pattern | Primitive |
| --- | --- |
| Button and button-looking link | `button({ variant, size })` in `app/lib/skin.ts`: primary, secondary, quiet; medium and small |
| One choice among a few | `Segmented` in `app/components/ui.tsx`: tabs when it controls panels, a radio group when it only sets a value |
| A command with a copy button | `CopyCommand`; the same `useCopy` hook backs every copy button. The shell glyph is `.command-prompt`, a plain muted `$`; the icon and the label of the copy button sit on one row |
| An illustrative product screen | `Screen`: a bar with the title and the `Sample data` label, then the content |
| An icon | `app/components/icons.tsx`: the `icon` factory and the control glyphs (arrows, check, copy, caret, menu, search, close, sun, moon). `app/components/marks.tsx`: the marks of cards, tabs and sidebar entries. Both are Phosphor Icons (MIT, regular weight, 256 unit grid) copied as paths, inline, decorative and `aria-hidden`, so no icon font, no request and no layout shift. One weight across the site, `currentColor`, sized by `--icon-card` (1.25 em of the title it sits on) or `--icon-inline`. A card puts its mark first in `.card-title`, on the first line of the title (`.card-icon`, accent), never above it; the tour cards give the mark its own column beside the title |
| A state | `StateIcon`: filled green disc with a check (passed), half-filled blue ring that turns (running), red square with a cross (failed), dashed ring (queued), always with a text label |
| A landing section head | `SectionHead`: one headline, one paragraph |

## Landing page

Persuade mode: one claim per section, proven by a screen the visitor can operate.

1. Hero: the value in one headline, the install command with its copy button, the Deploy choice, and a pull request with its last check advancing.
2. The problem: three checks passed, one is running. Selecting it opens the four shards: three solid green lanes that finished and one hatched blue lane whose stripes keep drifting, its leading edge pulsing and a soft sweep crossing the dashed expected end, so the run reads as live.
3. The tour: five stops (live runs, pipeline canvas, processes, diagnosis, findings), one frame, previous and next, and a static view of every screen.
4. The data path: a diagram with five steps; the optional AI client is revealed only on its own step.
5. Add the sampler: the real diff of a workflow, and the step table before and after.
6. Local or team: one toggle that can be linked by hash, with the four deploy methods and their prerequisites.
7. Who can read a private run: two sample people, one allowed and one denied, and the four controls behind the answer.
8. Enterprise: six text groups (identity and access, audit and evidence, data and retention, supply chain, hardening, AI under the same rules) in a ruled grid, each ending in a link to the document that specifies it, then one note on what is not claimed. It reuses `SectionHead`, `button` and the sunken section. Each group title carries its mark, a ruled grid and no cards.
9. The agent: the full setup prompt with one copy button, the skill line, the MCP line, what to check afterwards.
10. A comparison of the two setups, as a table.
11. FAQ: native disclosures, each linkable.
12. A closing call to action.

The Enterprise page of the docs (`docs/guide/19-enterprise.md`) is the reviewer's version of the same section: every claim there names the repository document that specifies it.

## Docs and blog layout

Every page outside the landing page sits in the same centered frame as the landing page, so the header, the sidebar and the content share one left edge at every width.

- **One frame.** `--layout` (the frame plus its two gutters) is the width of the header, of `.frame` and of the docs grid (`--fd-layout-width` on `#nd-notebook-layout`). On a wide screen the sidebar, the content and the table of contents sit together in the middle with an empty gutter on each side; below that width the gutter shrinks to the page gutter.
- **The header is full-bleed.** Its bar spans every column of the docs grid (`grid-column: 1 / -1`), so the bottom hairline runs from edge to edge on the landing page, the docs and the blog, and only its inner row is held to `--layout`. The sidebar trigger and the menu button are hidden by the breakpoint that makes them useless (`md` and `52rem`) with a selector more specific than `.icon-button`, which would otherwise win by order.
- **The header height is declared.** The docs layout computes its rows (`--fd-docs-row-1`, `-2`, `-3`) from `--fd-header-height`, which the stock header sets and our header slot does not, so `#nd-notebook-layout` sets it to `--header-h`. The sidebar, the table of contents and the mobile drawer all start below the header and end at the bottom of the viewport; nothing scrolls under the header.
- **Sidebar.** 268 px, items start at the page gutter (the same edge as the logo), the active item is an accent tint with an accent bar for nested pages. Every folder and every page carries a Phosphor mark (`doc-marks.tsx` and `marks.tsx`), named once in `src/nav.ts` (`icon`), written to the generated front matter and `meta.json`, resolved by the loader in `app/lib/source.ts`. `scripts/check-sidebar.ts` fails the build when a sidebar link has no icon.
- **Phone.** Below `md` the sidebar is a drawer opened from the trigger left of the logo (a Phosphor sidebar glyph, hidden from `md` up), starting under the header.
- **Folder addresses.** `/docs/<group>` has no page of its own: the server and `_redirects` send it to the first page of the group, so the address never ends in a 404.
- **Tables.** Inline code in a table cell never breaks inside an identifier: `white-space: nowrap`, and the table scrolls inside its own focusable wrapper. A first column that holds only a name is sized to its content; a cell with several code chips keeps `--col-chips` of width so the list wraps between chips. In running text `overflow-wrap: break-word` handles a long path or URL.
- **Blog.** The index is a grid of post cards that fills the frame (`--card-min` columns, the whole card is the link); a post is a 44 rem reading column centered in the frame.

## Product shots

Real captures of the portal, in demo data, sit beside the illustrative screens: the landing page shows what the product looks like, not only what it explains.

- Ten captures at 1440 by 900 (seven full, three cropped to the content area) are encoded by `scripts/build-shots.ts` into `public/shots/`: AVIF at half, three quarters and full width, WebP at the first two, in a dark and a light theme. `app/lib/shot-files.ts` holds the geometry, `app/lib/shots.ts` the titles, alternative texts and captions.
- `ProductShot` is the one frame: the `Screen` bar with the capture title and a `Demo data` label, then a fixed-ratio box with the `<picture>`. Width and height are always set, so nothing shifts. An idle shot keeps the frame and loads nothing.
- The theme follows the page: until hydration the `<picture>` follows the system colour scheme, so the browser fetches one image; after hydration the resolved theme decides and an override of the system choice swaps the source in place. The theme is read only behind a hydrated flag, because the stored theme is known on the first client render and the server render cannot know it.
- Only the first shot (the repository overview under the hero) is eager; every other shot is lazy and only the active tab of the gallery is rendered.
- The gallery is one frame with six tabs (`Segmented`), each tab a question the screen answers. Crops sit where their claim is made: the shard lanes under the problem, the runner readings under the data path, the compliance page in the enterprise section.
- The Grafana panel is drawn, not captured: HTML and SVG from the series and alert rules of `deploy/grafana`, in sample data, labelled as such. Status is told by colour, shape (`StateIcon`, solid or hatched fill) and word; colour falls back to ink when a status token is missing.
- Status colours come from the portal palette (`--ok`, `--warn`, `--danger` and their `-soft` forms). A screenshot that shows a failure next to successes is preferred.

## Rules the screens follow

- **No layout shift.** Panels that swap (tour stops, local and team, before and after, open and closed lanes) are stacked in one grid cell, so the box is as tall as the tallest state. Hidden states are `visibility: hidden` and `inert`.
- **Animation is transform and opacity only.** Bars grow with `scaleX`, the running check spins, the data dot travels with `translateX`, the chevron rotates. The stripes of a running bar are a layer one tile wider than the bar that slides by exactly one tile (`translateX`), looping with CSS alone; the leading edge pulses in opacity and the sweep over the expected end slides with `translateX`. Direct manipulation (the scrubber cursor) does not animate. `prefers-reduced-motion` ends every animation at once: the stripes stand still, the sweep and the travelling dot are hidden.
- **Every illustrative screen carries `Sample data`.** Numbers come from one deterministic set in `app/lib/sample.ts` and agree with each other across screens (run #184, shard 3, 8 minutes now against 5 ideal).
- **Container queries inside screens.** A screen adapts to the width it is given, not to the viewport: below 28 rem the lane state drops under its bar and the three key figures stack.
- **Every arrow lands on a box.** In the data path each edge starts and ends on the border of a node, and no two edges share an anchor: the runner enters the team server on its left edge at mid height, GitHub enters it lower on the same edge and says how (`API and webhook`). An edge label sits on the line it names, in muted text.
- **Nothing runs past the page.** Grid and flex children inside a section or a screen take `min-width: 0`, so a long command, path or table cannot widen their track. A single-line command scrolls inside its own box (`.command code`); a wide table, diagram or log scrolls inside its own focusable region; running text breaks with `overflow-wrap`. The page itself never scrolls sideways.
- **Class names are scoped.** A bare name is used by one pattern only: the shell glyph is `command-prompt` and the setup card is `prompt`; the state ring is `state-ring`, so it cannot meet a Tailwind utility.
- **Keyboard.** Tabs and segmented controls use a roving tabindex with arrow keys, Home and End. Every state change that has no visible focus move announces itself in a polite live region.

## Claims policy

The landing page states what is verifiable and labels estimates. It does not state a footprint figure, a speed-up, a guaranteed saving, an exact bill, a root-cause promise, or that no data leaves the network. `scripts/check-claims.ts` fails the build when the landing page repeats one. Specifics:

- Run cost is an estimate at list price unless `cost.prices` is set.
- The even-split saving is a modeled opportunity with its assumptions one click away.
- No release is published yet, so supply-chain wording is in the future tense and the install note says the installer builds from source.
- Enterprise wording stays factual: no certification, no SLSA level and no compliance badge is claimed (the homologation checklist says approval is pending), and the audit chain is described as tamper-evident only.
- Self-hosting means no upload to a vendor-hosted Mitoshi service; GitHub, identity providers and AI clients have their own data flows.

## What the page does not do

No eyebrow above a headline, no section numbers, no gradient text, no icon above a title or inside a coloured tile, no icon that does not mean something about its card, no hero metric template, no colored side stripe, no decorative motion, no stock imagery, no testimonials or logos. No second brand colour: status colours state how a run went and are never used for decoration.

## Credits

Icons are Phosphor Icons, copyright Phosphor Icons, MIT licence (https://github.com/phosphor-icons/core). Only the regular-weight paths the site uses are copied into `app/components/icons.tsx` and `app/components/marks.tsx`.
