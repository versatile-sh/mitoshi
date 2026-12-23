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

  describe('with a state in words', () => {
    const { value: _none, ...rest } = base
    const html = renderToStaticMarkup(
      <Stat
        {...rest}
        words="2 required failing"
        drill={{ to: '/runs', label: 'Open the pipeline' }}
        parts={{ segments: [{ tone: 'danger', count: 2, label: 'failed' }], label: '2 checks: 2 failed' }}
      />,
    )

    it('sets them as words, not as a figure', () => {
      expect(html).toContain('class="stat-value is-words"')
      expect(html).toContain('>2 required failing</a>')
      expect(html).toContain('aria-label="Open the pipeline: In flight now 2 required failing"')
    })

    it('shows how the whole divides at its foot', () => {
      expect(html).toMatch(/class="rollup"[^>]*aria-label="2 checks: 2 failed"/)
    })
  })

  describe('without a drill-down link', () => {
    it('renders the value as plain text', () => {
      expect(renderToStaticMarkup(<Stat {...base} />)).not.toContain('<a ')
    })
  })
})
