### Tests: 1 new failure, 1 known failure, 1 failure with nothing to compare with, 1 fixed, 1 newly flaky

| Tool | Run | Tests | Passed | Failed | Flaky | Skipped | Not run | Time |
| --- | --- | --: | --: | --: | --: | --: | --: | --: |
| Playwright | [this run](https://github.com/o/r/actions/runs/71) | 6 | 1 | 3 | 2 | 0 | 0 | 1m 05s |
|  | [main, run 12](https://github.com/o/r/actions/runs/70) | 6 | 3 | 2 | 1 | 0 | 0 | 1m 05s |

**New failures (1)**

- `tasks.spec.ts › Tasks › adds a task` in `chromium`  
  `Error: expect(locator).toBeVisible() failed · Locator: getByText('Buy milk')`

**Failures with nothing to compare with (1)**

- `tags.spec.ts › Tags › adds a tag` in `chromium` (added)  
  `Error: expect(locator).toBeVisible() failed · Locator: getByText('Buy milk')`

<details><summary>Known failures (1)</summary>

- `tasks.spec.ts › Tasks › deletes a task` in `chromium`

</details>

<details><summary>Fixed (1)</summary>

- `tasks.spec.ts › Tasks › renames a task` in `chromium`

</details>

<details><summary>Newly flaky (1)</summary>

- `filters.spec.ts › Filters › filters by tag` in `chromium`

</details>

<details><summary>Flaky before too (1)</summary>

- `filters.spec.ts › Filters › sorts by date` in `chromium`

</details>

Tests added: 1. Tests that are gone: 1 (deleted, renamed, or left out by a filter).

