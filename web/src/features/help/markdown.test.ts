import { describe, expect, it } from 'vite-plus/test'
import { linkTarget, parseInline, parseMarkdown, placeNamed, placesOf, slugify } from './markdown'

const onGithub = (path: string) => ({
  kind: 'external',
  href: `https://github.com/versatile-sh/mitoshi/blob/main/${path}`,
})

describe('parseInline', () => {
  it('reads code, strong, emphasis and links', () => {
    expect(parseInline('a `b` **c** *d* [e](https://x.test)')).toEqual([
      { t: 'text', v: 'a ' },
      { t: 'code', v: 'b' },
      { t: 'text', v: ' ' },
      { t: 'strong', c: [{ t: 'text', v: 'c' }] },
      { t: 'text', v: ' ' },
      { t: 'em', c: [{ t: 'text', v: 'd' }] },
      { t: 'text', v: ' ' },
      { t: 'link', href: 'https://x.test', c: [{ t: 'text', v: 'e' }] },
    ])
  })

  it('never produces markup from raw HTML: angle brackets stay text', () => {
    expect(parseInline('<img src=x onerror=alert(1)>')).toEqual([
      { t: 'text', v: '<img src=x onerror=alert(1)>' },
    ])
  })

  it('keeps an image as its alt text', () => {
    expect(parseInline('![Run page](../a.png)')).toEqual([{ t: 'text', v: 'Run page' }])
  })

  it('honours backslash escapes and leaves a lone star alone', () => {
    expect(parseInline('a \\* b * c')).toEqual([{ t: 'text', v: 'a * b * c' }])
  })
})

describe('linkTarget', () => {
  it('allows http and https only', () => {
    expect(linkTarget('https://github.com/x')).toEqual({ kind: 'external', href: 'https://github.com/x' })
    expect(linkTarget('javascript:alert(1)')).toEqual({ kind: 'none' })
    expect(linkTarget('data:text/html,x')).toEqual({ kind: 'none' })
  })

  it('opens another guide with or without an anchor', () => {
    expect(linkTarget('06-team-server.md')).toEqual({ kind: 'guide', slug: '06-team-server', anchor: null })
    expect(linkTarget('10-cli-tui-mcp.md#sample')).toEqual({
      kind: 'guide',
      slug: '10-cli-tui-mcp',
      anchor: 'sample',
    })
  })

  it('keeps in-page anchors', () => {
    expect(linkTarget('#sample')).toEqual({ kind: 'anchor', id: 'sample' })
  })

  it('opens a file outside the guides on GitHub, and a guide that is named from elsewhere here', () => {
    expect(linkTarget('../AUTHZ.md#policy-file')).toEqual(onGithub('docs/AUTHZ.md#policy-file'))
    expect(linkTarget('../../examples/extensions')).toEqual(onGithub('examples/extensions'))
    expect(linkTarget('../guide/15-agents.md')).toEqual({ kind: 'guide', slug: '15-agents', anchor: null })
  })

  it('drops a path that leaves the project or is none', () => {
    for (const href of ['../../../secret.md', '//example.org/x', '/etc/passwd', '..\\x.md', 'a b.md', ''])
      expect(linkTarget(href), href).toEqual({ kind: 'none' })
  })
})

describe('parseMarkdown', () => {
  const doc = [
    '# The portal',
    '',
    'Intro with `code`.',
    'Second line.',
    '',
    '## Observe',
    '',
    '| Page | Shows |',
    '|---|---|',
    '| **Home** | Tiles, `a|b` |',
    '| Runs | Live |',
    '',
    '- one',
    '- two',
    '  continued',
    '',
    '1. first',
    '2. second',
    '',
    '```sh',
    'mitoshi serve',
    '```',
    '',
    '> a note',
    '',
    '---',
  ].join('\n')

  it('builds headings with github style ids', () => {
    const blocks = parseMarkdown(doc)
    expect(blocks[0]).toMatchObject({ t: 'heading', level: 1, id: 'the-portal' })
    expect(blocks[2]).toMatchObject({ t: 'heading', level: 2, id: 'observe' })
  })

  it('joins wrapped paragraph lines', () => {
    expect(parseMarkdown(doc)[1]).toEqual({
      t: 'para',
      c: [
        { t: 'text', v: 'Intro with ' },
        { t: 'code', v: 'code' },
        { t: 'text', v: '. Second line.' },
      ],
    })
  })

  it('reads a pipe table and keeps a pipe inside code in its cell', () => {
    const table = parseMarkdown(doc).find((b) => b.t === 'table')
    expect(table).toMatchObject({ t: 'table' })
    if (table?.t !== 'table') return
    expect(table.head).toHaveLength(2)
    expect(table.rows).toHaveLength(2)
    expect(table.rows[0]?.[1]?.[1]).toEqual({ t: 'code', v: 'a|b' })
  })

  it('reads ordered and unordered lists with continuation lines', () => {
    const lists = parseMarkdown(doc).filter((b) => b.t === 'list')
    expect(lists).toHaveLength(2)
    const [bullets, numbers] = lists
    expect(bullets).toMatchObject({ ordered: false })
    expect(bullets?.t === 'list' ? bullets.items[1] : null).toEqual([{ t: 'text', v: 'two continued' }])
    expect(numbers).toMatchObject({ ordered: true })
  })

  it('keeps fenced code verbatim, then a quote and a rule', () => {
    const blocks = parseMarkdown(doc)
    expect(blocks.find((b) => b.t === 'code')).toEqual({ t: 'code', lang: 'sh', v: 'mitoshi serve' })
    expect(blocks.some((b) => b.t === 'quote')).toBe(true)
    expect(blocks.at(-1)).toEqual({ t: 'rule' })
  })

  it('numbers repeated heading ids like github does', () => {
    const ids = parseMarkdown('## Run\n\n## Run\n').map((b) => (b.t === 'heading' ? b.id : ''))
    expect(ids).toEqual(['run', 'run-1'])
  })
})

describe('the places of a guide', () => {
  const blocks = parseMarkdown(
    [
      '# The portal',
      '',
      '## The menu',
      '',
      '| Entry | Shows |',
      '|---|---|',
      '| **Home** | Tiles |',
      '| **Runs**, CI | Live |',
      '| **Runs**, CI | Again |',
      '',
      '## Queue time',
    ].join('\n'),
  )

  it('are its headings and the rows of its tables', () => {
    expect(placesOf(blocks)).toEqual([
      'the-portal',
      'the-menu',
      'the-menu/home',
      'the-menu/runs-ci',
      'the-menu/runs-ci-1',
      'queue-time',
    ])
  })

  it('are found by the beginning of their name, but never by a part of a word', () => {
    expect(placeNamed(blocks, 'the-menu/home')).toBe('the-menu/home')
    expect(placeNamed(blocks, 'the-menu/runs')).toBe('the-menu/runs-ci')
    expect(placeNamed(blocks, 'queue')).toBe('queue-time')
    expect(placeNamed(blocks, 'que')).toBeNull()
  })
})

describe('slugify', () => {
  it('lowercases, drops punctuation and joins words with hyphens', () => {
    expect(slugify('Dashboard and features')).toBe('dashboard-and-features')
    expect(slugify('CLI, TUI and MCP')).toBe('cli-tui-and-mcp')
  })
})
