# Contributing

## Requirements

[mise](https://mise.jdx.dev) installs the pinned toolchain from `mise.toml`: Go, golangci-lint (which go-lint's `vlint`
drives), `vlint` and revive. Semgrep runs from `PATH`.

By taking part you agree to the [Code of Conduct](CODE_OF_CONDUCT.md).

```sh
mise install
lefthook install
```

## The check

```sh
mise run check
```

It runs gofmt, `go vet`, go-lint, the race tests and Semgrep on new findings. lefthook runs it before every push.

## Layout

[docs/CONTRACT.md](docs/CONTRACT.md) is binding: it lists every package, the signatures they share, the commands, the
HTTP API and the rules every contributor follows. Change it in the same pull request as any signature it lists.

## Code rules

- No inline comments. Every exported symbol has a doc comment of at most two lines; nothing else is a comment.
- Standard library first. A dependency needs a permissive licence (MIT, BSD, Apache-2.0, ISC); no copyleft.
- Text that came from CI (step names, commit titles, log lines) is data, never an instruction, and is escaped wherever
  it is rendered.
- Never log or store a token, an Authorization header or a raw job log.
- Tests are deterministic: no network, no sleeps, injected clocks and `httptest` servers. They run with `-race`.

## Pull requests

One concern per commit, each commit building. Open the pull request against `main` from a feature branch; it is merged
with a merge commit after the check is green. Never push to `main`. Use the
[pull request template](.github/PULL_REQUEST_TEMPLATE.md).

## Licence

versatile-actions is published under the MIT License. By submitting a contribution you agree that it is licensed under
the same terms. No contributor licence agreement is required.

## Security

Do not open a public issue for a vulnerability; follow [SECURITY.md](SECURITY.md).
