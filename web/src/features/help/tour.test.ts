import { describe, expect, it } from 'vite-plus/test'
import { tourStopsOf } from './tour'
import { TOURS } from './tourSteps'

const titles = (id: keyof typeof TOURS, seen: (target: string) => boolean): string[] =>
  tourStopsOf(id, (stop) => seen(stop.target)).flatMap((i) => TOURS[id][i]?.title ?? [])

const all = (id: keyof typeof TOURS): string[] => [...new Set(TOURS[id].map((s) => s.title))]

describe('the stops of a tour', () => {
  it('leaves out a stop that has nothing to point at', () => {
    expect(titles('home', (t) => t !== '#home-attention')).not.toContain('Start here when something broke')
  })

  it('shows one form of a stop, the first that can be seen', () => {
    expect(titles('home', () => true)).toEqual(all('home'))
    expect(titles('run', (t) => t !== '#top-insights')).toEqual(all('run'))
    expect(titles('home', (t) => t !== '#help-button')).toEqual(all('home'))
  })

  it('has no stop when nothing it points at is on the page', () => {
    expect(titles('run', () => false)).toEqual([])
  })
})
