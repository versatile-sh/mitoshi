# Mitoshi site

The website of Mitoshi: a landing page and the documentation, as a prerendered single-page app.

- Landing page: `app/routes/home.tsx`, with one component per section in `app/components/`.
- Docs: generated from the Markdown of this repository at build time, so a page is edited where it already lives (`docs/guide/`, `docs/*.md`, `docs/config.schema.json`).
- `/install` serves the repository's `install.sh` as plain text.
- `/llms.txt`, `/llms-full.txt`, `/sitemap.xml` and `/robots.txt` are written at build time, and every docs page also exists as Markdown (`<page>.md`).

## Stack

React Router 8 (`ssr: false` with prerender), Fumadocs (core, MDX, UI), Tailwind 4, Vite 8 and Bun. Versions are pinned exactly in `package.json`; `bunfig.toml` holds back packages published in the last seven days.

## Commands

Run them from `docs/site/`.

| Command | What it does |
| --- | --- |
| `bun install` | Installs the dependencies and applies the two patches in `patches/` |
| `bun run dev` | Generates the docs pages, then starts the dev server on port 3013 |
| `bun run typecheck` | Generates the route types, then runs `tsc --noEmit` |
| `bun run build` | Checks the patches, generates the docs, builds, prerenders, writes the extra files and runs the checks below |
| `bun run start` | Serves `build/client` with `src/main.ts` on `PORT` (default 3000) |

The build fails when one of its checks fails:

- the tests in `src/` pass, and the patches are applied
- no internal link is broken, and every entry of the docs menu has its mark
- the client bundle holds no `process` reference, and no route reads the docs source in the browser
- the first answer for each page in `lighthouserc.json` fits in 14,600 bytes (`scripts/check-weight.ts`)
- the landing page repeats no claim held back in the claims policy (`scripts/check-claims.ts`). For the docs, which mirror the repository sources, this check only warns
- every page has its search metadata, and `content-dates.json` matches git (`bun run dates` writes it again)

The look of the site and its rules are in `DESIGN.md`.

## Layout

| Path | Holds |
| --- | --- |
| `app/routes/` | The routes: `home`, `docs`, `blog`, `blog-post`, `not-found`, `search` |
| `app/components/` | Site chrome, one file for each section of the landing page and the pieces they share: `run-picture` (the jobs as one SVG), `minutes` (the axis), `shot` (a picture of the panel) |
| `app/lib/` | Copy (`copy.ts`), the findings of the recorded run (`findings.ts`), the pictures of the panel (`shot-files.ts`), the button skin, the copy hook, SEO helpers |
| `app/*.css` | Tokens and base (`app.css`), frame and controls (`frame.css`), the panes of the docs (`docs.css`), their text and its bands (`prose.css`), the ground of the landing page (`landing.css`), its first view (`live-run.css`) and its other sections (`story.css`) |
| `src/run.json`, `src/readings.json` | The run the landing page draws and the CPU and memory readings under its longest job, written by `scripts/build-run.ts` |
| `src/nav.ts` | The one source of the docs navigation: groups, entries, descriptions, the route of each source file |
| `src/markdown.ts` | Link rewriting, MDX escaping and image handling for the generated pages |
| `src/site.ts` | The constants of the site: URLs, the install command, the skill path, the `released` switch |
| `scripts/` | Generation, post-build files and the checks |
| `content/pages/` | The hand-written docs home |

## The docs are generated

`scripts/generate.ts` reads the sources named in `src/nav.ts`, rewrites their links (a repository file becomes a site route when it has one, a GitHub link otherwise), drops images that do not exist and writes `content/docs/` (ignored by git). To add a page, add an entry to `src/nav.ts` with its source, group and description.

The schema reference is built from `docs/config.schema.json`.

## The run and the log of the landing page

The page draws one recorded run of `versatile-sh/vtc`. `bun scripts/build-run.ts` reads it from the demo data in `web/public/demo` and writes `src/run.json` and `src/readings.json`; `src/run.test.ts` and `src/findings.test.ts` hold the figures the page names to those files.

`public/media/log.webp` is a whole `go test -v` log, one pixel for each character. `bun scripts/build-log.ts <log file>` draws it again; the line count and the line of the cause are in `app/components/log-lines.tsx`.

## Pictures of the panel

Two sections of the landing page and the first guide show the panel with its demo data. `app/lib/shot-files.ts` holds, for each picture, the address in the panel, the window and the part of it that is kept. After a change of the panel, from the root of the repository, with ImageMagick and `avifenc` installed:

```sh
(cd web && pnpm build) && go build ./cmd/mitoshi
(cd web && pnpm captures)
(cd docs/site && bun scripts/build-shots.ts ../../web/captures)
```

`pnpm captures` opens each address in both themes, at a fixed time of the demo. On a wide window the words of the page stand in the empty parts of these pictures: after a new capture, look at the sections `#why` and `#tests` at 1280, 1366 and 1904 pixels. Their places are in `app/story.css`.

## Install route and the release switch

`/install` is a copy of the repository's `install.sh`. Until a release is published, `released` in `src/site.ts` is `false`: the page says the installer builds the main branch with Go, and the supply-chain wording is in the future tense. Set it to `true` when the first release exists.

## Docker

`Dockerfile` builds the site from the repository root as its context and serves it with `src/main.ts` on port 3000 as a non-root user.

## Not written yet

The site covers the guides and reference documents that exist in the repository. The concepts, agents and releases pages are written (`docs/guide/14` to `16`). Pages planned beyond them (more task guides, a changelog once a release exists) are not written, and the sidebar does not link them.
