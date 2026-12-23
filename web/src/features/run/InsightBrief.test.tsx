import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { InsightBrief } from './Insights'
import { finding } from './testViews'

const to = ({ id }: { id: string }): string => `#/run/o/r/1/1?tab=insights&open=${id}`

const rows = [
  finding({ id: 'F1', severity: 'critical', savings: { seconds: 720, usd: null } }),
  finding({
    id: 'F2',
    severity: 'medium',
    title: 'Cache misses',
    detector: 'PAR006',
    savings: { seconds: null, usd: 0.4 },
  }),
  finding({ id: 'F3', severity: 'info', detector: 'PAR006', title: 'No saving' }),
]

const html = renderToStaticMarkup(<InsightBrief list={rows} to={to} />)

describe('InsightBrief', () => {
  it('is one row per finding, each a single link that opens this finding and no other', () => {
    expect(html.match(/<li class="brief-row"/g)).toHaveLength(3)
    expect([...html.matchAll(/<a [^>]*href="[^"]*open=(\w+)"/g)].map((m) => m[1])).toEqual(['F1', 'F2', 'F3'])
  })

  it('cuts the title to one line and never uses the native title', () => {
    expect(html).toContain('class="route-link brief-title row-link clip"')
    expect(html).not.toContain(' title="')
  })

  it('gives the full text to the kit tooltip for assistive technology', () => {
    expect(html).toContain('aria-description=')
    expect(html).toContain('macOS shards are unbalanced')
  })

  it('shows the saving as one short phrase and nothing when there is none', () => {
    expect(html).toContain('saves ~12 min')
    expect(html).toContain('saves ~$0.40')
    expect(html.match(/brief-save/g)).toHaveLength(2)
  })
})
