import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { issuesBase, PrBody } from './PrBody'
import { prepareBody, stripTags, taskOf } from './bodyText'

const URL = 'https://github.com/o/r/pull/7'

describe('prepareBody', () => {
  it('drops HTML comments, even across lines, and keeps them inside fenced code', () => {
    const src = 'Intro <!-- hidden -->\r\n<!--\nmulti\n-->\n```\n<!-- kept -->\n```\n\n\n\nEnd'
    expect(prepareBody(src)).toBe('Intro \n```\n<!-- kept -->\n```\n\nEnd')
  })
})

describe('stripTags', () => {
  it('removes tags and keeps their text', () => {
    expect(stripTags('a <b class="x">bold</b> <img src=x onerror=alert(1)> c')).toBe('a bold  c')
  })
  it('leaves a lone angle bracket alone', () => {
    expect(stripTags('a < b > c')).toBe('a < b > c')
  })
})

describe('taskOf', () => {
  it('reads a task list item', () => {
    expect(taskOf('[x] done it')).toEqual({ done: true, rest: 'done it' })
    expect(taskOf('[ ] todo')).toEqual({ done: false, rest: 'todo' })
    expect(taskOf('plain')).toBeNull()
  })
})

describe('issuesBase', () => {
  it('derives the issues address of a GitHub pull request', () => {
    expect(issuesBase(URL)).toBe('https://github.com/o/r/issues/')
  })
  it('is null for anything else', () => {
    expect(issuesBase('javascript:alert(1)')).toBeNull()
    expect(issuesBase('')).toBeNull()
  })
})

const html = (text: string) => renderToStaticMarkup(<PrBody text={text} prUrl={URL} />)

describe('PrBody', () => {
  it('never renders raw HTML', () => {
    const out = html('Hi <script>alert(1)</script> <img src=x onerror=alert(1)>')
    expect(out).not.toContain('<script')
    expect(out).not.toContain('<img')
    expect(out).not.toContain('onerror')
  })
  it('links only http(s) addresses, in a new tab', () => {
    const out = html('[ok](https://example.com) and [bad](javascript:alert(1))')
    expect(out).toContain('href="https://example.com"')
    expect(out).toContain('rel="noreferrer noopener"')
    expect(out).not.toContain('javascript:')
  })
  it('links issue references to the repository', () => {
    expect(html('Closes #688.')).toContain('href="https://github.com/o/r/issues/688"')
  })
  it('draws task list items as boxes', () => {
    const out = html('- [x] done\n- [ ] todo')
    expect(out.match(/class="pr-md-task( is-done)?"/g)?.length).toBe(2)
    expect(out).toContain('is-done')
  })
  it('keeps headings below the panel title', () => {
    expect(html('# Big')).toContain('<h3')
  })
})
