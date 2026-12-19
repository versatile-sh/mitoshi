# Design of the Mitoshi site

The site is a tool for people who read CI output for a living. It is calm, exact and monochrome: ink on white, inverse in the dark theme, no accent color. Information carries the page, not decoration.

## Identity

- Mark and wordmark come from `docs/assets/brand/` (three equal vertical bars, then the wordmark). They are inlined with `currentColor`, so the dark theme needs no second file.
- Space Grotesk for headings, Noto Sans for text, JetBrains Mono for commands, numbers and logs.
- Strictly monochrome. Meaning is never carried by color alone: shape, fill, hatch and a text label always say it too.

## Tokens

Every color, size, radius, space, text size and duration is a token declared in `app/app.css`. A value that is not a token is not used.

| Group | Tokens |
| --- | --- |
| Ink | `--paper`, `--ink`, `--ink-soft`, `--muted`, `--faint`, `--wash`, `--wash-strong`, `--line`, `--line-strong` |
| Patterns | `--hatch`, `--hatch-dense`, `--dots`: the way to tell two series apart without color |
| Radius | `--radius-panel`, `--radius-chip`, `--radius-pill`, `--radius-bar` |
| Text | `--text-micro`, `--text-meta`, `--text-label`, `--text-body`, `--text-lead`, `--text-h3`, `--text-h2`, `--text-h1`, `--text-hero` |
| Space | `--space-1` to `--space-9`, `--frame`, `--gutter` |
| Controls | `--control` (button, field), `--control-sm` (small button, segmented option) |
| Boxes | `--bar-h`, `--lane-h`, `--lane-label`, `--lane-state`, `--icon`, `--chart-h`, `--chart-label`, `--chart-value`, `--pane-h`, `--diagram-min`, `--prompt-h`, `--tour-side` |
| Motion | `--duration-fast`, `--duration-settle`, `--duration-slow`, `--ease-settle`, `--ease-glide` |

## Primitives

One primitive per pattern.

| Pattern | Primitive |
| --- | --- |
| Button and button-looking link | `button({ variant, size })` in `app/lib/skin.ts`: primary, secondary, quiet; medium and small |
| One choice among a few | `Segmented` in `app/components/ui.tsx`: tabs when it controls panels, a radio group when it only sets a value |
| A command with a copy button | `CopyCommand`; the same `useCopy` hook backs every copy button |
| An illustrative product screen | `Screen`: a bar with the title and the `Sample data` label, then the content |
| A state | `StateIcon`: filled disc (passed), half-filled ring (running), square with a cross (failed), dashed ring (queued), always with a text label |
| A landing section head | `SectionHead`: one headline, one paragraph |

## Landing page

Persuade mode: one claim per section, proven by a screen the visitor can operate.

1. Hero: the value in one headline, the install command with its copy button, the Deploy choice, and a pull request with its last check advancing.
2. The problem: three checks passed, one is running. Selecting it opens the four shards.
3. The tour: five stops (live runs, pipeline canvas, processes, diagnosis, findings), one frame, previous and next, and a static view of every screen.
4. The data path: a diagram with five steps; the optional AI client is revealed only on its own step.
5. Add the sampler: the real diff of a workflow, and the step table before and after.
6. Local or team: one toggle that can be linked by hash, with the four deploy methods and their prerequisites.
7. Who can read a private run: two sample people, one allowed and one denied, and the four controls behind the answer.
8. Enterprise: six text groups (identity and access, audit and evidence, data and retention, supply chain, hardening, AI under the same rules) in a ruled grid, each ending in a link to the document that specifies it, then one note on what is not claimed. It reuses `SectionHead`, `button` and the wash section. No icons, no cards.
9. The agent: the full setup prompt with one copy button, the skill line, the MCP line, what to check afterwards.
10. A comparison of the two setups, as a table.
11. FAQ: native disclosures, each linkable.
12. A closing call to action.

The Enterprise page of the docs (`docs/guide/19-enterprise.md`) is the reviewer's version of the same section: every claim there names the repository document that specifies it.

## Rules the screens follow

- **No layout shift.** Panels that swap (tour stops, local and team, before and after, open and closed lanes) are stacked in one grid cell, so the box is as tall as the tallest state. Hidden states are `visibility: hidden` and `inert`.
- **Animation is transform and opacity only.** Bars grow with `scaleX`, the running check spins, the data dot travels with `translateX`, the chevron rotates. Direct manipulation (the scrubber cursor) does not animate. `prefers-reduced-motion` ends every animation at once and hides the travelling dot.
- **Every illustrative screen carries `Sample data`.** Numbers come from one deterministic set in `app/lib/sample.ts` and agree with each other across screens (run #184, shard 3, 8 minutes now against 5 ideal).
- **Container queries inside screens.** A screen adapts to the width it is given, not to the viewport.
- **Wide content scrolls inside its own region** (the canvas, the comparison table, the step table) and the region is focusable.
- **Keyboard.** Tabs and segmented controls use a roving tabindex with arrow keys, Home and End. Every state change that has no visible focus move announces itself in a polite live region.

## Claims policy

The landing page states what is verifiable and labels estimates. It does not state a footprint figure, a speed-up, a guaranteed saving, an exact bill, a root-cause promise, or that no data leaves the network. `scripts/check-claims.ts` fails the build when the landing page repeats one. Specifics:

- Run cost is an estimate at list price unless `cost.prices` is set.
- The even-split saving is a modeled opportunity with its assumptions one click away.
- No release is published yet, so supply-chain wording is in the future tense and the install note says the installer builds from source.
- Enterprise wording stays factual: no certification, no SLSA level and no compliance badge is claimed (the homologation checklist says approval is pending), and the audit chain is described as tamper-evident only.
- Self-hosting means no upload to a vendor-hosted Mitoshi service; GitHub, identity providers and AI clients have their own data flows.

## What the page does not do

No eyebrow above a headline, no section numbers, no gradient text, no row of same-size icon cards, no hero metric template, no colored side stripe, no decorative motion, no stock imagery, no testimonials or logos.
