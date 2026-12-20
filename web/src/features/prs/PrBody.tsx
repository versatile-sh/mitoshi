import { Fragment, useMemo, type ReactNode } from 'react'
import { safeHref } from '../../lib/safeHref'
import { CodeBlock, Icon, Table } from '../../ui'
import { parseMarkdown, type Block, type Inline } from '../help/markdown'
import { prepareBody, stripTags, taskOf } from './bodyText'

const ISSUE = /(^|[\s(])#(\d{1,7})\b/g

const External = ({ href, children }: { href: string; children: ReactNode }) => (
  <a href={href} target="_blank" rel="noreferrer noopener">
    {children}
  </a>
)

const Words = ({ text, issues }: { text: string; issues: string | null }): ReactNode => {
  const clean = stripTags(text)
  if (!issues) return clean
  const out: ReactNode[] = []
  let at = 0
  for (const m of clean.matchAll(ISSUE)) {
    const lead = m[1] ?? ''
    const start = (m.index ?? 0) + lead.length
    out.push(clean.slice(at, start))
    out.push(
      <External key={start} href={`${issues}${m[2] ?? ''}`}>
        #{m[2]}
      </External>,
    )
    at = start + 1 + (m[2] ?? '').length
  }
  out.push(clean.slice(at))
  return out.map((piece, i) => <Fragment key={i}>{piece}</Fragment>)
}

const Nodes = ({ nodes, issues }: { nodes: Inline[]; issues: string | null }): ReactNode =>
  nodes.map((n, i) => {
    switch (n.t) {
      case 'text':
        return <Words key={i} text={n.v} issues={issues} />
      case 'code':
        return <code key={i}>{n.v}</code>
      case 'strong':
        return (
          <strong key={i}>
            <Nodes nodes={n.c} issues={issues} />
          </strong>
        )
      case 'em':
        return (
          <em key={i}>
            <Nodes nodes={n.c} issues={issues} />
          </em>
        )
      default: {
        const href = /^https?:\/\//i.test(n.href) ? safeHref(n.href) : undefined
        const inner = <Nodes nodes={n.c} issues={null} />
        return href ? (
          <External key={i} href={href}>
            {inner}
          </External>
        ) : (
          <span key={i}>{inner}</span>
        )
      }
    }
  })

const Item = ({ item, issues }: { item: Inline[]; issues: string | null }) => {
  const [first, ...rest] = item
  const task = first?.t === 'text' ? taskOf(first.v) : null
  if (!task)
    return (
      <li>
        <Nodes nodes={item} issues={issues} />
      </li>
    )
  return (
    <li className={task.done ? 'pr-md-task is-done' : 'pr-md-task'}>
      <span className="pr-md-box" role="img" aria-label={task.done ? 'done' : 'to do'}>
        {task.done ? <Icon name="check" size={12} /> : null}
      </span>
      <span>
        <Nodes nodes={[{ t: 'text', v: task.rest }, ...rest]} issues={issues} />
      </span>
    </li>
  )
}

const Piece = ({ block, issues }: { block: Block; issues: string | null }): ReactNode => {
  switch (block.t) {
    case 'heading': {
      const H = block.level <= 2 ? 'h3' : block.level === 3 ? 'h4' : 'h5'
      return (
        <H className="pr-md-h">
          <Nodes nodes={block.c} issues={issues} />
        </H>
      )
    }
    case 'para':
      return (
        <p>
          <Nodes nodes={block.c} issues={issues} />
        </p>
      )
    case 'code':
      return <CodeBlock code={block.v} label={block.lang ? `${block.lang} snippet` : 'snippet'} />
    case 'list': {
      const List = block.ordered ? 'ol' : 'ul'
      const tasks = block.items.every((item) => item[0]?.t === 'text' && taskOf(item[0].v) !== null)
      return (
        <List className={tasks ? 'pr-md-tasks' : undefined}>
          {block.items.map((item, j) => (
            <Item key={j} item={item} issues={issues} />
          ))}
        </List>
      )
    }
    case 'table':
      return (
        <Table bleed={false} density="tight">
          <thead>
            <tr>
              {block.head.map((cell, j) => (
                <th key={j} scope="col">
                  <Nodes nodes={cell} issues={issues} />
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {block.rows.map((row, r) => (
              <tr key={r}>
                {row.map((cell, j) => (
                  <td key={j}>
                    <Nodes nodes={cell} issues={issues} />
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </Table>
      )
    case 'quote':
      return (
        <blockquote className="pr-md-quote">
          <Nodes nodes={block.c} issues={issues} />
        </blockquote>
      )
    default:
      return <hr />
  }
}

/** The issue address prefix of a pull request (`…/issues/`), so `#12` in its description links there; null for an address that is not http(s). */
export const issuesBase = (prUrl: string): string | null => {
  const safe = safeHref(prUrl)
  const m = safe ? /^(https?:\/\/[^/]+\/[^/]+\/[^/]+)\/pull\/\d+/.exec(safe) : null
  return m ? `${m[1]}/issues/` : null
}

/** A pull request description as Markdown: headings, lists, task lists, code, tables and http(s) links; HTML comments are dropped and tags show as their text, nothing is injected as HTML. */
export const PrBody = ({ text, prUrl }: { text: string; prUrl: string }) => {
  const blocks = useMemo(() => parseMarkdown(prepareBody(text)), [text])
  const issues = issuesBase(prUrl)
  return (
    <div className="pr-md">
      {blocks.map((b, i) => (
        <Piece key={i} block={b} issues={issues} />
      ))}
    </div>
  )
}
