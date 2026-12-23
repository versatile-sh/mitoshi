import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { NoPast } from './TestPast'

const said = (code: string, status: number): string =>
  renderToStaticMarkup(<NoPast error={{ status, data: { code, title: 't', status } }} />)

describe('a test without a history to show', () => {
  it('has none when nothing is stored', () => {
    expect(said('not_found', 404)).toContain('No earlier result is stored.')
  })

  it('says that it could not be read when the question failed', () => {
    for (const html of [said('timed_out', 504), said('upstream_unavailable', 502)]) {
      expect(html).toContain('could not be read')
      expect(html).not.toContain('stored')
    }
  })
})
