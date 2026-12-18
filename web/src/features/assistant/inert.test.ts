import { describe, expect, it } from 'vite-plus/test'
import { parseMarkdown, type Block, type Inline } from '../help/markdown'

const inlines = (blocks: Block[]): Inline[] =>
  blocks.flatMap((b) => {
    switch (b.t) {
      case 'para':
      case 'heading':
      case 'quote':
        return b.c
      case 'list':
        return b.items.flat()
      case 'table':
        return [...b.head.flat(), ...b.rows.flat(2)]
      default:
        return []
    }
  })

const kinds = (nodes: Inline[]): string[] =>
  nodes.flatMap((n) => (n.t === 'text' || n.t === 'code' ? [n.t] : [n.t, ...kinds(n.c)]))

describe('model text', () => {
  const hostile = [
    '<img src=x onerror=alert(1)> and <script>alert(2)</script>',
    '![tracker](https://evil.example/pixel.gif)',
    'https://evil.example/auto-link',
    '[click](javascript:alert(3))',
  ].join('\n\n')

  it('parses to text, code, bold, italic and link nodes only, so nothing renders as markup', () => {
    const nodes = inlines(parseMarkdown(hostile))
    for (const kind of kinds(nodes)) expect(['text', 'code', 'strong', 'em', 'link']).toContain(kind)
  })

  it('keeps raw HTML as literal text', () => {
    const [first] = inlines(parseMarkdown(hostile))
    expect(first).toEqual({ t: 'text', v: '<img src=x onerror=alert(1)> and <script>alert(2)</script>' })
  })

  it('reduces an image to its alt text and leaves a bare address as text', () => {
    const nodes = inlines(parseMarkdown(hostile))
    expect(nodes).toContainEqual({ t: 'text', v: 'tracker' })
    expect(nodes).toContainEqual({ t: 'text', v: 'https://evil.example/auto-link' })
    expect(nodes.some((n) => n.t === 'text' && n.v.includes('pixel.gif'))).toBe(false)
  })
})
