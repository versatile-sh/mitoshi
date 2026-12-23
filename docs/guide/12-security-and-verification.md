# Security and verification

## What Mitoshi does with your data

- The GitHub token stays in the process. It never reaches the browser, and it is never logged or stored.
- Text that comes from CI (step names, commit titles, log lines) is treated as untrusted. It is bounded, stripped of control characters and escaped wherever it is shown. Findings keep it apart from their action text.
- Nothing runs on your behalf. Suggested fixes are text. Writing to GitHub (a check run for the sampler, a pull request comment) is opt-in per feature.
- The sampler reads counters, process names and memory. It never records process arguments or environment.
- External detectors and `mitoshi.yaml` rules run with no token and no shell, and only from a file you pass with `--config`.

## Pages of a replay

A [replay](27-end-to-end-tests.md#replay-a-test) shows pages that a test, perhaps of a pull request from a fork, had on its screen. Mitoshi never opens such a page as it is. It writes it again with only what can be seen, puts its styles and pictures inside, and shows it in a frame that can run no script, load nothing, send nothing and see nothing of Mitoshi or your session. The [threats and their tests](../SECURITY-MODEL.md#pages-of-a-replay) are in the security model.

A replay can show what was on the screen, so it needs the same permission as a screenshot. `tests.media: off` turns both off.

## The badge

The [badge](27-end-to-end-tests.md#a-badge-for-a-readme) of a repository is the only result Mitoshi gives without a login. It is off until the operator [lists the repository](../CONFIG.md#badges), and a private repository in that list shows its result to everybody who can reach the server.

- It says `passed`, `unknown`, or how many tests failed. No test, error, branch, workflow, commit or date is in the picture or in its headers.
- A repository that is not listed, one that does not exist and an address that makes no sense get the same 404, before anything is read.
- A branch or a workflow that is not listed answers `unknown`, whether or not it exists.
- Nothing of the request goes into the picture, which has no script, style or link.
- A request never calls GitHub, and a result is kept for a minute, so many requests for one badge cost a single read of the store.
- The runs of pull requests do not count. A workflow that runs on the default branch and tests the code of a pull request there (`workflow_run`, `issue_comment`) does count: leave it out by naming another workflow in the address.

## The card of a link

The [card](03-the-portal.md#the-card-of-a-link) that a link shows in a chat is public: a robot without a login reads it, and everybody in the chat sees it. It names a run, a pull request or a repository only on a server where nobody needs a login or the [one-time URL](07-auth-and-access.md#sharing-a-local-server) to read it.

- Everywhere else, and for what does not exist, the page and the picture are the general ones, byte for byte, and nothing is looked up to decide it.
- The robot of a chat never uses up a one-time URL that somebody sent there.
- Titles, branches and names of jobs come from GitHub. They are cut, freed of control characters and escaped before they stand in the page, and the picture is drawn by Mitoshi itself, with its own fonts.
- A card never calls GitHub.
- `features: { cards: false }` turns cards off.

## Documents

| Document | For |
|---|---|
| [SECURITY-MODEL.md](../SECURITY-MODEL.md) | Threat model, data inventory, retention and controls |
| [SECURITY-HOMOLOGATION.md](../SECURITY-HOMOLOGATION.md) | A checklist for teams that review it before approving it |
| [AUTHZ.md](../AUTHZ.md) | Who may read which repository, and the bypass analysis |
| [VERIFY.md](../VERIFY.md) | Verify a release: checksums, signatures, provenance and SBOMs |
| [DEPENDENCIES.md](../DEPENDENCIES.md) | Review of direct dependencies |
| [SECURITY.md](../../SECURITY.md) | Report a vulnerability, response targets |

## Verify a release

There is no published release yet. Releases will ship six archives, `checksums.txt`, provenance attestations, cosign signatures and SBOMs. The order of the checks is in [VERIFY.md](../VERIFY.md); the core is:

```sh
gh release download "v$VERSION" -R versatile-sh/mitoshi
gh attestation verify checksums.txt -R versatile-sh/mitoshi --signer-workflow versatile-sh/mitoshi/.github/workflows/release.yml
sha256sum --check --strict checksums.txt
```

Use the full blocks of VERIFY.md for approval, since they also pin the source ref and digest.

## SBOM and VEX

Each release carries SBOMs for the Go binaries and the web dependency tree. When a vulnerability is known in something it ships, it also carries `mitoshi_$VERSION.openvex.json`, which says whether the release is affected and why ([docs/VERIFY.md](../VERIFY.md#vulnerability-statements)). `tools/release/sbom` and `tools/release/vex` write them.

## Build it again

`tools/release/reproduce.sh "$VERSION" checksums.txt` builds the tag on your machine and compares every digest with the release ([docs/VERIFY.md](../VERIFY.md#rebuild-the-release-yourself)).

## Report a vulnerability

Use GitHub private vulnerability reporting on the repository's Security tab. Do not open a public issue. Never include a real token.
