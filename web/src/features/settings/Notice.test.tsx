import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import { Notice } from './Notice'

const html = (guide?: Parameters<typeof Notice>[0]['guide']): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <Notice tab="ai" title="The assistant is not set up" why="Its operator turns it on." guide={guide} />
    </Provider>,
  )

beforeEach(() => vi.stubGlobal('location', { pathname: '/settings/ai', search: '', href: '' }))
afterEach(() => vi.unstubAllGlobals())

describe('a section that has nothing to show', () => {
  it('says why, and offers no button that does nothing', () => {
    const out = html()
    expect(out).toContain('The assistant is not set up')
    expect(out).toContain('Its operator turns it on.')
    expect(out).not.toContain('st-guide')
  })

  it('offers the guide that says how to get it', () => {
    expect(html({ label: 'How to turn it on', slug: '18-ai-assistant' })).toMatch(
      /<button[^>]*st-guide[^>]*>.*How to turn it on/,
    )
  })
})
