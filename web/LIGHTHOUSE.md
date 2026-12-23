# Lighthouse readiness

The list below was built statically; the manual `ci` workflow is the measurement.

## What is in place

- `index.html`: a static boot screen inside `#root`, drawn from a style written into the document itself, so it stands after the document and `theme.js` and waits for no sheet and no bundle (React replaces it). The server admits that one style by its hash (`guard.PolicyFor`). The wordmark is sized (`--text-splash`) to be the largest text of the first screen, so the Largest Contentful Paint is the boot screen itself and never waits for the data behind the first real render. Also there: `lang`, `viewport`, `description`, light and dark `theme-color`, `color-scheme`, `robots: noindex` (a local tool, never indexed), preload of the two fonts used above the fold (`font-display: swap`).
- The sheets of the entry stand at the end of `<body>` with `fetchpriority="low"`, like the entry bundle (`firstPaint` in `vite.config.ts`): they hold back the app, not the first screen. A module runs only when the sheets before the end of the document are there, so the app is never drawn without them. Route chunks load lazily and the build emits no `modulepreload` hints (they competed with the sheets for the first bytes and cost 0.05 to 0.10 of the mobile score). The setup guide is bundled with Home so its skeleton never swaps for a taller body.
- Static serving (`internal/server/static.go`): hashed `assets/*` get `Cache-Control: public, max-age=31536000, immutable`; fonts `max-age=31536000, immutable`; `index.html` and `theme.js` `no-cache`; every text asset is gzip-compressed once and cached in memory, with `ETag` and `Vary: Accept-Encoding`.
- Polling pauses while the tab is hidden (`skipPollingIfUnfocused`, the 1 s clock, the refresh timer).
- Muted text tokens measure 5.6:1 (light) and 6.7:1 (dark) on the canvas.
- Icon-only buttons carry `aria-label`; motion respects `prefers-reduced-motion`.

## Run it

1. `mitoshi serve` (the dashboard listens on `http://127.0.0.1:7788`).
2. Open the URL in Chrome, DevTools, Lighthouse tab.
3. Mode Navigation, device Desktop then Mobile, categories Performance, Accessibility, Best practices, SEO; use an Incognito window so extensions do not skew the score.
4. Run on Home and on a run page (`/run/<owner>/<repo>/<id>/0`).

SEO may report "blocked from indexing" on purpose.

## CI gate

The manual `ci` workflow runs `lighthouse-portal` and `lighthouse-site`, each with the mobile and desktop presets, and asserts Performance, Accessibility, Best practices and SEO at 100.

- `image` builds `deploy/Dockerfile` (target `source`), checks the image user is `nonroot` and hands the image to `lighthouse-portal`, which starts the container in local mode (`serve`, host network, `127.0.0.1:7788`), waits for `/readyz`, then audits Home, a repository, a run, Trends, Alerting and Settings in demo mode. `web/lighthouserc.json` holds no server command: whoever runs it starts the server first (`mitoshi serve` locally, the container in CI).
- `lighthouse-site` audits the docs site with `docs/site/lighthouserc.json`.
- The portal config skips the `is-crawlable` audit because the dashboard is `noindex` on purpose.
- Several machines share the pages of each config (`.github/actions/lhci/measure.sh`), one browser on a machine at a time. The job `ci-ok` then puts the runs together, checks that each page has all its runs, and asserts the budgets over all of them (`judge.sh`), as one machine would.
- Now and then Chrome loses the start of the page from the trace (`NO_NAVSTART`, 2 of 42 runs). Lighthouse CI then measures that page again by itself: it costs about ten seconds and leaves no value out. Chrome without its spare renderer (`SpareRendererForSitePerProcess`) never did it in 42 runs, but painted the settings page 6 to 18 percent later, so the gate leaves Chrome as it is.
- The runs and the container log are uploaded as artifacts.
