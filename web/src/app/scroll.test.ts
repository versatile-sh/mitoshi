import { describe, expect, it, vi } from 'vite-plus/test'
import { createScrollBook, followOffset, scrollIdentity } from './scroll'

describe('scrollIdentity', () => {
  it('is the path and the tab, so a selection inside a tab keeps the scroll', () => {
    expect(scrollIdentity('/run/o/r/1/1?tab=jobs&job=5')).toBe('/run/o/r/1/1?tab=jobs')
    expect(scrollIdentity('/run/o/r/1/1?tab=jobs&job=7')).toBe('/run/o/r/1/1?tab=jobs')
    expect(scrollIdentity('/run/o/r/1/1?tab=insights')).toBe('/run/o/r/1/1?tab=insights')
  })
  it('keeps the page of a list while a test of it opens, changes and closes', () => {
    const list = scrollIdentity('/run/o/r/1/1?tab=tests&outcome=failed')
    expect(list).toBe('/run/o/r/1/1?tab=tests')
    expect(scrollIdentity('/run/o/r/1/1?tab=tests&outcome=failed&test=a')).toBe(list)
    expect(scrollIdentity('/run/o/r/1/1?tab=tests&test=a&retry=2')).toBe(list)
    expect(scrollIdentity('/run/o/r/1/1?tab=tests&test=b')).toBe(list)
  })

  it('tells a test from its replay, but not two steps of that replay', () => {
    const replay = scrollIdentity('/run/o/r/1/1?tab=tests&test=a&replay=1')
    expect(replay).not.toBe(scrollIdentity('/run/o/r/1/1?tab=tests&test=a'))
    expect(scrollIdentity('/run/o/r/1/1?tab=tests&test=a&replay=9&show=console')).toBe(replay)
  })
  it('tells two pages apart', () => {
    expect(scrollIdentity('/r/o/r/runs')).not.toBe(scrollIdentity('/r/o/r/prs'))
    expect(scrollIdentity('/')).toBe('/')
  })
})

describe('createScrollBook', () => {
  it('opens a new page at the top', () => {
    const book = createScrollBook()
    expect(book.visit('a', 'home', 0)).toBe(0)
    book.record(480)
    expect(book.visit('b', 'run/1', 480)).toBe(0)
  })

  it('returns to where a page was left on back and forward', () => {
    const book = createScrollBook()
    book.visit('a', 'home', 0)
    book.record(480)
    book.visit('b', 'run/1', 480)
    book.record(120)
    expect(book.visit('a', 'home', 120)).toBe(480)
    expect(book.visit('b', 'run/1', 480)).toBe(120)
  })

  it('tells the way back from a new entry and from the one on screen', () => {
    const book = createScrollBook()
    expect(book.knows('a')).toBe(false)
    book.visit('a', 'logs', 0)
    expect(book.knows('a')).toBe(false)
    expect(book.knows('b')).toBe(false)
    book.visit('b', 'logs', 0)
    expect(book.knows('a')).toBe(true)
    expect(book.knows('b')).toBe(false)
  })

  it('forgets the oldest history entries past the cap', () => {
    const book = createScrollBook()
    book.visit('k0', 'p0', 0)
    book.record(90)
    for (let i = 1; i <= 200; i += 1) book.visit(`k${i}`, `p${i}`, 0)
    expect(book.visit('k0', 'p0', 0)).toBe(0)
    expect(book.visit('k200', 'p200', 0)).toBe(0)
  })

  it('keeps the scroll while a selection changes inside the same page', () => {
    const book = createScrollBook()
    book.visit('a', 'run/1?tab=jobs', 0)
    book.record(300)
    expect(book.visit('b', 'run/1?tab=jobs', 300)).toBeNull()
    book.record(310)
    expect(book.visit('a', 'run/1?tab=jobs', 310)).toBe(300)
  })

  it('opens the page of another tab at the top', () => {
    const book = createScrollBook()
    book.visit('a', 'run/1?tab=jobs', 0)
    book.record(300)
    expect(book.visit('b', 'run/1?tab=insights', 300)).toBe(0)
  })

  it('leaves the reader in place when the address of the entry is rewritten for a selection', () => {
    const book = createScrollBook()
    book.visit('a', 'run/1?tab=tests&test=x', 0)
    book.record(200)
    expect(book.visit('a', 'run/1?tab=tests&test=x', 240)).toBeNull()
    book.visit('b', 'home', 240)
    expect(book.visit('a', 'run/1?tab=tests&test=x', 0)).toBe(240)
  })

  it('opens another page at the top also when it takes the place of the entry', () => {
    const book = createScrollBook()
    book.visit('a', 'repo/runs', 0)
    book.record(300)
    expect(book.visit('a', 'repo/prs', 300)).toBe(0)
  })
})

const fixture = (height: number) => {
  const box = {
    scrollHeight: height,
    clientHeight: 100,
    top: 0,
    scrollTo(o: ScrollToOptions) {
      this.top = o.top ?? 0
    },
  }
  let change: (() => void) | null = null
  const watch = (cb: () => void) => {
    change = cb
    return () => {
      change = null
    }
  }
  return { box, watch, fire: () => change?.() }
}

describe('followOffset', () => {
  it('keeps trying until the content is tall enough', () => {
    const { box, watch, fire } = fixture(150)
    let done = 0
    followOffset(box, 900, watch, () => (done += 1))
    expect(box.top).toBe(50)
    box.scrollHeight = 400
    fire()
    expect(box.top).toBe(300)
    expect(done).toBe(0)
    box.scrollHeight = 1200
    fire()
    expect(box.top).toBe(900)
    expect(done).toBe(1)
  })

  it('stops watching once it has landed', () => {
    const { box, watch, fire } = fixture(2000)
    let done = 0
    followOffset(box, 500, watch, () => (done += 1))
    box.scrollHeight = 3000
    fire()
    expect(box.top).toBe(500)
    expect(done).toBe(1)
  })

  it('gives up after the cap when the content never grows', () => {
    vi.useFakeTimers()
    const { box, watch } = fixture(150)
    let done = 0
    followOffset(box, 900, watch, () => (done += 1), 5000)
    vi.advanceTimersByTime(4999)
    expect(done).toBe(0)
    vi.advanceTimersByTime(1)
    expect(done).toBe(1)
    vi.useRealTimers()
  })

  it('stops when told to', () => {
    const { box, watch, fire } = fixture(150)
    let done = 0
    const stop = followOffset(box, 900, watch, () => (done += 1))
    stop()
    box.scrollHeight = 5000
    fire()
    expect(done).toBe(1)
    expect(box.top).toBe(50)
  })
})
