# Design of the Mitoshi site

The site, the documentation and the product look like one thing. The landing page tells one run of an online shop that everybody understands, drawn on the clock of that run, and shows the application itself. The documentation uses the flush panes of the product. Everything stands in one centred frame.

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
| A box: filled violet, or `--control` with a `--control-edge` hairline | It acts: begin, copy, play, search |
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
| Lines | `--line`, `--line-strong` | Hairlines between panes and rows. The strong one is for underlines, axes, the edge of a picture and the edge of a window over the page |
| Behind a window | `--scrim` | The page under the drawer and the search window. It darkens and never blurs |
| State of a row | `--wash`, `--wash-strong` | Hover and selected, always a neutral grey. `--wash` is also the ground of code inside a sentence |
| Controls | `--control`, `--control-edge`, `--control-line` | The fill and the edge of a box that acts. `--control-line` is its stronger edge under the pointer |
| Violet | `--brand`, `--accent-fill`, `--accent-hover`, `--accent-on-fill`, `--path`, `--focus`, `--selection` | `--brand` is for text and the mark, `--accent-fill` for the primary button, `--path` for the line under the chosen tab and the bracket over the time that a job ran alone |
| Failed | `--danger`, `--danger-fill` | A word, and the ground behind a word |
| Bars of the run | `--bar-wait`, `--bar-ready`, `--bar-work`, `--bar-bad`, `--bar-was` | Waiting for a machine (amber, dotted), getting ready (grey), your work (violet), failed (red), and what a bar measured before a change |
| Time that a change gives back | `--freed` | The field at the right of the shorter run |
| Raised band | `--band`, `--band-line` | The ground of the section for a company, and its hairlines |

Besides the mark, the button and the chosen tab, violet is the work in a drawing, or what is run or called in code. The canvas of the product shows work in blue, because violet means "selected" there. The two never stand in one picture.

The colours that have the same name in `web/src/ui/tokens.css` have the same value there. When one changes in the product, change it here. `--path`, `--wash-strong`, the band and the bars of the run exist only on the site. Text sizes, spaces and `--radius-panel` belong to the site: a page to read is larger than a page to work in.

## Sizes

- **One frame.** Header, landing page, docs, blog and footer share it: `--frame` is 84 rem wide and centred, and `--side` keeps `clamp(1rem, 4.4vw, 4rem)` free at both sides of a smaller window. That is 17, 34, 56, 63 and 280 pixels at 390, 768, 1280, 1440 and 1904. Nothing reaches the edge of the window except a ground and its hairlines.
- `--gutter` is the larger of the two and works only on a child of a block that is as wide as the window. Inside the frame use `--side`.
- **The frame of a page never takes a size from a part that stands later in the document.** No `:has()` on something after the text and no animated column, because both move the page while it loads. `scripts/check-shift.ts` measures it.
- Text: `--text-meta`, `--text-label`, `--text-small`, `--text-body`, `--text-lead`, `--text-h3`, `--text-h2`, `--text-hero`. The last four grow with the window.
- Space: `--space-1` to `--space-9`. Every section of the landing page has `--space-9` above and below.
- Controls: `--control-md`, and `--control-sm` for a small one. On a touch screen the buttons of the header and the entries of the menu are `--control-md` high.
- Corners: `--radius-key` for a control, `--radius-panel` for the search window, `--radius-window` for a picture of the application, 0.25 rem for what stands inside one of them and for code inside a sentence. Panes, rows and bands have none.

`src/frame.test.ts` reads the rules of the frame from the styles. `scripts/check-frame.ts` measures them in a browser at 992, 1280, 1440, 1904 and 2560 pixels: every page begins under the logo and ends under the last button of the header, no two texts lie on each other, a sentence keeps 16 pixels to the time of a bar, and with reduced motion the run shows its end at once. Run it after a build, with Chrome or `BUN_CHROME_PATH`.

## Landing page

**One example.** The page tells one run of an online shop: ten jobs with everyday names, 15m 44s, one slow step, one test that broke. It is invented, and the page says so beside its first drawing. `src/run.ts` holds its times, every figure of the page is counted from them, and `src/run.test.ts` holds the figures that a sentence names.

**A title says what the section is good for.** Somebody who reads only the titles knows what Mitoshi does.

| Section | Shows |
| --- | --- |
| `hero` | What it is, the two ways to begin, the install command, and the run, which plays once |
| `works-with` | What each group of connected tools is for, with their marks |
| `system` | The application itself, in five tabs |
| `premise` | Five principles, each with the page of the docs that proves it |
| `slow-step` | "Find the slow step." The slow job, opened into its steps |
| `first-change` | "Fix the biggest thing first." The same run after each of four changes |
| `broke` | "Find what really broke." One test that failed, and what only stopped because of it |
| `tests` | "See what the browser saw." The page the test expected beside the page it got |
| `enterprise` | What a company asks first, on the one raised band |
| `faq`, `close` | What people ask, and the two ways to begin again |

**Every bar says what it is.** A row carries the icon and the name of its job or step at the left and its time at the right end. The parts of a bar have one legend in words, and so has the pale part that shows how long a job took before a change. A sentence above a drawing, or beside it in the first view, says what the drawing shows.

**Every button says its word.** Only the symbols that every site has stand alone: search, GitHub, the theme, the menu and copy. Each of them has a name for the pointer and for a screen reader.

**A line begins something.** It stands above what follows it. No line closes a list, because the next section begins with one.

**No word stands alone.** The last line of a heading, of the name of a drawing or of a short text holds more than one word (`text-wrap: balance`).

**One axis.** The right column of every section begins at `--col`, the minute of the run at which the slow job was left alone.

**Plain words.** The page is for somebody who has never heard of CI. The first sentence says what GitHub Actions does before it says what Mitoshi is, and the first question explains pipeline, run, job and step. Test, log, pull request, cache, build and deploy need no explanation. The words in `src/plain-words.ts` do, so they never stand on the page: the exact term is behind the link. `src/messages.test.ts` and `scripts/check-claims.ts` hold this in both languages.

The marks of `works-with` are one file, `public/marks.svg`. A name whose owner allows no logo without a licence has a plain icon. Icons of steps are in `public/steps.svg`. Both are read once and pointed at, so they do not weigh on the first answer.

On a phone the name of a row stands above its bar.

## Documentation and blog

**Three panes in the frame.** The menu, the text and "On this page" meet at hairlines. The icons of the menu stand exactly under the logo, and the last pane ends under the last button of the header. The header spans all three. No pane floats, and none has a shadow.

**One text edge.** The article is a grid with two areas, `full` and `text`. The text is at most 46 rem wide. Code, tables, pictures and rules are bands that span the whole pane between two hairlines, and what they hold starts at the left edge of the text. On a phone a picture keeps the margin of the text and gets a frame, so it never touches the edge of the screen.

- **Code** is grey. Violet marks only what is run or called. The copy button stands in the margin at the right of the text. In a narrow pane it has a column of its own, so it never covers the code. A line that is too long goes on in the next one, a little further in, so nobody has to drag a command sideways to read its end.
- **Tables** have the widths of their columns before they are drawn. `src/table-widths.ts` chooses them from the text while the page is built, the ones that give the lowest rows, so a table never moves when its font arrives. A column is at least as wide as its longest word, measured with the letters of the text font, so no word is cut. Every table fits its pane from a window of 1440 px on, and almost every one from 1280 px. A table of five wide columns scrolls in its own band before that, and the band takes the keyboard focus.
- **Tables on a phone.** A table of three columns or more becomes a list: the first cell is the name of the row, and each value under it stands beside the name of its column. A table of two columns keeps its columns.
- **Long names in code.** A name of up to 15 letters never breaks. A longer one goes on in the next line only after a space, after a mark such as `/`, `.` or `_`, after an opening bracket or before a capital letter, and never between the dashes of an option and its name (`src/code-breaks.ts`). Only a part of more than 20 letters without such a place is cut.
- **Links.** A link is called by the title of its page or says what it leads to. A reader never sees the number or the name of a file.
- **Rows instead of cards.** The docs home and the blog index are lists of rows. The whole row is the link.
- **Menu.** A group is a heading in the colour of the text, a page is softer, the current page has a neutral fill. Every entry has a small mark, named once in `src/nav.ts` (`icon`). `scripts/check-sidebar.ts` fails the build when an entry has none.
- **Search.** A field in the header of the docs, an icon on a phone and on the other pages. The window is one flush list, and a hit is violet.
- **Phone.** The menu is a drawer of full height. Its close button stands exactly where the button that opened it was.
- **Height of the header.** The docs layout computes its rows from `--fd-header-height`. Our header does not set it, so `#nd-notebook-layout` takes it from `--header-h`.
- **Folder addresses.** `/docs/<group>` has no page of its own. The server sends it to the first page of the group.

## Languages

English stands at the root and Brazilian Portuguese under `/pt-br`. Nobody is sent to another language: the header names the other one, by its two letters on a phone, and the name is violet when the browser asks for it.

- Every sentence that is not in a document is in `app/messages/`, one file for each language. A component never writes a sentence.
- The docs and the blog have an address in every language. A page that nobody translated stands there in English: the menu, the header and the footer keep the language of the reader, one quiet line under the title says that the page is in English, and a search engine is sent to the English address. A translation that is older than the last change of its English page says so in the same place, with the day and a link to that page.
- Translate the meaning, not the words. Names that stand on the screen of Mitoshi stay as they are, because the application is in English.
- Portuguese is about a fifth longer. Look at every heading, button and row at 390, 1280 and 1440 pixels after a change.
- Numbers, dates and durations go through `Intl`.

`README.md` says how to add a language.

## Pictures of the application

One command takes every picture again, in both themes, for a wide window and for a phone: `bun run shots`. `README.md` has its options, and `app/lib/shot-files.ts` the address, the window and the part of each picture.

- The pictures show the run that the page draws, so a figure in a picture is the one in the text. The sentence under the tabs says what the picture proves.
- A whole screen is taken at the size at which the page shows it, 1344 by 756 pixels at double density, so its text can be read. A picture in a guide is taken in a window as narrow as the pane of the text, for the same reason: one picture that can be read is worth more than two that cannot. A phone gets a picture of a phone, never a small desktop.
- The frame is a hairline and `--radius-window`. The hairline lies over the picture, so the picture keeps its own pixels. No drawn title bar, no tilt, no glow, no shadow.
- The page shows the picture of its theme. The first one of a view loads as it comes near, the others when a pointer or the focus reaches the tabs.
- Until it is there, its place is a quiet field of the same size, never an empty gap.
- A picture never shows a figure that the page contradicts, an empty panel, or the account of a person.

## Motion

- The run plays once, in seven seconds, and can be paused, moved with the pointer and moved with the keyboard. The count under its clock names every job at every moment: waiting, running or done.
- The lines that draw themselves as they enter the view do so where the browser can do that without a script.
- Drawings move with `transform`, `clip-path` and `opacity`, so nothing on the page shifts.
- While the run plays, only the line, its handle and the shade behind them move, and the browser moves those as ready pictures. The clock, the count and the slider follow ten times a second: writing them for every picture of the film cost a layout each time.
- With reduced motion nothing plays by itself, and every drawing shows its end.

## The card of a shared link

`scripts/social-card.ts` draws the same run under the words of the page: one card for the landing page, one for the docs and one for the blog, in each language. It takes its colours from the dark theme in `app/app.css` and its words from `app/messages/`. The build writes the cards again each time, and stops when a text of a card needs more room than it has or a headline reaches the logo. Only `public/og.png` and `public/favicon-32.png` are kept in the repository.

## What every change keeps

- The page reads without JavaScript. A control that needs a script is hidden without one.
- It works at 390, 768, 1366 and 1904 pixels, with the keyboard alone, and in both themes.
- The first answer of the server for a measured page fits in 14,600 bytes. `scripts/check-weight.ts` fails the build when it does not.
- A page opens without work for nothing. The root gets its theme once, before the first paint (`src/theme.ts`): a second write of its class makes the browser style every part of the page again, and `scripts/check-frame.ts` refuses it. What stands far below the window of the landing page is drawn when the reader comes near, or part by part when the browser is idle (`app/components/draw-later.tsx`). `lighthouserc.json` asks for 100 in all four categories.
- No gradient on text, no glow, no small label above a heading, no coloured edge at one side of a box, no card inside a card, no emoji.

## Claims policy

The landing page states what this repository can prove. `scripts/check-claims.ts` fails the build when the page repeats a claim that is held back, such as a footprint figure, a speed-up or a guaranteed saving, in English and in Portuguese.

- The run of the online shop is an example. The page says so beside the first drawing.
- What four changes would save is counted from the times of that run, and the page says so beside it.
- `src/enterprise.test.ts` holds the days that the page names to the code that deletes the data, and `src/integrations.test.ts` holds each connected tool to the guide that sets it up.
- No release is published yet. The landing page does not speak of one, and `src/released.test.ts` holds the guides to the `released` switch in `src/site.ts`.
- "Nothing is sent to us" is about Mitoshi. GitHub, a sign-in provider and an AI client have data flows of their own.
- The page names no certification, no compliance badge, no customer, no number of users and no size of installation that was not measured.

## Credits

- Icons are Phosphor Icons, copyright Phosphor Icons, MIT licence (https://github.com/phosphor-icons/core). Only the regular paths that the site uses are copied into `app/components/icons.tsx`, `app/components/marks.tsx`, `app/components/run-icons.tsx` and `public/steps.svg`.
- The marks of connected tools are in `public/marks.svg`. Their sources and licences are in `docs/guide/32-integrations.md`.
