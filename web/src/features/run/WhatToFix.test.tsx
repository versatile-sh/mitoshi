import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import type { Fix } from './fixes'
import { WhatToFix } from './WhatToFix'

vi.stubGlobal('location', { pathname: '/', search: '' })

const fix = (id: string, over: Partial<Fix> = {}): Fix => ({
  id,
  mark: 'high',
  title: `Title of ${id}`,
  text: `Text of ${id}`,
  place: `job ${id}`,
  next: `Do \`${id}\` again.`,
  saving: null,
  to: { name: 'run', repo: 'o/r', id: 1, attempt: 1, tab: 'insights', open: [id] },
  ...over,
})

const drawn = (list: Fix[], rest = ''): string => renderToStaticMarkup(<WhatToFix list={list} rest={rest} />)

const rowsOf = (html: string): string[] => html.match(/<li class="brief-row"[^]*?<\/li>/g) ?? []

describe('WhatToFix', () => {
  const html = drawn([fix('a', { mark: 'failed' }), fix('b', { saving: 'saves ~12 min' })])

  it('is one row for each thing to fix, a single link to that thing and no other', () => {
    expect(rowsOf(html)).toHaveLength(2)
    expect([...html.matchAll(/<a [^>]*href="[^"]*open=(\w+)"/g)].map((m) => m[1])).toEqual(['a', 'b'])
  })

  it('has every word on the page, none of them only in a tooltip', () => {
    expect(rowsOf(html)[1]).toContain('Text of b')
    expect(html).not.toMatch(/ title="|aria-description=/)
  })

  it('says for the first one what to do, with its command as code', () => {
    const [first, second] = rowsOf(html)
    expect(first).toContain('What to do:')
    expect(first).toContain('<code class="mono">a</code>')
    expect(second).not.toContain('What to do:')
  })

  it('names a failure as failed and a finding by its severity', () => {
    const [first, second] = rowsOf(html)
    expect(first).toContain('>failed<')
    expect(second).toContain('>high<')
  })

  it('has a column for savings only when something in the list saves time or money', () => {
    expect(html).toContain('<span>Saving</span>')
    expect(html.match(/brief-save/g)).toHaveLength(1)
    expect(drawn([fix('a')])).not.toContain('Saving')
  })

  it('ends with what it leaves out, or with nothing', () => {
    expect(drawn([fix('a')], '1 more failure.')).toContain('<p class="list-rest">1 more failure.</p>')
    expect(html).not.toContain('list-rest')
  })
})
