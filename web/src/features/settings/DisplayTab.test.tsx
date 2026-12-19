import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { Row } from './DisplayTab'

describe('Row', () => {
  it('is a plain row by default', () => {
    const out = renderToStaticMarkup(
      <Row label="Theme">
        <button type="button">Light</button>
      </Row>,
    )
    expect(out).toMatch(/^<div class="st-row">/)
  })

  it('is one label around its text and its control when it opens a picker, so the text is a click target', () => {
    const out = renderToStaticMarkup(
      <Row label="Time zone" hint="Used for clock times." opens>
        <button type="button">UTC</button>
      </Row>,
    )
    expect(out).toMatch(/^<label class="st-row">/)
    expect(out).toContain('Time zone')
    expect(out).toContain('<button type="button">UTC</button>')
  })
})
