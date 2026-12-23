import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { onPlace, place, push } from '../../app/address'
import { openBrowser } from '../../app/address.fixture'
import { parseRoute } from '../../app/route'
import { leaveTour, skipStop, startTour, stepTour, stopTour, tourStopsOf, tourStore } from './tour'
import { TOURS } from './tourSteps'

const sources = Object.values(
  import.meta.glob<string>(['../../**/*.tsx', '!../../**/*.test.tsx'], {
    query: '?raw',
    import: 'default',
    eager: true,
  }),
).join('\n')

const titles = (id: keyof typeof TOURS, seen: (target: string) => boolean): string[] =>
  tourStopsOf(id, (stop) => seen(stop.target))

const all = (id: keyof typeof TOURS): string[] => [...new Set(TOURS[id].map((s) => s.title))]

const RUN = '/run/acme/web/7/1'

/** A page at an address: it opens on a tab of its own unless the address names one, and its tabs show what each stop points at, except what it lacks. */
const openPage = (address: string, opensOn: string, lacks: readonly string[] = []) => {
  const browser = openBrowser(address)
  const tab = (): string => new URLSearchParams(location.search).get('tab') ?? opensOn
  const has = (selector: string): boolean => {
    const stop = Object.values(TOURS)
      .flat()
      .find(({ target }) => target === selector)
    return !lacks.includes(selector) && (stop?.tab === undefined || stop.tab === tab())
  }
  vi.stubGlobal('document', {
    getElementById: (id: string) => ({ getAttribute: () => String(id.endsWith(`-tab-${tab()}`)) }),
    querySelector: (selector: string) => (has(selector) ? { getClientRects: () => [{}] } : null),
  })
  return browser
}

const told = (): string | undefined => {
  const tour = tourStore.get()
  return tour?.stops[tour.at]
}

/** The place the reader sees at each stop, from the one on screen to the last. */
const placesToTheEnd = (): string[] => {
  const seen = [place()]
  for (let stop = told(); ; stop = told()) {
    stepTour(1)
    if (told() === stop) return seen
    seen.push(place())
  }
}

afterEach(() => {
  stopTour()
  vi.unstubAllGlobals()
})

const tabsOf = (id: keyof typeof TOURS): string[] => [...new Set(TOURS[id].flatMap(({ tab }) => tab ?? []))]

describe('the stops of a tour', () => {
  it('leaves out a stop that has nothing to point at', () => {
    expect(titles('home', (t) => t !== '#home-attention')).not.toContain('Start here when something broke')
  })

  it('shows one form of a stop, the first that can be seen', () => {
    expect(titles('home', () => true)).toEqual(all('home'))
    expect(titles('run', (t) => t !== '#top-insights')).toEqual(all('run'))
    expect(titles('home', (t) => t !== '#help-button')).toEqual(all('home'))
  })

  it('points at panels that a page still has', () => {
    const ids = Object.values(TOURS).flatMap((stops) =>
      stops.flatMap(({ target }) => /^#(?!.*-tab-)([\w-]+)$/.exec(target)?.[1] ?? []),
    )
    expect(ids.length).toBeGreaterThan(3)
    expect(ids.filter((id) => !sources.includes(`id="${id}"`))).toEqual([])
  })

  it('names tabs that a run and Home have', () => {
    expect(tabsOf('run').map((tab) => parseRoute(`${RUN}?tab=${tab}`))).toEqual(
      tabsOf('run').map((tab) => expect.objectContaining({ name: 'run', tab })),
    )
    expect(tabsOf('home')).toEqual(['overview'])
    expect(parseRoute('/')).toEqual({ name: 'overview' })
  })

  it('has no stop when nothing it points at is on the page', () => {
    expect(titles('run', () => false)).toEqual([])
  })
})

describe('a tour that needs another tab', () => {
  it('is whole for a failed run, which opens on its failures, and Back leads there again', () => {
    const browser = openPage(RUN, 'failures')
    expect(startTour('run')).toBe(true)
    expect(tourStore.get()?.stops).toEqual(all('run'))
    const summary = `${RUN}?tab=summary`
    expect(placesToTheEnd()).toEqual([RUN, RUN, summary, summary, summary])
    browser.back()
    expect(place()).toBe(RUN)
  })

  it('leaves one entry in the history, however many tabs it opens', () => {
    const start = `${RUN}?tab=artifacts`
    const browser = openPage(start, 'failures')
    startTour('run')
    const summary = `${RUN}?tab=summary`
    expect(placesToTheEnd()).toEqual([start, `${RUN}?tab=failures`, summary, summary, summary])
    browser.back()
    expect(place()).toBe(start)
  })

  it('starts on the Overview from any tab of Home', () => {
    openPage('/?tab=breakdown', 'overview')
    startTour('home')
    expect(place()).toBe('/')
    expect(tourStore.get()?.stops).toEqual(all('home'))
  })

  it('tells of the failures only when the tab counts some', () => {
    const counts = '#run-tab-failures .tab-count'
    expect(sources).toContain('className="tab-count')
    openPage(RUN, 'summary', [counts])
    startTour('run')
    expect(tourStore.get()?.stops).toEqual(all('run').filter((title) => title !== 'What broke the build'))
    expect(placesToTheEnd()).toEqual([RUN, RUN, RUN, RUN])
  })

  it('goes on without a stop that its tab turned out not to have', () => {
    openPage(RUN, 'summary')
    startTour('run')
    stepTour(1)
    skipStop()
    expect(told()).toBe('Duration is not machine time')
    placesToTheEnd()
    skipStop()
    expect(told()).toBe('What took the time')
  })

  it('ends when the reader goes elsewhere, and not when it opens a tab itself', () => {
    openPage(RUN, 'summary')
    const unhear = onPlace(leaveTour)
    startTour('run')
    stepTour(1)
    expect(place()).toBe(`${RUN}?tab=failures`)
    expect(told()).toBe('What broke the build')
    push(`${RUN}?tab=jobs`)
    expect(tourStore.get()).toBeNull()
    unhear()
  })
})
