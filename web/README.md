# Mitoshi dashboard

The dashboard is a React single-page app built with Vite+ (`vp`). `pnpm build` writes it to `web/static`, which the Go server embeds.

## Run it

```bash
cd web
pnpm install --frozen-lockfile
pnpm dev
```

`pnpm dev` serves `http://localhost:5173` and proxies `/api` to a `mitoshi serve` on `127.0.0.1:7788`. Add `?demo` to the URL for the sample data without a server.

`pnpm check` runs the typecheck, the lint, the tests and the build.

## Find useless renders with React Scan

[React Scan](https://github.com/aidenybai/react-scan) outlines every component that renders and counts its renders, so a remount or a re-render that changes nothing shows up at once.

1. Install it once. It lives apart from the dashboard manifest, so it is not in the dashboard lockfile, the bundle or the release SBOM (see [docs/DEPENDENCIES.md](../docs/DEPENDENCIES.md)):

   ```bash
   pnpm --dir scripts/react-scan install --frozen-lockfile --ignore-scripts
   ```

2. Start `pnpm dev` and open the page with `?scan`, for example `http://localhost:5173/?scan#/r/acme/web`. A toolbar appears in a corner of the page; without `?scan` nothing is loaded.
3. Do the thing you suspect (choose a repository with `b`, switch a tab) and read the outlines.

What to look for:

- A remount shows as a whole region flashing at once and the render counts of everything below it starting again from 1. The content region of the repository page must not do this when the repository changes: its frame and header stay, only the tab body starts again.
- A re-render with no visible change shows as a short outline around a component whose content stayed the same. A query starting or settling, the clock, or a remembered repository changing must not re-render the shell or the open page.
- `pnpm dev` runs in React strict mode, which renders every component twice; compare counts between two runs, never against zero.

The script is injected only by `vp dev` and only when the URL has `scan`, before the app loads. It is not part of `pnpm build`: `grep -ri react-scan static` finds nothing after a build.

The guards for these rules are in the tests: `src/app/App.test.ts` and `src/features/scope/RepoScope.test.ts` (what keeps a page mounted), `src/ui/motion.test.ts` (the page entry animation must not start again when a cross-fade ends), and the lint rules `react/no-unstable-nested-components` and `react/jsx-key` in `vite.config.ts`.
