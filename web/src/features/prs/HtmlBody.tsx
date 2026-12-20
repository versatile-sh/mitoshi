import { useMemo, type ReactNode } from 'react'
import { safeHref } from '../../lib/safeHref'

/** The part of a DOM node the walker reads, so tests can build a tree without a browser. */
export type HtmlNode = {
  nodeType: number
  nodeName: string
  nodeValue: string | null
  childNodes: ArrayLike<HtmlNode>
  getAttribute?: (name: string) => string | null
}

const TEXT = 3
const ELEMENT = 1
const MAX_DEPTH = 48

const SAME = [
  'p',
  'ul',
  'ol',
  'li',
  'pre',
  'code',
  'em',
  'strong',
  'del',
  'kbd',
  'sup',
  'sub',
  'thead',
  'tbody',
  'tr',
  'summary',
  'br',
  'hr',
] as const
type Same = (typeof SAME)[number]
const isSame = (t: string): t is Same => (SAME as readonly string[]).includes(t)
const ALIAS: Record<string, Same> = { b: 'strong', i: 'em', s: 'del', strike: 'del' }
const HEADING: Record<string, 'h3' | 'h4' | 'h5'> = { h1: 'h3', h2: 'h3', h3: 'h4', h4: 'h5', h5: 'h5', h6: 'h5' }
const BLOCK = new Set(['div', 'section', 'article', 'dl', 'dd', 'dt', 'figure', 'center'])
const DROP = new Set([
  'script',
  'style',
  'template',
  'iframe',
  'object',
  'embed',
  'svg',
  'math',
  'head',
  'title',
])

const kids = (node: HtmlNode, depth: number): ReactNode[] => {
  const out: ReactNode[] = []
  for (let i = 0; i < node.childNodes.length; i++) {
    const child = node.childNodes[i]
    if (child) out.push(walk(child, depth + 1, i))
  }
  return out
}

const attr = (node: HtmlNode, name: string): string | null => node.getAttribute?.(name) ?? null

const walk = (node: HtmlNode, depth: number, key: number): ReactNode => {
  if (node.nodeType === TEXT) return node.nodeValue ?? ''
  if (node.nodeType !== ELEMENT || depth > MAX_DEPTH) return null
  const tag = node.nodeName.toLowerCase()
  if (DROP.has(tag)) return null
  const inner = kids(node, depth)
  if (tag === 'a') {
    const raw = attr(node, 'href') ?? ''
    const href = /^https?:\/\//i.test(raw) ? safeHref(raw) : undefined
    return href ? (
      <a key={key} href={href} target="_blank" rel="noreferrer noopener">
        {inner}
      </a>
    ) : (
      <span key={key}>{inner}</span>
    )
  }
  if (tag === 'img') {
    const alt = attr(node, 'alt') ?? ''
    return alt === '' ? null : <span key={key}>{alt}</span>
  }
  if (tag === 'input') {
    if (attr(node, 'type') !== 'checkbox') return null
    const done = attr(node, 'checked') !== null
    return (
      <span
        key={key}
        className={done ? 'pr-md-box is-done' : 'pr-md-box'}
        role="img"
        aria-label={done ? 'done' : 'to do'}
      />
    )
  }
  if (tag === 'details')
    return (
      <details key={key} className="pr-md-details">
        {inner}
      </details>
    )
  if (tag === 'blockquote')
    return (
      <blockquote key={key} className="pr-md-quote">
        {inner}
      </blockquote>
    )
  if (tag === 'table')
    return (
      <div key={key} className="pr-md-table-wrap">
        <table className="pr-md-table">{inner}</table>
      </div>
    )
  if (tag === 'th' || tag === 'td') {
    const Cell = tag
    return (
      <Cell key={key} {...(tag === 'th' ? { scope: 'col' } : {})}>
        {inner}
      </Cell>
    )
  }
  const heading = HEADING[tag]
  if (heading) {
    const H = heading
    return (
      <H key={key} className="pr-md-h">
        {inner}
      </H>
    )
  }
  const name = ALIAS[tag] ?? (isSame(tag) ? tag : null)
  if (name === 'br' || name === 'hr') {
    const Void = name
    return <Void key={key} />
  }
  if (name) {
    const El = name
    return <El key={key}>{inner}</El>
  }
  if (inner.length === 0) return null
  return BLOCK.has(tag) ? (
    <div key={key} className="pr-md-flow">
      {inner}
    </div>
  ) : (
    <span key={key}>{inner}</span>
  )
}

/** React nodes for an HTML tree: only a whitelist of tags renders, links must be http(s), every attribute but href, alt, type and checked is dropped. */
export const renderHtml = (root: HtmlNode): ReactNode[] => kids(root, 0)

const parse = (html: string): HtmlNode | null => {
  if (typeof DOMParser === 'undefined') return null
  return new DOMParser().parseFromString(html, 'text/html').body
}

/** A pull request description rendered by GitHub, shown through the whitelist of renderHtml; never injected as HTML. */
export const HtmlBody = ({ html }: { html: string }) => {
  const nodes = useMemo(() => {
    const root = parse(html)
    return root ? renderHtml(root) : null
  }, [html])
  if (!nodes) return null
  return <div className="pr-md">{nodes}</div>
}

/** Whether the browser can parse a rendered description. */
export const canParseHtml = (): boolean => typeof DOMParser !== 'undefined'
