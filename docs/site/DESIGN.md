# Design of the Mitoshi site

The site, the documentation and the product look like one thing. The landing page is one recorded run of our own, drawn on the clock of that run. The documentation uses the flush panes of the product.

## Identity

- The mark and the wordmark come from `docs/assets/brand/`. They are inlined with `currentColor`: the mark takes the violet of the brand, the word takes the colour of the text.
- Space Grotesk 500 for headings and for the one large figure of a view. Noto Sans for text. JetBrains Mono only for code, commands and figures. The same three faces as the product.
- The dark theme is near black (`#010101`), the light theme is white. Both are the same idea: hairlines divide, boxes are rare.
- Violet is the only accent. Red says "failed" and green says "passed", nothing else.
- Meaning is never carried by colour alone. A word or a place says it too.

## What a look means

The rule is the one of the product, so that a reader learns it once.

| Look | Meaning |
| --- | --- |
| A box: filled violet, or `--control` with a `--control-edge` hairline | It acts: copy, play, split the shards, search |
| An underline in `--line-strong` | It leads somewhere |
| Plain text in `--muted` | It is a fact |
| A whole row with a chevron at its end | The row opens or selects |

Navigation is the exception: the entries of the header, the menus and the footer are plain words, because their place says what they are.

## Colours

Every colour is a token in `app/app.css` with a value for each theme. The colours of code are the same greys and the same violet, in `app/lib/code-themes.ts`. Text reaches 4.5:1 on every ground it stands on, in both themes.

| Role | Tokens | Used for |
| --- | --- | --- |
| Ground | `--canvas`, `--raised`, `--sunken` | The page is `--canvas`. `--raised` is for a window over it, such as the search |
| Text | `--fg`, `--fg-soft`, `--muted` | Headings, running text, facts |
| Lines | `--line`, `--line-strong` | Hairlines between panes and rows. The strong one is for underlines, axes and the edge of a window over the page |
| Behind a window | `--scrim` | The page under the drawer and the search window. It darkens and never blurs |
| State of a row | `--wash`, `--wash-strong` | Hover and selected, always a neutral grey. `--wash` is also the ground of code inside a sentence |
| Controls | `--control`, `--control-edge`, `--control-line` | The fill and the edge of a box that acts. `--control-line` is the stronger edge of the command field |
| Violet | `--brand`, `--accent-fill`, `--accent-hover`, `--accent-on-fill`, `--path`, `--focus`, `--selection` | `--brand` is for text and the mark, `--accent-fill` for the primary button and the longest step, `--path` for the shape a drawing is about: the job that decides the end of the run, the evidence of a finding, the line of a log |
| Failed | `--danger` | A failed job |
| Bars of the run | `--ghost`, `--wait`, `--bar-prep`, `--bar` | The shape before the run plays, the wait for a runner, preparation, work |
| Memory | `--chart-mem` | The memory chart, as in the product |

Besides the mark and the button, violet names only what a view is about, or what is run or called in code.

The colours that have the same name in `web/src/ui/tokens.css` have the same value there. When one changes in the product, change it here. `--path`, `--wash-strong` and the bars of the run exist only on the site. Text sizes, spaces and `--radius-panel` belong to the site: a page to read is larger than a page to work in.

## Sizes

- Text: `--text-meta`, `--text-label`, `--text-small`, `--text-body`, `--text-lead`, `--text-h3`, `--text-h2`, `--text-hero`. The last four grow with the window.
- Space: `--space-1` to `--space-9`, and `--gutter` for the edge of the window.
- Controls: `--control-md`, and `--control-sm` for a small one. On a touch screen the buttons of the header and the entries of the menu are `--control-md` high.
- Corners: `--radius-key` for a control, `--radius-panel` for the command field and the search window, 0.25 rem for what stands inside one of them and for code inside a sentence. Panes, rows, bands and pictures have none.

## Landing page

One run is the page: `versatile-sh/vtc`, 28 jobs in 31m 27s, 25 passed, 1 stopped, 2 failed. One shard ran alone for 12m 41s, and that is the story of the first view.

**The ground is the clock.** A hairline stands on every fifth minute of the run, from the header to the footer. The columns start on these lines, so a width is a share of the 1,887 seconds: 31.8% is minute 10, 47.69% is minute 15, 63.59% is minute 20. Text that stands on a line has the ground colour behind it, so no line crosses a letter.

**One strong thing in each view.** A section has one drawing, one heading that says what the drawing shows, and at most a few sentences. A section that repeats another one goes.

| Section | Shows | Its figures come from |
| --- | --- | --- |
| `hero` | The run plays once and then follows the pointer | `src/run.json` |
| `one-step` | The slowest job opened, with the machine under it | `src/run.json`, `src/readings.json` |
| `first-change` | Six findings, each with its evidence in the same drawing | `app/lib/findings.ts` |
| `cause` | The canvas of the same run | A picture of the panel |
| `log-lines` | A whole log, one pixel for each character | `public/media/log.webp` and the log it was drawn from |
| `tests` | A failed browser test with the two pages | A picture of the panel |
| `agent` | The question of an agent and the start of the answer | The first finding of the run |
| `scale` | One person and a company, one row for each question | The guides |
| `faq`, `start` | What people ask first, and the commands | `app/lib/copy.ts`, `src/site.ts` |

The names of jobs, steps and findings are written as the product writes them. The tests in `src/` hold the figures of the page to the recorded run.

On a phone the drawing of `first-change` stays at the top while the findings pass under it, the log takes two rows, and the pictures of the panel are pictures of a phone.

## Documentation and blog

**Three flush panes.** The menu, the text and "On this page" meet at hairlines and reach the edges of the window. The header spans all three. No pane floats, and none has a shadow.

**One text edge.** The article is a grid with two areas, `full` and `text`. The text is at most 46 rem wide. Code, tables, pictures and rules are bands that span the whole pane between two hairlines, and what they hold starts at the left edge of the text.

- **Code** is grey. Violet marks only what is run or called. The copy button stands in the margin at the right of the text. In a narrow pane it has a column of its own, so it never covers the code.
- **Tables** with up to three columns end at the right edge of the text. Wider ones use the pane. A name in code never breaks inside a table: the table scrolls in its own band, which takes the keyboard focus.
- **Rows instead of cards.** The docs home and the blog index are lists of rows from edge to edge. The whole row is the link.
- **Menu.** A group is a heading in the colour of the text, a page is softer, the current page has a neutral fill. Every entry has a small mark, named once in `src/nav.ts` (`icon`). `scripts/check-sidebar.ts` fails the build when an entry has none.
- **Search.** A field in the header of the docs, an icon on a phone and on the other pages. The window is one flush list, and a hit is violet.
- **Phone.** The menu is a drawer of full height. Its close button stands exactly where the button that opened it was.
- **Height of the header.** The docs layout computes its rows from `--fd-header-height`. Our header does not set it, so `#nd-notebook-layout` takes it from `--header-h`.
- **Folder addresses.** `/docs/<group>` has no page of its own. The server and `_redirects` send it to the first page of the group.

## Pictures of the panel

The pictures are taken from the panel with its demo data, in both themes and for a phone. The page shows the one of its theme. `README.md` has the commands that take them again.

On a wide window the words of `cause` and `tests` stand in the empty parts of the pictures. After a new capture, look at both at 1280, 1366 and 1904 pixels. A picture never shows a figure that the page contradicts, and sample data is named as sample data next to it.

## Motion

- The run plays once, in nine seconds, and can be paused, moved with the pointer and moved with the keyboard.
- The longest step, the bracket of the log and the three bars of the start draw themselves as they enter the view, where the browser can do that without a script.
- Drawings move with `transform`, `clip-path` and `opacity`, so nothing on the page shifts.
- With reduced motion nothing plays by itself, and every drawing shows its end.

## The card of a shared link

`scripts/social-card.ts` draws the same run under the words of the page: one card for the landing page, one for the docs, one for the blog. It takes its colours from the dark theme in `app/app.css`. The build writes the cards again each time. Only `public/og.png` and `public/favicon-32.png` are kept in the repository.

## What every change keeps

- The page reads without JavaScript. A control that needs a script is hidden without one.
- It works at 390, 768, 1366 and 1904 pixels, with the keyboard alone, and in both themes.
- The first answer of the server for a measured page fits in 14,600 bytes. `scripts/check-weight.ts` fails the build when it does not.
- No gradient on text, no glow, no small label above a heading, no coloured edge at one side of a box, no card inside a card, no emoji.

## Claims policy

The landing page states what this repository can prove. `scripts/check-claims.ts` fails the build when the page repeats a claim that is held back, such as a footprint figure, a speed-up or a guaranteed saving.

- The recorded run had no sampler. The CPU and memory readings under its longest step are samples, and the page says so beside them.
- "With an even split" is modelled from the recorded times, and the page says so beside it.
- The browser tests in the picture are samples, and the page says so beside it.
- No release is published yet. The page says that the installer builds with Go and leaves out the browser dashboard, and it gives the commands that build the dashboard.
- "Nothing is sent to us" is about Mitoshi. GitHub, a sign-in provider and an AI client have data flows of their own.
- The page names no certification, no compliance badge, no customer, no number of users and no size of installation that was not measured.

## Credits

Icons are Phosphor Icons, copyright Phosphor Icons, MIT licence (https://github.com/phosphor-icons/core). Only the regular paths that the site uses are copied into `app/components/icons.tsx` and `app/components/marks.tsx`.
