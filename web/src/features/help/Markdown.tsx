import type { ReactNode } from 'react'
import { Icon } from '../../ui'
import { CodeBlock } from '../local/CodeBlock'
import { linkTarget, type Block, type Inline } from './markdown'

export type MarkdownProps = {
  blocks: Block[]
  onGuide: (slug: string | null, anchor: string | null) => void
}

const Nodes = ({ nodes, onGuide }: { nodes: Inline[]; onGuide: MarkdownProps['onGuide'] }): ReactNode =>
  nodes.map((n, i) => {
    switch (n.t) {
      case 'text':
        return n.v
      case 'code':
        return <code key={i}>{n.v}</code>
      case 'strong':
        return (
          <strong key={i}>
            <Nodes nodes={n.c} onGuide={onGuide} />
          </strong>
        )
      case 'em':
        return (
          <em key={i}>
            <Nodes nodes={n.c} onGuide={onGuide} />
          </em>
        )
      default: {
        const target = linkTarget(n.href)
        const inner = <Nodes nodes={n.c} onGuide={onGuide} />
        if (target.kind === 'external')
          return (
            <a key={i} href={target.href} target="_blank" rel="noreferrer noopener">
              {inner}
              <Icon name="external" size={12} className="md-ext" />
            </a>
          )
        if (target.kind === 'guide')
          return (
            <button
              key={i}
              type="button"
              className="md-link"
              onClick={() => onGuide(target.slug, target.anchor)}
            >
              {inner}
            </button>
          )
        if (target.kind === 'anchor')
          return (
            <button key={i} type="button" className="md-link" onClick={() => onGuide(null, target.id)}>
              {inner}
            </button>
          )
        return <span key={i}>{inner}</span>
      }
    }
  })

const heading = (level: number): 'h3' | 'h4' | 'h5' | 'h6' =>
  level <= 1 ? 'h3' : level === 2 ? 'h4' : level === 3 ? 'h5' : 'h6'

/** Renders parsed guide blocks as React elements; nothing is injected as HTML. */
export const Markdown = ({ blocks, onGuide }: MarkdownProps) => (
  <div className="md">
    {blocks.map((b, i) => {
      switch (b.t) {
        case 'heading': {
          const H = heading(b.level)
          return (
            <H key={i} id={`guide-${b.id}`} className="md-h">
              <Nodes nodes={b.c} onGuide={onGuide} />
            </H>
          )
        }
        case 'para':
          return (
            <p key={i}>
              <Nodes nodes={b.c} onGuide={onGuide} />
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
                  <Nodes nodes={item} onGuide={onGuide} />
                </li>
              ))}
            </List>
          )
        }
        case 'table':
          return (
            <div key={i} className="dt-wrap">
              <table className="dt">
                <thead>
                  <tr>
                    {b.head.map((cell, j) => (
                      <th key={j} scope="col">
                        <Nodes nodes={cell} onGuide={onGuide} />
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {b.rows.map((row, r) => (
                    <tr key={r}>
                      {row.map((cell, j) => (
                        <td key={j}>
                          <Nodes nodes={cell} onGuide={onGuide} />
                        </td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )
        case 'quote':
          return (
            <blockquote key={i} className="md-quote">
              <Nodes nodes={b.c} onGuide={onGuide} />
            </blockquote>
          )
        default:
          return <hr key={i} />
      }
    })}
  </div>
)
