import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { drawnNext, FIRST_ROWS, NEXT_ROWS, rowsWithin, useFirstRows } from './firstRows'

const same = (s: string): string => s

const rowsOf = (length: number): string[] => Array.from({ length }, (_, i) => `row ${i}`)

const List = ({ items }: { items: readonly string[] }) => {
  const { rows, waiting } = useFirstRows(items, same)
  return `${rows.length} now, ${waiting} next`
}

const firstDrawing = (length: number): string =>
  renderToStaticMarkup(createElement(List, { items: rowsOf(length) }))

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

  it('starts over for a filter that is cleared', () => {
    const items = rowsOf(300)
    const filtered = drawnNext(items.slice(0, 4), new Set(items), same)
    expect(stepsOf(items, filtered)[0]).toBe(FIRST_ROWS)
  })

  it('comes to an end with rows that share a key', () => {
    expect(stepsOf([...rowsOf(40), ...rowsOf(40)]).at(-1)).toBe(80)
  })
})

describe('useFirstRows', () => {
  it('draws no more than the first rows of a long list at once', () => {
    expect(firstDrawing(FIRST_ROWS + 20)).toBe(`${FIRST_ROWS} now, 20 next`)
  })

  it('draws a short list whole', () => {
    expect(firstDrawing(5)).toBe('5 now, 0 next')
  })
})
