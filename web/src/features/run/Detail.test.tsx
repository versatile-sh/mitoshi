import type { ReactNode } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import { Detail } from './Detail'
import css from './detail-sheet.css?raw'

vi.mock('../../lib/media', () => ({ useMedia: () => true }))
vi.mock('../../ui', async (original) => ({
  ...(await original<typeof import('../../ui')>()),
  Drawer: ({ children }: { children: ReactNode }) => <div role="dialog">{children}</div>,
}))

const sheet = (views?: ReactNode): string =>
  renderToStaticMarkup(
    <Detail
      id="job"
      title="unit"
      picked
      views={views}
      tools={<a href="https://example.com">On GitHub</a>}
      onClose={() => {}}
    >
      <p>Steps</p>
    </Detail>,
  )

describe('Detail as a sheet', () => {
  it('ends the row of its switch with the tools, so that no line holds one icon alone', () => {
    const html = sheet(<span>Steps or log</span>)
    expect(html).toMatch(/class="sheet-views"><span>Steps or log<\/span><div class="sheet-tools"><a /)
    expect(html).not.toContain('drawer-tools')
  })

  it('keeps the tools beside the button that closes it when there is nothing to switch', () => {
    const html = sheet()
    expect(html).toMatch(/drawer-tools"><a .*drawer-close/)
    expect(html).not.toContain('sheet-views')
    expect(css).toMatch(/\.run-sheet \.drawer-head \{\s*grid-template: 'titles tools close' /)
  })
})
