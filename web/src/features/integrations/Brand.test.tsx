import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { BrandMark, SinkMark, sinkBrand, type BrandName } from './Brand'

describe('BrandMark', () => {
  const names: [BrandName, string][] = [
    ['github', 'GitHub'],
    ['mcp', 'Model Context Protocol'],
    ['pagerduty', 'PagerDuty'],
    ['opsgenie', 'Opsgenie'],
    ['slack', 'Slack'],
    ['teams', 'Microsoft Teams'],
  ]
  it.each(names)('renders the %s logo with its accessible name', (brand, name) => {
    const out = renderToStaticMarkup(<BrandMark brand={brand} />)
    expect(out).toContain('role="img"')
    expect(out).toContain(`aria-label="${name}"`)
    expect(out).toContain('fill="currentColor"')
  })
})

describe('SinkMark', () => {
  it('uses the brand logo for a branded sink kind', () => {
    expect(sinkBrand('slack')).toBe('slack')
    expect(renderToStaticMarkup(<SinkMark kind="pagerduty" />)).toContain('aria-label="PagerDuty"')
  })
  it('falls back to a plain glyph for webhook, generic and unknown kinds', () => {
    for (const kind of ['webhook', 'generic', 'incident_io', 'other']) {
      expect(sinkBrand(kind)).toBeUndefined()
      expect(renderToStaticMarkup(<SinkMark kind={kind} />)).not.toContain('role="img"')
    }
  })
})
