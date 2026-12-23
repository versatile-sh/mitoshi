import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { heightOf, Rows, scrollFor, windowOf } from './Rows'

const box = { rows: 10, row: 30 }

describe('a long list', () => {
  it('draws the rows in sight and a few around them', () => {
    expect(windowOf(0, box, 2000)).toEqual([0, 18])
    expect(windowOf(30_000, box, 2000)).toEqual([992, 1018])
    expect(windowOf(59_700, box, 2000)).toEqual([1982, 2000])
  })

  it('draws the end of a list that became shorter than where it was scrolled to', () => {
    expect(windowOf(30_000, box, 40)).toEqual([22, 40])
    expect(windowOf(30_000, box, 0)).toEqual([0, 0])
  })

  it('scrolls only for a row out of sight, by a little when it is near and to the middle when it is far', () => {
    expect(scrollFor(5, 0, box, 2000)).toBeNull()
    expect(scrollFor(0, 0, box, 2000)).toBeNull()
    expect(scrollFor(10, 0, box, 2000)).toBe(90)
    expect(scrollFor(1000, 0, box, 2000)).toBe(29_850)
    expect(scrollFor(98, 3000, box, 2000)).toBe(2880)
    expect(scrollFor(-1, 3000, box, 2000)).toBeNull()
  })

  it('ends so that its first row in sight is whole, and has no such end when all of it is in sight', () => {
    expect(heightOf(100, 30, 310)).toBe(3010)
    expect((heightOf(100, 30, 310) - 310) % 30).toBe(0)
    expect(heightOf(100, 30, 300)).toBe(3000)
    expect(heightOf(10, 30, 310)).toBe(300)
  })

  it('tells a screen reader how long it is and which row is chosen', () => {
    const items = Array.from({ length: 2000 }, (_, i) => `row ${i}`)
    const out = renderToStaticMarkup(
      <Rows label="Steps" items={items} picked={3} onPick={() => {}}>
        {(item) => item}
      </Rows>,
    )
    expect(out).toContain('role="listbox"')
    expect(out).toMatch(/aria-selected="true" aria-setsize="2000" aria-posinset="4"/)
    expect(out.match(/role="option"/g)?.length).toBeLessThan(40)
  })
})
