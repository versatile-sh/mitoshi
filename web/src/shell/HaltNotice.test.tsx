import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { BUDGET_DOC } from '../features/fleet/budget'
import { HaltNoticeView } from './HaltNotice'

describe('HaltNoticeView', () => {
  const html = renderToStaticMarkup(<HaltNoticeView halt={{ kind: 'budget', until: new Date('2026-12-19T22:30:00Z') }} />)

  it('is a quiet status, not an alert', () => {
    expect(html).toContain('role="status"')
    expect(html).not.toContain('role="alert"')
  })

  it('says when fetching resumes and that stored runs stay visible', () => {
    expect(html).toMatch(/resumes at \d\d:\d\d/)
    expect(html).toContain('stored runs stay visible')
  })

  it('links the documentation of the budget setting', () => {
    expect(html).toContain(`href="${BUDGET_DOC}"`)
  })
})
