import { describe, expect, it } from 'vite-plus/test'
import { judgeRows, scanRows, type RowAllow } from './rowLinks.ts'

const lines = (n: number): string => '\n'.repeat(n)

describe('scanRows', () => {
  it('flags a keyed table row whose only link has no stretched link', () => {
    const source = `<tbody>{rows.map((r) => (
  <tr key={r.id}>
    <td><ClipLink to={r.to} tip={r.name}>{r.name}</ClipLink></td>
    <td>{r.age}</td>
  </tr>
))}</tbody>`
    expect(scanRows('a.tsx', source)).toEqual([{ file: 'a.tsx', line: 2, tag: 'tr', links: 1 }])
  })

  it('passes a row whose link is a stretched link', () => {
    const source = `<tr key={r.id}><td><ClipLink className="ln-name row-link" to={r.to} tip="x">x</ClipLink></td></tr>`
    expect(scanRows('a.tsx', source)).toEqual([])
  })

  it('flags a keyed list item the same way', () => {
    const source = `<ul>{items.map((i) => <li key={i}><RouteLink to={i}>{i}</RouteLink></li>)}</ul>`
    expect(scanRows('a.tsx', source).map((f) => f.tag)).toEqual(['li'])
  })

  it('ignores header rows, which carry no key, and rows with no link', () => {
    const source = `<thead><tr><th>Run</th></tr></thead><tbody><tr key={a}><td>plain</td></tr></tbody>`
    expect(scanRows('a.tsx', source)).toEqual([])
  })

  it('counts the links of one row only, even when rows nest or follow each other', () => {
    const source = `${lines(1)}<tr key={a}><td><RouteLink to="a">a</RouteLink><RouteLink to="b">b</RouteLink></td></tr>
<tr key={b}><td>none</td></tr>
<tr key={c}><td><RouteLink className="row-link" to="c">c</RouteLink></td></tr>`
    expect(scanRows('a.tsx', source)).toEqual([{ file: 'a.tsx', line: 2, tag: 'tr', links: 2 }])
  })
})

describe('judgeRows', () => {
  const source = `<ul>
  <li key={r} className="chips"><RouteLink to="x">x</RouteLink></li>
</ul>`
  const sources = new Map([['a.tsx', source]])
  const finding = { file: 'a.tsx', line: 2, tag: 'li', links: 1 }
  const entry: RowAllow = {
    file: 'a.tsx',
    match: 'className="chips"',
    reason: 'An inline list of chips: each item is exactly its link.',
  }

  it('lets an allowlisted row through', () => {
    expect(judgeRows([finding], sources, [entry])).toEqual({ violations: [], stale: [], invalid: [] })
  })

  it('reports a row with no allowlist entry', () => {
    expect(judgeRows([finding], sources, []).violations).toEqual([finding])
  })

  it('reports an entry that no longer matches a row, and an entry with no real reason', () => {
    const gone: RowAllow = { ...entry, match: 'className="gone"' }
    expect(judgeRows([], sources, [gone]).stale).toEqual([gone])
    const lazy: RowAllow = { ...entry, reason: 'ok' }
    expect(judgeRows([finding], sources, [lazy]).invalid).toEqual([lazy])
  })
})
