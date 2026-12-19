import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { Age } from './Age'

describe('Age', () => {
  const at = new Date(Date.now() - 3 * 3600 * 1000).toISOString()
  const html = renderToStaticMarkup(<Age at={at} />)

  it('reads the instant as a time element', () => {
    expect(html).toMatch(new RegExp(`<time date[tT]ime="${at}">`))
  })
  it('shows the short form and hides it from a screen reader', () => {
    expect(html).toContain('<span aria-hidden="true">3h</span>')
  })
  it('spells the age out for a screen reader', () => {
    expect(html).toContain('<span class="visually-hidden">3 h ago</span>')
  })
})
