import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import { Stat } from './Stat'

vi.stubGlobal('location', { hash: '', search: '' })

const base = { id: 'tile', title: 'In flight now', info: 'Runs queued or running.', value: '3' }

describe('Stat', () => {
  describe('with a drill-down link', () => {
    const html = renderToStaticMarkup(<Stat {...base} drill={{ to: '#/runs?status=running', label: 'Open the running runs' }} />)

    it('makes the value a stretched link to the list behind it', () => {
      expect(html).toContain('href="#/runs?status=running"')
      expect(html).toContain('class="route-link row-link"')
    })

    it('names the link after what it opens and the figure it carries', () => {
      expect(html).toContain('aria-label="Open the running runs: In flight now 3"')
    })
  })

  describe('without a drill-down link', () => {
    it('renders the value as plain text', () => {
      expect(renderToStaticMarkup(<Stat {...base} />)).not.toContain('<a ')
    })
  })
})
