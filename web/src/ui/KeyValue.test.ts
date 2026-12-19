import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { KeyValueList } from './KeyValue'
import parts from './parts.css?raw'

const classesOf = (html: string): string[] =>
  Array.from(html.matchAll(/class="([^"]+)"/g), (m) => (m[1] ?? '').split(' ')).flat()

describe('KeyValueList', () => {
  const html = renderToStaticMarkup(
    createElement(KeyValueList, {
      items: [
        { key: 'GitHub App', value: 'on', hint: 'A note.' },
        { key: 'owner/repo', value: 'x', code: true },
      ],
    }),
  )

  it('draws every class it renders from the kit stylesheet, so no page depends on another page chunk', () => {
    const own = classesOf(html).filter((c) => c !== 'mono')
    expect(own).toContain('kv-row')
    expect(own).toContain('kv-hint')
    for (const c of own) expect(parts).toContain(`.${c}`)
  })

  it('sets the label in the interface font and only an identifier in mono', () => {
    expect(html).toContain('<dt class="kv-key" title="GitHub App">')
    expect(html).toContain('<dt class="kv-key kv-code mono" title="owner/repo">')
  })

  it('stacks by its own width, not by the width of a page', () => {
    expect(parts).toContain('container: kv / inline-size')
    expect(parts).toContain('@container kv (max-width: 24rem)')
  })
})
