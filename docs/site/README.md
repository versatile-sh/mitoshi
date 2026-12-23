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

The build ends with five checks that fail it: the patches are applied, no internal link is broken, every docs page has its sidebar, the client bundle holds no `process` reference, and the landing page repeats no claim held back in the claims policy (`scripts/check-claims.ts`). The same check only warns for the docs, which mirror the repository sources.

`bun scripts/check-shift.ts` runs after the build and needs Chrome (`BUN_CHROME_PATH` names another one). It sends the pages that Lighthouse measures and the blog in small pieces, lets the browser draw every piece, and fails when what is already on the screen moves more than `lighthouserc.json` allows. Lighthouse sees such a move only in the runs that draw at an unlucky moment.

## Layout

| Path | Holds |
| --- | --- |
| `app/routes/` | The routes: `home`, `docs`, `not-found`, `search` |
| `app/components/` | Site chrome, the landing sections and `screens/` (the live timeline and resource table) |
| `app/lib/` | Copy (`copy.ts`), sample data (`sample.ts`), the button skin, the copy hook, SEO helpers |
| `app/*.css` | Tokens and base (`app.css`), frame and controls (`frame.css`), docs (`docs.css`), landing (`landing.css`), screens (`screens.css`) |
| `src/nav.ts` | The one source of the docs navigation: groups, entries, descriptions, the route of each source file |
| `src/markdown.ts` | Link rewriting, MDX escaping and image handling for the generated pages |
| `src/site.ts` | The constants of the site: URLs, the install command, the skill path, the `released` switch |
| `scripts/` | Generation, post-build files and the checks |
| `content/pages/` | The hand-written docs home |

## The docs are generated

`scripts/generate.ts` reads the sources named in `src/nav.ts`, rewrites their links (a repository file becomes a site route when it has one, a GitHub link otherwise), drops images that do not exist and writes `content/docs/` (ignored by git). To add a page, add an entry to `src/nav.ts` with its source, group and description.

The schema reference is built from `docs/config.schema.json`.

## Pictures of the panel

The tour of the landing page and the guides show the panel with its demo data. `app/lib/shot-files.ts` names the page behind each picture, by its id in `web/e2e/pages.ts`. After a change of the panel, from the root of the repository, with ImageMagick and `avifenc` installed:

```sh
(cd web && pnpm build) && go build ./cmd/mitoshi
(cd web && pnpm captures)
(cd docs/site && bun scripts/build-shots.ts ../../web/captures)
```

`pnpm captures` opens each page as the layout suite does, in both themes, at a fixed time of the demo.

## Install route and the release switch

`/install` is a copy of the repository's `install.sh`. Until a release is published, `released` in `src/site.ts` is `false`: the page says the installer builds the main branch with Go, and the supply-chain wording is in the future tense. Set it to `true` when the first release exists.

## Docker

`Dockerfile` builds the site from the repository root as its context and serves it with `src/main.ts` on port 3000 as a non-root user.

## Not written yet

The site covers the guides and reference documents that exist in the repository. The concepts, agents and releases pages are written (`docs/guide/14` to `16`). Pages planned beyond them (more task guides, a changelog once a release exists) are not written, and the sidebar does not link them.
