# Design of the Mitoshi site

The site belongs to the family of Versatile sites: white and quiet, light by default, violet as the one accent of Mitoshi.

## Where the look comes from

- `app/kit/` is a copy of the shared UI kit: tokens, header, footer, docs layer, clay objects. It is never edited here. `kit.config.json` names what is copied and `node app/kit/verify.mjs` (part of `bun run build`) holds it unchanged.
- `<html data-product="mitoshi">` picks the violet.
- The site adds only what the kit does not do: `app/site.css` (brand, 404, search results, narrow header), `app/landing.css`, `app/run.css` (the two scenes of the landing page), `app/docs.css` (docs panes), `app/text.css` (code and tables of the docs and the posts) and `app/routes/blog.css`.
- Colours, sizes, spaces and corners are tokens of the kit. A value that is not a token needs a reason.
- The mark and the wordmark come from `docs/assets/brand/`; the mark takes `--accent-stroke`.

## Pages

- **Landing.** Under 400 words. A centred first screen with the title in two lines, one sentence, one row with the ways in and the first scene. Then the dashboard in one card, the second scene, and one heading with one thing to look at in each section. Rows with thin lines, not boxes; one main button per view.
- **Scenes.** Both draw the example run of `src/run.ts` with clay: a roll is a job, its groove is the time, and the empty part of a groove is time without work. Every roll carries the name of its job.
  - `app/components/look.tsx`, first screen: the binoculars walk along the run to what the pill asks for (slow, waiting, failed). The piece they reach turns violet, and one large figure with two short lines says what to fix first and what it saves.
  - `app/components/first-change.tsx`: each of the four changes shortens its own roll, and the flag stands where the run then ends. When a change saves nothing, the flag stays where it is.
- **Docs and blog.** A calm reading column and rows instead of cards. A main guide opens with one small clay object for its subject (`app/lib/doc-clay.ts`); every page of the docs has one, by the table in `app/lib/doc-clay.ts`, and `src/doc-clay.test.ts` holds the table to real pages.
- **Clay.** One large object on a first screen, never the same one twice on a page. The objects in the pill and the flag are small.
- **Motion.** Each scene plays once by itself: the first when the page opens, the second when it comes into view. After that only a choice of the reader moves it, and hover or focus never does. Reduced motion shows the final state.

## Parts and names

- A section of the landing page is the kit's `Part`. Rows that lead to a page are `LinkRows`, on the landing page and on the docs home.
- `app/site.css` names what the kit has no token for: line heights, the accent underline, the space above a page and the size of the clay that heads one.
- The missing page has no footer, so that it does not scroll; the header keeps every way out.

## Tables and code

- `src/table-widths.ts` gives each column its width before the page is drawn. Every table fits its pane from 1440 px (`scripts/check-tables.ts`).
- On a narrow pane a table of three columns or more becomes a list, and each value stands beside the name of its column.
- A long line of code goes on in the next one; a long name breaks only where `src/code-breaks.ts` allows.

## Languages

English stands at the root and Brazilian Portuguese under `/pt-br`. Every sentence that is not in a document is in `app/messages/`. A page that nobody translated stands in English and says so. Portuguese is longer: look at both after a change.

## What every change keeps

- The page reads without JavaScript.
- It works at 390, 768, 1366 and 1904 px, with the keyboard alone, and in both themes; nothing is wider than 360 px.
- The first answer for a measured page fits in 14,600 bytes (`scripts/check-weight.ts`), and nothing on screen moves while a page arrives (`scripts/check-shift.ts`).
- Pages keep to the frame and no text lies on another (`scripts/check-frame.ts`).

## Claims policy

The landing page states what this repository can prove; `scripts/check-claims.ts` fails the build on a held claim.

- The run of the online shop is an example and the page says so. What the changes save is counted from `src/run.ts`.
- `src/integrations.test.ts` holds each connected tool to the guide that sets it up.
- No release is published yet (`released` in `src/site.ts`).
- "Nothing is sent to us" is about Mitoshi. GitHub, a sign-in provider and an AI client have data flows of their own.
- No certification, compliance badge, customer, user count or unmeasured size is named.

## Credits

- Icons of the sidebar and of the run are Phosphor Icons, copyright Phosphor Icons, MIT licence (https://github.com/phosphor-icons/core). Only the paths in use are copied into `app/components/icons.tsx`, `marks.tsx` and `run-icons.tsx`.
- The marks of connected tools are in `public/marks.svg`. Their sources and licences are in `docs/guide/32-integrations.md`.
