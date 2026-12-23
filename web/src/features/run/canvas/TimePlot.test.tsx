import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { TimePlot } from './TimePlot'

describe('the drawing of a timeline', () => {
  it('breathes while something runs, and holds still in a run that is over', () => {
    expect(renderToStaticMarkup(<TimePlot live />)).toContain('tl-ink is-live')
    expect(renderToStaticMarkup(<TimePlot live={false} />)).not.toContain('tl-ink is-live')
  })
})
