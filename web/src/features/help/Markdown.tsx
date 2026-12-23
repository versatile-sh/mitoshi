import type { ReactNode } from 'react'
import { useMedia } from '../../lib/media'
import { CodeBlock, Icon, Table } from '../../ui'
import { GuideLink, type OpenGuide } from './GuideLink'
import { linkTarget, textOf, type Block, type Inline } from './markdown'

export type MarkdownProps = {
  slug: string
  blocks: readonly Block[]
  onGuide: OpenGuide
}

type NodesProps = { nodes: Inline[] } & Pick<MarkdownProps, 'slug' | 'onGuide'>

const Nodes = ({ nodes, slug, onGuide }: NodesProps): ReactNode =>
  nodes.map((n, i) => {
    switch (n.t) {
      case 'text':
        return n.v
      case 'code':
        return <code key={i}>{n.v}</code>
      case 'strong':
        return (
          <strong key={i}>
            <Nodes nodes={n.c} slug={slug} onGuide={onGuide} />
          </strong>
        )
      case 'em':
        return (
          <em key={i}>
            <Nodes nodes={n.c} slug={slug} onGuide={onGuide} />
          </em>
        )
      default: {
        const target = linkTarget(n.href)
        const inner = <Nodes nodes={n.c} slug={slug} onGuide={onGuide} />
        if (target.kind === 'external')
          return (
            <a key={i} className="md-link" href={target.href} target="_blank" rel="noreferrer noopener">
              {inner}
              <Icon name="external" size={12} className="md-ext" />
            </a>
          )
        if (target.kind === 'none') return <span key={i}>{inner}</span>
        const to = target.kind === 'guide' ? target : { slug, anchor: target.id }
        return (
          <GuideLink key={i} slug={to.slug} at={to.anchor} className="md-link" onGuide={onGuide}>
            {inner}
          </GuideLink>
        )
      }
    }
  })

const heading = (level: number): 'h3' | 'h4' | 'h5' => (level <= 2 ? 'h3' : level === 3 ? 'h4' : 'h5')

const NARROW = '(max-width: 30rem)'
const SIDE_BY_SIDE = 3

/** Renders parsed guide blocks as React elements; nothing is injected as HTML.
 * A row of a table with many columns, and any row in a narrow window, is a small text, in which each cell after the second column names its column. */
export const Markdown = ({ slug, blocks, onGuide }: MarkdownProps) => {
  const narrow = useMedia(NARROW)
  return (
    <div className="md">
      {blocks.map((b, i) => {
        switch (b.t) {
          case 'heading': {
            const H = heading(b.level)
            return (
              <H key={i} id={`guide-${b.id}`} className="md-h">
                <Nodes nodes={b.c} slug={slug} onGuide={onGuide} />
              </H>
            )
          }
          case 'para':
            return (
              <p key={i}>
                <Nodes nodes={b.c} slug={slug} onGuide={onGuide} />
              </p>
            )
          case 'code':
            return <CodeBlock key={i} code={b.v} label={b.lang ? `${b.lang} snippet` : 'snippet'} />
          case 'list': {
            const List = b.ordered ? 'ol' : 'ul'
            return (
              <List key={i}>
                {b.items.map((item, j) => (
                  <li key={j}>
                    <Nodes nodes={item} slug={slug} onGuide={onGuide} />
                  </li>
                ))}
              </List>
            )
          }
          case 'table': {
            const names = b.head.length > 2 ? b.head.map(textOf) : []
            return (
              <Table
                key={i}
                bleed={false}
                className={narrow || b.head.length > SIDE_BY_SIDE ? 'md-cards' : ''}
              >
                <thead>
                  <tr>
                    {b.head.map((cell, j) => (
                      <th key={j} scope="col">
                        <Nodes nodes={cell} slug={slug} onGuide={onGuide} />
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {b.rows.map((row, r) => (
                    <tr key={r} id={`guide-${b.ids[r] ?? ''}`}>
                      {row.map((cell, j) => (
                        <td key={j} data-label={(j > 0 && cell.length > 0 && names[j]) || undefined}>
                          <Nodes nodes={cell} slug={slug} onGuide={onGuide} />
                        </td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </Table>
            )
          }
          case 'quote':
            return (
              <blockquote key={i} className="md-quote">
                <Nodes nodes={b.c} slug={slug} onGuide={onGuide} />
              </blockquote>
            )
          default:
            return <hr key={i} />
        }
      })}
    </div>
  )
}
