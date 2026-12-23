import { renderToStaticMarkup } from 'react-dom/server'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { resetPrefs, setPref } from '../../../lib/prefs'
import { CacheNotes } from './CacheNotes'
import { Legend, type Hits } from './Legend'
import { marksOf, type LegendKey } from './legend'
import type { CacheCount, Piece, Tone } from './strip'

const marks: LegendKey[] = ['work', 'hit', 'part', 'miss']

const legend = (hits?: Hits): string => renderToStaticMarkup(<Legend marks={marks} hits={hits} />)

const caches: CacheCount = {
  hit: 3,
  miss: 1,
  first: { job: 7, step: 2 },
  firstHit: { job: 8, step: 4 },
}

const notes = (always?: boolean, of = caches): string =>
  renderToStaticMarkup(<CacheNotes caches={of} nameOf={(id) => `job ${id}`} always={always ?? false} />)

const textOf = (html: string): string => html.replaceAll(/<[^>]*>/g, ' ').replaceAll(/\s+/g, ' ')

beforeEach(() => {
  const kept = new Map<string, string>()
  vi.stubGlobal('localStorage', {
    getItem: (key: string) => kept.get(key) ?? null,
    setItem: (key: string, value: string) => kept.set(key, value),
    removeItem: (key: string) => kept.delete(key),
  })
})

afterEach(() => {
  resetPrefs()
  vi.unstubAllGlobals()
})

const piece = (tone: Tone): Piece => ({ key: 1, tone, seconds: 1, from: 0, steps: [], use: null })

describe('marksOf', () => {
  it('lists each mark that is on screen once, in the order of the legend', () => {
    expect(marksOf([piece('fail'), piece('work'), piece('fail'), piece('miss')])).toEqual([
      'work',
      'miss',
      'fail',
    ])
  })

  it('adds what is drawn besides the pieces, and explains nothing on an empty screen', () => {
    expect(marksOf([piece('work')], ['now', 'crit'])).toEqual(['work', 'crit', 'now'])
    expect(marksOf([])).toEqual([])
  })
})

describe('Legend', () => {
  describe('with the hits of a run', () => {
    it('offers them as a button that is off at first and says how many there are', () => {
      const out = legend(41)
      expect(out).toContain('aria-pressed="false"')
      expect(textOf(out)).toContain('Cache hit 41')
      expect(out).not.toContain('Partial hit')
    })

    it('names the partial ones too once they are on', () => {
      setPref('cacheHits', 'shown')
      const out = legend(41)
      expect(out).toContain('aria-pressed="true"')
      expect(out).toContain('Partial hit')
    })
  })

  describe('with a run that hit nothing', () => {
    it('says so as plain text, with nothing to press', () => {
      const out = legend(0)
      expect(textOf(out)).toContain('Cache hit 0')
      expect(out).not.toMatch(/<button|tabindex|aria-pressed/)
    })
  })

  describe('while nobody knows the hits', () => {
    it('has the button, without a number', () => {
      const out = legend(null)
      expect(out).toContain('<button')
      expect(textOf(out)).toContain('Cache hit Cache miss')
    })
  })

  describe('without the facts of the caches', () => {
    it('has no button', () => {
      expect(legend()).not.toContain('<button')
    })
  })
})

describe('CacheNotes', () => {
  it('shows the misses alone until the reader asks for the hits', () => {
    expect(notes()).toContain('data-job="7" data-piece="2"')
    expect(notes()).not.toContain('is-hit')
  })

  it('leads to the first step that hit once they are asked for', () => {
    setPref('cacheHits', 'shown')
    expect(notes()).toMatch(/is-hit" data-job="8" data-piece="4" data-full="3 cache hits"/)
  })

  it('keeps them where their room is there anyway', () => {
    expect(notes(true)).toContain('is-hit')
  })

  it('never says that nothing hit where the hits only made room for something else', () => {
    expect(notes(true, { ...caches, hit: 0 })).not.toContain('is-hit')
  })
})
