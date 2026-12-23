import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import {
  drawnNext,
  FIRST_ROWS,
  firstRowsIn,
  NEXT_ROWS,
  roomWith,
  rowsWithin,
  useFirstRows,
} from './firstRows'

const same = (s: string): string => s

const rowsOf = (length: number): string[] => Array.from({ length }, (_, i) => `row ${i}`)

const List = ({ items, chosen }: { items: readonly string[]; chosen?: string | undefined }) => {
  const { rows, waiting } = useFirstRows(items, same, chosen)
  return `${rows.length} now, ${waiting} next`
}

const firstDrawing = (length: number, chosen?: string): string =>
  renderToStaticMarkup(createElement(List, { items: rowsOf(length), chosen }))

const stepsOf = (items: readonly string[], from: ReadonlySet<string> = new Set()): number[] => {
  const steps: number[] = []
  for (let drawn = from; steps.length < 100;) {
    steps.push(rowsWithin(items, drawn, same).rows.length)
    const next = drawnNext(items, drawn, same)
    if (next === drawn) break
    drawn = next
  }
  return steps
}

describe('rowsWithin', () => {
  const items = ['a', 'b', 'c', 'd', 'e']
  const all = new Set(items)

  it('draws the first rows and says how many follow', () => {
    expect(rowsWithin(items, new Set(), same, 2)).toEqual({ rows: ['a', 'b'], waiting: 3 })
  })

  it('hands back the very list once all of it is drawn', () => {
    expect(rowsWithin(items, all, same, 2).rows).toBe(items)
    expect(rowsWithin(items, new Set(), same, 5).rows).toBe(items)
  })

  describe('when the list changed', () => {
    it('keeps what is on screen, so that nothing goes away and comes back', () => {
      expect(rowsWithin(['new', ...items], all, same, 2).waiting).toBe(0)
    })

    it('leaves the rows that are new further down for the next step', () => {
      expect(rowsWithin(['a', 'x', 'y', 'z', 'b'], all, same, 2)).toEqual({
        rows: ['a', 'x', 'y', 'b'],
        waiting: 1,
      })
    })
  })
})

describe('drawnNext', () => {
  it('draws a long list whole in steps that each stay small', () => {
    const steps = stepsOf(rowsOf(1000))
    expect(steps[0]).toBe(FIRST_ROWS)
    expect(steps.at(-1)).toBe(1000)
    expect(Math.max(...steps.map((n, i) => n - (steps[i - 1] ?? 0)))).toBeLessThanOrEqual(
      FIRST_ROWS + NEXT_ROWS,
    )
  })

  it('draws every row at once when all of them are wanted', () => {
    const items = rowsOf(1000)
    expect(drawnNext(items, new Set(), same, items.length).size).toBe(1000)
  })

  it('starts over for a filter that is cleared', () => {
    const items = rowsOf(300)
    const filtered = drawnNext(items.slice(0, 4), new Set(items), same)
    expect(stepsOf(items, filtered)[0]).toBe(FIRST_ROWS)
  })

  it('comes to an end with rows that share a key', () => {
    expect(stepsOf([...rowsOf(40), ...rowsOf(40)]).at(-1)).toBe(80)
  })
})

describe('firstRowsIn', () => {
  it('fills a high window with the lowest rows there are', () => {
    expect(firstRowsIn(2160) * 28).toBeGreaterThanOrEqual(2160)
  })

  it('never draws fewer than the first rows', () => {
    expect(firstRowsIn(0)).toBe(FIRST_ROWS)
  })
})

describe('roomWith', () => {
  const items = rowsOf(1000)

  it.each([
    ['no row is open', undefined],
    ['the open row is among the first', 'row 3'],
    ['the open row is not in the list', 'gone'],
  ])('stays as it is while %s', (_, chosen) => {
    expect(roomWith(items, same, 40, chosen)).toBe(40)
  })

  it('reaches past an open row that lies further down', () => {
    expect(roomWith(items, same, 40, 'row 500')).toBe(520)
  })
})

describe('useFirstRows', () => {
  it('draws no more than the first rows of a long list at once', () => {
    expect(firstDrawing(FIRST_ROWS + 20)).toBe(`${FIRST_ROWS} now, 20 next`)
  })

  it('draws as far as the row that a link opens', () => {
    expect(firstDrawing(1000, 'row 500')).toBe(`${500 + FIRST_ROWS / 2} now, ${500 - FIRST_ROWS / 2} next`)
  })

  it('draws a short list whole', () => {
    expect(firstDrawing(5)).toBe('5 now, 0 next')
  })
})
