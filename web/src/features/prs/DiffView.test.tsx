import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { BLOCK_ROWS, DiffView } from './DiffView'

const patch = (lines: number): string =>
  [`@@ -0,0 +1,${lines} @@`, ...Array.from({ length: lines }, (_, i) => `+line ${i + 1}`)].join('\n')

const view = (lines: number, lazy: boolean): string =>
  renderToStaticMarkup(
    <DiffView patch={patch(lines)} lang={null} highlighter={null} label="Changes" lazy={lazy} />,
  )

const count = (html: string, name: string): number => html.split(`class="${name}`).length - 1

const total = (html: string, name: string): number =>
  [...html.matchAll(new RegExp(`--diff-${name}:(\\d+)`, 'g'))].reduce((n, m) => n + Number(m[1]), 0)

describe('DiffView', () => {
  it('holds the height of every row of a long diff until it comes near the screen', () => {
    const html = view(1_000, true)
    expect(count(html, 'diff-row')).toBe(0)
    expect(count(html, 'diff-gap')).toBe(Math.ceil(1_001 / BLOCK_ROWS))
    expect(total(html, 'lines')).toBe(1_000)
    expect(total(html, 'hunks')).toBe(1)
  })

  it('shows a short diff whole, also in a huge pull request', () => {
    const html = view(100, true)
    expect(count(html, 'diff-row')).toBe(100)
    expect(count(html, 'diff-gap')).toBe(0)
  })

  it('shows a long diff whole when the pull request is small enough', () => {
    expect(count(view(900, false), 'diff-row')).toBe(900)
  })
})
