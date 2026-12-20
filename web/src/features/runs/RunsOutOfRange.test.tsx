import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import type { RunSummary } from '../../model/types'
import { RunsOutOfRange } from './RunsOutOfRange'

vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => 'range=24h',
}))

const NOW = Date.parse('2026-12-20T12:00:00Z')

const run = (createdAt: string): RunSummary => ({
  provider: 'github',
  repo: 'o/r',
  id: 1,
  attempt: 1,
  workflow: 'ci',
  status: 'completed',
  conclusion: 'success',
  created_at: createdAt,
  duration_s: 10,
  jobs_done: 1,
  jobs_total: 1,
  findings: 0,
})

describe('RunsOutOfRange', () => {
  describe('with runs older than the time range', () => {
    const html = renderToStaticMarkup(
      <RunsOutOfRange
        runs={[run('2026-12-19T16:00:00Z'), run('2026-12-18T12:00:00Z')]}
        now={NOW}
      />,
    )

    it('names the range', () => {
      expect(html).toContain('No runs in the last 24 hours')
    })

    it('says when the newest run ran', () => {
      expect(html).toContain('The last run was 20 h ago.')
    })

    it('offers the next wider range', () => {
      expect(html).toContain('Show the last 7 days')
    })
  })
})
