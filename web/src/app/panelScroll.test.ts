import { describe, expect, it } from 'vite-plus/test'
import { createPanelBook, putBack } from './panelScroll'

const placesOf = (places: ReadonlyMap<string, number> | null) => (places ? Object.fromEntries(places) : null)

describe('createPanelBook', () => {
  it('returns to where each panel was left', () => {
    const book = createPanelBook()
    book.visit('a', '/runs')
    book.record('fleet-runs cell-body', 1500)
    expect(placesOf(book.visit('b', '/run/1'))).toEqual({})
    book.record('job cell-body', 40)
    expect(placesOf(book.visit('a', '/runs'))).toEqual({ 'fleet-runs cell-body': 1500 })
    expect(placesOf(book.visit('b', '/run/1'))).toEqual({ 'job cell-body': 40 })
  })

  it('leaves the panels alone while a selection changes inside the same page', () => {
    const book = createPanelBook()
    book.visit('a', '/run/1?tab=jobs')
    book.record('jobs-master cell-body', 300)
    expect(book.visit('b', '/run/1?tab=jobs')).toBeNull()
    expect(placesOf(book.visit('c', '/runs'))).toEqual({})
    expect(placesOf(book.visit('b', '/run/1?tab=jobs'))).toEqual({ 'jobs-master cell-body': 300 })
  })

  it('forgets a panel that went back to its top', () => {
    const book = createPanelBook()
    book.visit('a', '/runs')
    book.record('fleet-runs cell-body', 1500)
    book.record('fleet-runs cell-body', 0)
    book.visit('b', '/run/1')
    expect(placesOf(book.visit('a', '/runs'))).toEqual({})
  })

  it('opens another page at the top also when it takes the place of the entry', () => {
    const book = createPanelBook()
    book.visit('a', '/r/acme/web/runs')
    book.record('fleet-runs cell-body', 700)
    expect(placesOf(book.visit('a', '/r/acme/web/prs'))).toEqual({})
  })

  it('forgets the oldest entries past the cap', () => {
    const book = createPanelBook()
    book.visit('k0', '/p0')
    book.record('list cell-body', 90)
    for (let i = 1; i <= 200; i += 1) book.visit(`k${i}`, `/p${i}`)
    expect(placesOf(book.visit('k0', '/p0'))).toEqual({})
  })
})

const panel = (scrollHeight: number) => {
  const box = {
    scrollHeight,
    clientHeight: 100,
    top: 0,
    scrollTo: (to?: ScrollToOptions | number) => {
      if (typeof to === 'object') box.top = to.top ?? 0
    },
  }
  return box
}

describe('putBack', () => {
  it('puts back the panels that are there and long enough, and says which are missing', () => {
    const [long, short] = [panel(2000), panel(300)]
    const left = putBack(
      new Map([
        ['long', 900],
        ['short', 900],
        ['late', 50],
      ]),
      (name) => (name === 'long' ? long : name === 'short' ? short : null),
    )
    expect(long.top).toBe(900)
    expect(short.top).toBe(200)
    expect([...left.keys()]).toEqual(['short', 'late'])
  })

  it('leaves a panel alone that has nothing to scroll yet', () => {
    const empty = panel(100)
    expect(putBack(new Map([['list', 400]]), () => empty).size).toBe(1)
    expect(empty.top).toBe(0)
  })
})
