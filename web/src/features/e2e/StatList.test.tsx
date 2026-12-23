import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { MOST_ROWS } from './parts'
import { NextRows } from './StatList'

const code = import.meta.glob<string>(['../{e2e,flaky,livetests,interface}/*.tsx', '!../**/*.test.tsx'], {
  query: '?raw',
  import: 'default',
  eager: true,
})

const end = (rows: number, hasNextPage = true) =>
  renderToStaticMarkup(
    <NextRows
      rows={rows}
      query={{
        isError: false,
        refetch: () => {},
        hasNextPage,
        isFetchingNextPage: false,
        fetchNextPage: () => {},
      }}
    />,
  )

describe('the end of a list that comes page by page', () => {
  it('offers the next rows, and from the most rows on says where the rest of them are', () => {
    expect(end(50)).toContain('Show 50 more')
    expect(end(MOST_ROWS - 1)).toContain('Show 50 more')
    expect(end(MOST_ROWS)).toContain('The first 300 rows are shown. The CSV file has all of them.')
    expect(end(MOST_ROWS)).not.toContain('<button')
    expect(end(50, false)).toBe('')
  })

  it('is the only place that asks for another page, so that no list of tests grows without an end', () => {
    expect(Object.keys(code).length).toBeGreaterThan(40)
    const asks = Object.entries(code).filter(([, text]) => text.includes('fetchNextPage()'))
    expect(asks.map(([file]) => file)).toEqual(['./StatList.tsx'])
  })
})
