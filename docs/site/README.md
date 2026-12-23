# Mitoshi site

The website of Mitoshi: a landing page and the documentation, as a prerendered single-page app.

- Landing page: `app/routes/home.tsx`, with one component per section in `app/components/`. English at `/`, Brazilian Portuguese at `/pt-br`.
- Docs: generated from the Markdown of this repository at build time, so a page is edited where it already lives (`docs/guide/`, `docs/*.md`, `docs/config.schema.json`). A translation stands under `docs/<language>/`, at the same path; a page without one shows the English text inside the words of the language.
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
| `bun run shots` | Takes the pictures of the application again. See below |
| `bun run typecheck` | Generates the route types, then runs `tsc --noEmit` |
| `bun run build` | Checks the patches, generates the docs, builds, prerenders, writes the extra files and runs the checks below |
| `bun run start` | Serves `build/client` with `src/main.ts` on `PORT` (default 3000) |

The build fails when one of its checks fails:

- the tests in `src/` pass, and the patches are applied
- no internal link is broken, no link is called by the name or the number of a file, and every entry of the docs menu has its mark
- every table fits its pane on a window of 1440 px and wider, no name in code is too long to go on in the next line, and no column has a name that a phone would break inside a word (`scripts/check-tables.ts`)
- the client bundle holds no `process` reference, and no route reads the docs source in the browser
- the first answer for each page in `lighthouserc.json` fits in 14,600 bytes, in every language (`scripts/check-weight.ts`)
- the landing page repeats no claim held back in the claims policy and no word of the trade, in any language (`scripts/check-claims.ts`). For the docs, which mirror the repository sources, this check only warns
- a translated page has the headings, the commands, the options, the links and the table rows of its English page (`src/translations.test.ts`)
- every page has its search metadata, with its language and its other languages, and `content-dates.json` matches git (`bun run dates` writes it again)

Two checks need Chrome and run after a build (`BUN_CHROME_PATH=/usr/bin/chromium` names another one):

- `bun scripts/check-frame.ts` measures that every page keeps to the frame, that none is wider than a phone, that no text lies on another and that React takes each page over without an error and without a second styling of the whole page, also the one for an address that does not exist.
- `bun scripts/check-shift.ts` sends the pages in small pieces, lets the browser draw every piece, and fails when what is already on the screen moves more than `lighthouserc.json` allows. Lighthouse sees such a move only in the runs that draw at an unlucky moment.

The look of the site and its rules are in `DESIGN.md`.

## Layout

| Path | Holds |
| --- | --- |
| `app/routes/` | The routes: `home`, `docs`, `blog`, `blog-post`, `not-found`, `search`, and one small file for each language that has a prefix |
| `app/messages/` | Every sentence that is not in a document: the landing page, the header, the footer, the menu of the docs, the search, the share cards and the missing page. One file for each language |
| `app/components/` | Site chrome, one file for each section of the landing page and the pieces they share: `run-rows` (the rows of a run and their legend), `run-icons` (an icon for each job and step), `minutes` (the axis), `shot` (a picture of the application) |
| `app/lib/` | The pictures of the application (`shot-files.ts`), the sentences of a page (`text.ts`), the button skin, the copy hook, SEO helpers |
| `app/*.css` | Tokens and base (`app.css`), frame and controls (`frame.css`), the panes of the docs (`docs.css`), their text and its bands (`prose.css`), and the landing page: its ground (`landing.css`), the drawing of a run (`run.css`), the connected tools (`works-with.css`), the tabs and the premise (`system.css`), the stories (`story.css`) and the band for a company (`enterprise.css`) |
| `src/run.ts` | The example of the landing page: the jobs of one run with their steps and times, and what is counted from them |
| `src/languages.ts` | The languages of the site and the address of a page in each of them |
| `src/translations.ts` | Which documents are translated, and where a translation stands |
| `src/plain-words.ts` | The words that the landing page never uses |
| `src/nav.ts` | The one source of the docs navigation: groups, entries, descriptions, the route of each source file |
| `src/markdown.ts` | Link rewriting, MDX escaping and image handling for the generated pages |
| `src/table-widths.ts` | The widths of the columns of a table, chosen from its text while the page is built so that its rows are as low as they can be |
| `src/code-breaks.ts` | Where a long name in code may go on in the next line, and how far a long line of a code block stands from the left |
| `src/site.ts` | The constants of the site: URLs, the install command, the skill path, the `released` switch |
| `scripts/` | Generation, post-build files and the checks |
| `content/pages/` | The hand-written docs home, one file for each language |

## The docs are generated

`scripts/generate.ts` reads the sources named in `src/nav.ts`, rewrites their links (a repository file becomes a site route when it has one, a GitHub link otherwise, and a link called by its file name gets the title of the page), drops images that do not exist and writes `content/docs/` and `content/translations/` (ignored by git). To add a page, add an entry to `src/nav.ts` with its source, group and description.

To translate a page, write `docs/<language>/<path of the English file>`, for example `docs/pt-br/guide/24-faq.md`. Its first heading becomes the title. A comment under it, `<!-- description: ... -->`, becomes the text under the title and in a search result. Commands, options and file names stay as they are; a comment inside a command is translated. A heading keeps the address of its English heading, so a link to a part of a page works in every language. A page that shows one section of a document, as Upgrade does, takes the section at the same place of the translated document, which needs a description comment of its own. A change of the English page changes its translation in the same commit: the tests name what is missing in its structure, and a translation that is older than its English page says so to the reader.

The two schema references are built from `docs/config.schema.json` and `docs/extension.schema.json`.

## The example of the landing page

The page draws one invented run of an online shop. `src/run.ts` lists its jobs, what each one waits for and the seconds of its steps; everything else is counted from that. `src/run.test.ts` holds the figures that a sentence names, and `src/messages.test.ts` the times in both languages.

## A language

1. Add a line to `languages` in `src/languages.ts`: its id, prefix, tag and own name.
2. Copy `app/messages/en.ts` to `app/messages/<id>.ts` and translate it. The type `Messages` names every key that is missing.
3. Add `app/routes/<id>.ts`, two lines like `app/routes/pt-br.ts`.
4. Add it to `app/messages/index.ts` and to `src/messages.test.ts`.
5. Copy `content/pages/index.mdx` to `content/pages/index.<id>.mdx` and translate its title and description.

The routes, the menu of the docs, the search, the share cards, the links in the header and the footer, `lang`, `hreflang`, the canonical address and the site map follow by themselves. Then look at the page at 390, 1280 and 1440 pixels and run the check with a browser.

## Pictures of the application

`app/lib/shot-files.ts` holds, for each picture, the address in Mitoshi with its sample data, the window, the size of the part that is kept and the words that stand there once the page is complete (`shows`). A picture waits for these words, so it is never taken of a page that still loads. A part begins at the corner of an element (`from`), so it stays whole when something above it grows. One command takes them again in both themes, with ImageMagick and `avifenc` installed:

```sh
(cd web && pnpm build) && go build ./cmd/mitoshi
cd docs/site
bun run shots                                  # every picture, from the build above
bun run shots pipeline tests                   # these two, with their pictures for a phone
bun run shots --from http://127.0.0.1:7788     # from a Mitoshi that runs already
```

It opens each address, waits for its words and for every image in the window, writes AVIF and WebP into `public/shots/` and removes the files of pictures that no longer exist. The sample data has a clock of its own, so a picture taken again shows the same times. When Mitoshi is updated meanwhile, it writes nothing and says so, because the pictures would show two versions. Look at them afterwards: no empty panel, no figure that the page contradicts.

## Install route and the release switch

`/install` is a copy of the repository's `install.sh`. Until a release is published, `released` in `src/site.ts` is `false` and the guides say that there is none. Set it to `true` when the first release exists: `src/released.test.ts` then names every guide that still says the opposite.

## Docker

`Dockerfile` builds the site from the repository root as its context and serves it with `src/main.ts` on port 3000 as a non-root user. The server compresses each text on its first request and keeps the result (`src/compress.ts`): a page as small as it can be, a larger text such as the search index at a level that takes a second.

## Not written yet

The site covers the guides and reference documents that exist in the repository. Pages planned beyond them (more task guides, a changelog once a release exists) are not written, and the sidebar does not link them.
