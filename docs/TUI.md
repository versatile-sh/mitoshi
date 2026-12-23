# Terminal dashboard

`mitoshi tui [<run> | owner/name] [--repo owner/name ...] [--api-url url]` shows the same live data as `serve`, inside the terminal. It runs the GitHub source, the engine and the poller in process: no HTTP server, no port, and the token never leaves the binary.

`--server URL` swaps the source: the TUI reads a team server with the session saved by `mitoshi login --server URL` (REST polling every 2 to 4 seconds; `internal/tui/remote.go`) and shows a rejected session in the error line.

- Without a word and without `--repo` it lists the runs of the repository of the clone it is started in.
- `--repo` repeats. A run, by its address or number, by a pull request (`owner/name#12`) or by the address of a branch or a commit, adds its repository and opens that run ([what may stand for a run](guide/10-cli-tui-mcp.md#say-which-run)); `owner/name` adds a repository.
- A repository that cannot be read says why in the list, in the same words as `analyze`.
- Without a terminal on stdout the command exits with an error.

## Screens

**Runs list.** One row per run, newest first: status glyph, workflow, title, branch, age, duration with a trend arrow against the usual time of earlier runs (red up arrow worse, green down arrow better, `≈` same), jobs done as a bar with `done/total`, and the findings count with the top severity. Columns drop from the right as the terminal narrows; the title always stays.

**Run.** A header (title, workflow, branch, short sha, event, actor, elapsed, ETA, overall percent, jobs done, trend), then:

- jobs: one horizontal bar per job scaled to the terminal width, waiting time dim, steps tinted by kind, the running step animated, a `┃` marker for now, `◆` on the longest path, a time axis below.
- why it failed, only when a job failed: one line per cause with the kind, the title and the file and line, then the lines of the log around the selected one and what to do next. A failed run opens on this pane with the red job selected. The logs are read once per job.
- steps of the selected job: duration, percent of the job, progress level and percent, the basis of the estimate (140 columns and wider), trend delta against history, saturation tag. When there is no room for all of them, the lines around the failed or the running step are shown.
- footprint: CPU average and memory peak per step of the selected job as level bars, with `│` between steps. Without runner samples it says so.
- shard sets: ratio, max and mean duration, balanced or imbalanced.
- findings: severity, title, the `vs` baseline, the estimated saving; the selected finding shows its suggested fix.

## Keys

| Key | Runs list | Run |
| --- | --- | --- |
| `j` `k`, arrows | move | move in the focused pane |
| `g` `G` | first, last | |
| `enter` | open the run | on a red job: why it failed |
| `p` | the open pull requests with their checks | |
| `a` `r` `f` `s` | all, running, failed, success | |
| `/` | search workflow, title, branch, actor (`enter` keeps, `esc` clears) | |
| `tab`, `shift+tab` | | cycle panes: jobs, findings, why it failed |
| `c` | | copy the analysis JSON to the clipboard |
| `q` | quit | back to the list |
| `esc` | clear the search | back to the list |
| `?` | help | help |
| `ctrl+c` | quit | quit |

## Terminal behaviour

- `NO_COLOR` (any non-empty value) and `TERM=dumb` switch colors off; the screens stay readable through glyphs and the `>` selection marker.
- Colors come from `internal/tui/palette.go`: ink `#0e1116` and paper `#f5f5f2` for the text, and one color for each kind of step, each severity and each kind of failure.
- 80 columns is the design minimum; narrower terminals drop columns and clip lines but never wrap.
- Copy uses the OSC 52 escape, so it reaches the local clipboard over SSH. Inside tmux the sequence is wrapped for passthrough (`set -g allow-passthrough on`). A payload over 100 kB is refused.
- Keys that arrive together, as over a slow connection or from a script, count one by one. A pasted text goes to the search only.
- Text that came from CI (titles, branches, step names, log lines) has control characters and bidirectional marks replaced before drawing, so a hostile title cannot move the cursor or write to the clipboard.

## Live updates

The screen subscribes to the poller: list changes and run views redraw as they arrive, and a one-second tick moves the elapsed time, the ETA and the running-step animation between polls.

## Tests

Rendering is pure: `renderRuns(state, width, height)` and `renderRun(state, width, height)` return strings. Golden files in `internal/tui/testdata` hold the renders at 80 and 140 columns of the `vtc-675-attempt1` fixture; a missing golden is written on the first run and must be committed.
