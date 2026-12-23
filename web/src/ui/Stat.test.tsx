import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import { Stat } from './Stat'

vi.stubGlobal('location', { pathname: '/', search: '' })

const base = { id: 'tile', title: 'In flight now', info: 'Runs queued or running.', value: '3' }

const card = (values: (number | null)[]): string =>
  renderToStaticMarkup(<Stat {...base} spark={{ values, label: 'Runs per day', color: 'var(--viz-1)' }} />)

describe('Stat', () => {
  describe('with a drill-down link', () => {
    const html = renderToStaticMarkup(
      <Stat {...base} drill={{ to: '/runs?status=running', label: 'Open the running runs' }} />,
    )

    it('makes the value a stretched link to the list behind it', () => {
      expect(html).toContain('href="/runs?status=running"')
      expect(html).toContain('class="route-link row-link"')
    })

    it('names the link after what it opens and the figure it carries', () => {
      expect(html).toContain('aria-label="Open the running runs: In flight now 3"')
    })
  })

  describe('with a small chart', () => {
    it('draws it in the colour of the measure', () => {
      const html = card([1, 4, 2])
      expect(html).toContain('aria-label="Runs per day"')
      expect(html).toContain('style="--spark:var(--viz-1)"')
    })

    it('keeps its room while nothing was measured', () => {
      const quiet = '<span class="spark is-quiet" aria-hidden="true"></span>'
      expect(card([])).toContain(quiet)
      expect(card([null, null])).toContain(quiet)
      expect(renderToStaticMarkup(<Stat {...base} />)).not.toContain('spark')
    })
  })

  describe('without a drill-down link', () => {
    it('renders the value as plain text', () => {
      expect(renderToStaticMarkup(<Stat {...base} />)).not.toContain('<a ')
    })
  })
})
