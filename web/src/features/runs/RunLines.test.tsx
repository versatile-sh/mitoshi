import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import type { RunSummary } from '../../model/types'
import { runAt } from '../repos/runAt.fixture'
import { RunLines } from './RunLines'

const run = (over: Partial<RunSummary> & { id: number }): RunSummary => ({
  ...runAt(new Date(Date.now() - 2 * 3600 * 1000).toISOString()),
  title: 'A very long pull request title that would wrap onto several lines in a card',
  workflow: 'ci',
  branch: 'feat/shards',
  event: 'pull_request',
  conclusion: 'failure',
  findings: 3,
  top_severity: 'high',
  ...over,
})

const render = (runs: RunSummary[], status = true): string =>
  renderToStaticMarkup(<RunLines runs={runs} label="Recent runs" status={status} />)

describe('RunLines', () => {
  it('is one table row for each run under a sticky head', () => {
    const html = render([run({ id: 1 }), run({ id: 2 })])
    expect(html.match(/<tbody>[\s\S]*<\/tbody>/)?.[0].match(/<tr/g)).toHaveLength(2)
    expect(html).toContain('is-sticky')
    expect(html).toContain('aria-label="Recent runs"')
  })

  it('keeps the title on one line in a clipped link and never in a native title', () => {
    const html = render([run({ id: 1 })])
    expect(html).toContain('class="route-link clip ln-name row-link"')
    expect(html).not.toMatch(/<a [^>]*title=/)
    expect(html).not.toMatch(/<span class="clip[^>]*title=/)
  })

  it('makes the whole row open the run through one stretched link, with the other cells left plain text', () => {
    const body = render([run({ id: 1 }), run({ id: 2 })]).match(/<tbody>[\s\S]*<\/tbody>/)?.[0] ?? ''
    for (const row of body.match(/<tr>[\s\S]*?<\/tr>/g) ?? []) {
      expect(row.match(/<a /g)).toHaveLength(1)
      expect(row).toMatch(/<a [^>]*class="[^"]*\brow-link\b/)
    }
  })

  it('shows the age in a few characters and the findings with their severity', () => {
    const html = render([run({ id: 1 })])
    expect(html).toContain('<span aria-hidden="true">2h</span>')
    expect(html).toContain('<span class="mono">3</span>')
  })

  it('shows a dash for a run without findings beside one that has some', () => {
    const html = render([run({ id: 1, findings: 0 }), run({ id: 2 })])
    expect(html).toContain('<span class="muted">–</span>')
  })

  it('gives the names the room of the findings when no run has any', () => {
    const html = render([run({ id: 1, findings: 0 }), run({ id: 2, findings: 0 })])
    expect(html).not.toContain('Findings')
    expect(html).not.toContain('ln-opt-find')
  })

  it('leaves the status icon out when every row would show the same one', () => {
    expect(render([run({ id: 1 })], true)).toContain('status-icon')
    expect(render([run({ id: 1 })], false)).not.toContain('status-icon')
  })

  it('hides the optional columns by their class so a narrow panel keeps title and age', () => {
    const html = render([run({ id: 1 })])
    expect(html).toContain('ln-opt-time')
    expect(html).toContain('ln-opt-find')
  })

  it('tells the workflow and the branch under the title, so that the title has the width of its panel', () => {
    const html = render([run({ id: 1, number: 7 })])
    expect(html).toContain('ln-where">ci #7 · feat/shards<')
    expect(html).not.toMatch(/<th[^>]*>(Workflow|Branch)/)
  })

  it('leaves out the workflow when every row has the same one', () => {
    const html = renderToStaticMarkup(
      <RunLines runs={[run({ id: 1 })]} label="Runs of ci" workflow={false} />,
    )
    expect(html).toContain('ln-where">feat/shards<')
  })
})
