import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { renderHtml, type HtmlNode } from './HtmlBody'

const text = (v: string): HtmlNode => ({ nodeType: 3, nodeName: '#text', nodeValue: v, childNodes: [] })
const el = (name: string, attrs: Record<string, string>, ...children: HtmlNode[]): HtmlNode => ({
  nodeType: 1,
  nodeName: name.toUpperCase(),
  nodeValue: null,
  childNodes: children,
  getAttribute: (n) => attrs[n] ?? null,
})
const html = (...children: HtmlNode[]) => renderToStaticMarkup(<>{renderHtml(el('body', {}, ...children))}</>)

describe('renderHtml', () => {
  describe('with a Dependabot description', () => {
    const body = [
      el(
        'table',
        {},
        el(
          'thead',
          {},
          el('tr', {}, el('th', {}, text('Package')), el('th', {}, text('From')), el('th', {}, text('To'))),
        ),
        el(
          'tbody',
          {},
          el(
            'tr',
            {},
            el('td', {}, text('otel')),
            el('td', {}, text('1.47.0')),
            el('td', {}, text('1.48.0')),
          ),
        ),
      ),
      el(
        'details',
        {},
        el('summary', {}, text('Release notes')),
        el('blockquote', {}, el('h2', {}, text('v1.48.0')), el('p', {}, text('Fixes & more'))),
      ),
    ]

    it('keeps every table column', () => {
      expect(html(...body)).toContain('<th scope="col">To</th>')
      expect(html(...body)).toContain('<td>1.48.0</td>')
    })

    it('renders release notes as a collapsible section', () => {
      expect(html(...body)).toMatch(/<details class="pr-md-details"><summary>Release notes<\/summary>/)
    })

    it('shows decoded text as text', () => {
      expect(html(...body)).toContain('Fixes &amp; more')
    })
  })

  describe('with unsafe input', () => {
    it('drops scripts, styles and iframes with their content', () => {
      const out = html(
        el('script', {}, text('alert(1)')),
        el('style', {}, text('*{}')),
        el('iframe', { src: 'x' }),
      )
      expect(out).toBe('')
    })

    it('keeps only http(s) links and opens them in a new tab', () => {
      const out = html(
        el('a', { href: 'javascript:alert(1)' }, text('bad')),
        el('a', { href: 'https://example.com/x' }, text('ok')),
      )
      expect(out).toContain('<span>bad</span>')
      expect(out).toContain('href="https://example.com/x" target="_blank" rel="noreferrer noopener"')
    })

    it('drops every attribute but the allowed ones', () => {
      const out = html(el('p', { onclick: 'x()', style: 'color:red', class: 'evil' }, text('hi')))
      expect(out).toBe('<p>hi</p>')
    })

    it('shows an image as its alt text only', () => {
      expect(html(el('img', { src: 'https://t.example/p.png', alt: 'chart' }))).toBe('<span>chart</span>')
    })

    it('stops at the depth cap', () => {
      let node = text('deep')
      for (let i = 0; i < 80; i++) node = el('div', {}, node)
      expect(html(node)).not.toContain('deep')
    })
  })

  describe('with task list items', () => {
    it('shows a checked box as done', () => {
      const out = html(el('li', {}, el('input', { type: 'checkbox', checked: '' }), text(' tests')))
      expect(out).toContain('aria-label="done"')
    })
  })

  it('maps headings one level down so they sit under the panel title', () => {
    expect(html(el('h1', {}, text('Why')))).toBe('<h3 class="pr-md-h">Why</h3>')
  })
})
