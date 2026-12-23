import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { FIRST_ROWS, firstRowsOf, useFirstRows } from './firstRows'

const same = (s: string): string => s

const List = ({ items }: { items: readonly string[] }) => {
  const { rows, waiting } = useFirstRows(items, same)
  return `${rows.length} now, ${waiting} next`
}

const firstDrawing = (length: number): string =>
  renderToStaticMarkup(createElement(List, { items: Array.from({ length }, (_, i) => `row ${i}`) }))

describe('firstRowsOf', () => {
  const items = ['a', 'b', 'c', 'd', 'e']

  it('draws the first rows and says how many follow', () => {
    expect(firstRowsOf(items, [], same, 2)).toEqual({ rows: ['a', 'b'], waiting: 3 })
  })

  it('hands back the very list once it was drawn whole', () => {
    expect(firstRowsOf(items, items, same, 2).rows).toBe(items)
  })

  it('hands back a short list as it is', () => {
    expect(firstRowsOf(items, [], same, 5)).toEqual({ rows: items, waiting: 0 })
  })

  describe('when the list changed', () => {
    it('keeps what is on screen, so that nothing goes away and comes back', () => {
      expect(firstRowsOf(['new', ...items], items, same, 2)).toEqual({
        rows: ['new', 'a', 'b', 'c', 'd', 'e'],
        waiting: 0,
      })
    })

    it('leaves the rows that are new further down for the second step', () => {
      expect(firstRowsOf(['a', 'b', 'c', 'x', 'y', 'e'], items, same, 2)).toEqual({
        rows: ['a', 'b', 'c', 'e'],
        waiting: 2,
      })
    })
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
