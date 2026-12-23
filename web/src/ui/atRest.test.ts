import { describe, expect, it } from 'vite-plus/test'

const code = Object.entries(
  import.meta.glob<string>(['../**/*.ts', '../**/*.tsx', '!../**/*.test.ts', '!../**/*.test.tsx'], {
    query: '?raw',
    import: 'default',
    eager: true,
  }),
)
const sheets = Object.entries(
  import.meta.glob<string>('../**/*.css', { query: '?raw', import: 'default', eager: true }),
)

const holding = (files: [string, string][], what: RegExp): string[] =>
  files
    .filter(([, text]) => what.test(text))
    .map(([file]) => file.replace('../', ''))
    .toSorted()

const WATCH_THE_WHOLE_PAGE = ['app/scroll.ts', 'shell/useOverflowGuard.ts']

describe('what makes a page pay while nobody touches it', () => {
  it('reads the real code', () => {
    expect(code.length).toBeGreaterThan(500)
    expect(sheets.length).toBeGreaterThan(50)
  })

  it('no view transition: it draws the whole page twice and holds every click meanwhile', () => {
    expect(holding(code, /startViewTransition/)).toEqual([])
    expect(holding(sheets, /::?view-transition|view-transition-name/)).toEqual([])
  })

  it('only the scroll memory and the overflow guard hear every change of the page', () => {
    expect(holding(code, /new MutationObserver[\s\S]*subtree: true/)).toEqual(WATCH_THE_WHOLE_PAGE)
  })

  it('no blur behind a surface: the browser paints everything under it again', () => {
    expect(holding(sheets, /backdrop-filter/)).toEqual([])
  })
})

describe('a dialog that asks for something', () => {
  it('ends with the one row of actions of the kit', () => {
    const asks = code.filter(([, text]) => /<Dialog\b/.test(text) && /variant="(primary|danger)"/.test(text))
    expect(asks.length).toBeGreaterThan(2)
    expect(asks.filter(([, text]) => !text.includes('<DialogActions')).map(([file]) => file)).toEqual([])
  })
})
