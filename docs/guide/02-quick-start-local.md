# Quick start (local)

Goal: see your repository's runs on `127.0.0.1:7788` in a few minutes.

## 1. Build

There is no published release yet. Build from source with Go 1.27:

```sh
git clone https://github.com/versatile-sh/mitoshi
cd mitoshi
(cd web && pnpm install --frozen-lockfile && pnpm build)
go build ./cmd/mitoshi
```

The `pnpm build` step generates the dashboard that `mitoshi serve` embeds. Without it the binary still runs `analyze`, `run`, `tui` and `mcp`, but serves no web UI.

## 2. Give it a token

The token is read from `MITOSHI_TOKEN`, `GH_TOKEN`, `GITHUB_TOKEN`, then `gh auth token`, in that order. It stays inside the process and never reaches the browser.

```sh
gh auth login          # once, if you use the GitHub CLI
export GH_TOKEN=...    # or any of the variables above
```

A fine-grained or classic token that can read Actions and pull requests of the repository is enough.

To stop sharing the quota of your personal token, run `mitoshi app create` once: it opens GitHub, you approve a read-only App, and the key is stored on this machine with mode 0600 and never printed. Install the App on your organizations; `serve` then uses its own installation token for them and your `gh` token for the rest. The details are in [Deploying mitoshi](../DEPLOY.md#own-github-app-for-a-local-serve).

## 3. Serve

```sh
./mitoshi serve --repo owner/name --open
```

`--repo` repeats and follows several repositories. `--open` opens the browser. The server listens on `127.0.0.1:7788` only.

To open one run directly:

```sh
./mitoshi watch https://github.com/owner/name/actions/runs/123
```

## 4. Look around

Open `http://127.0.0.1:7788`. Home lists the followed repositories; open **Pipelines** for a repository, then a run. Press `?` for the keyboard shortcuts. See [the portal](03-the-portal.md).

## Keep history

History is in memory and gone on exit. To keep it:

```sh
./mitoshi serve --repo owner/name --store file:$HOME/.local/share/mitoshi
```

One process at a time may use a store directory.

## GitHub Enterprise Server

```sh
./mitoshi serve --repo owner/name --api-url https://ghes.example.org/api/v3
```

## Other ways to look

```sh
./mitoshi tui --repo owner/name       # terminal dashboard
./mitoshi analyze <run-url> --format md
```

Problems: [troubleshooting](13-troubleshooting.md).
