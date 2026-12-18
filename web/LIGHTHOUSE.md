# Lighthouse readiness

Chromium is not available in CI or on the build machines, so this was done statically.

## What is in place

- `index.html`: `lang`, `viewport`, `description`, light and dark `theme-color`, `color-scheme`, `robots: noindex` (a local tool, never indexed), preload of the two fonts used above the fold (`font-display: swap` in `tokens.css`).
- One render-blocking stylesheet (the entry bundle); route chunks load lazily.
- Static serving (`internal/server/static.go`): hashed `assets/*` get `Cache-Control: public, max-age=31536000, immutable`; fonts 30 days; `index.html` and `theme.js` `no-cache`; every text asset is gzip-compressed once and cached in memory, with `ETag` and `Vary: Accept-Encoding`.
- Polling pauses while the tab is hidden (`skipPollingIfUnfocused`, the 1 s clock, the refresh timer).
- Muted text tokens measure 5.6:1 (light) and 5.9:1 (dark) on the canvas.
- Icon-only buttons carry `aria-label`; motion respects `prefers-reduced-motion`.

## Run it

1. `mitoshi serve` (the dashboard listens on `http://127.0.0.1:7788`).
2. Open the URL in Chrome, DevTools, Lighthouse tab.
3. Mode Navigation, device Desktop then Mobile, categories Performance, Accessibility, Best practices, SEO; use an Incognito window so extensions do not skew the score.
4. Run on Home and on a run page (`#/run/<owner>/<repo>/<id>/0`).

SEO may report "blocked from indexing" on purpose.

## CI gate

The manual `ci` workflow runs `lighthouse-portal` (this dashboard in demo mode over Home, a repository, a run, Trends, Alerting and Settings) and `lighthouse-site` (the docs site), each with the mobile and desktop presets, and asserts Performance, Accessibility, Best practices and SEO at 100. Config: `web/lighthouserc.json`, `docs/site/lighthouserc.json`; reports are uploaded as artifacts. The portal config skips the `is-crawlable` audit because the dashboard is `noindex` on purpose.
