import { useMemo, type ReactNode } from 'react'
import { CodeBlock, Table } from '../../ui'
import { parseMarkdown, type Block, type Inline } from '../help/markdown'

const Nodes = ({ nodes }: { nodes: Inline[] }): ReactNode =>
  nodes.map((n, i) => {
    switch (n.t) {
      case 'text':
        return n.v
      case 'code':
        return <code key={i}>{n.v}</code>
      case 'strong':
        return (
          <strong key={i}>
            <Nodes nodes={n.c} />
          </strong>
        )
      case 'em':
        return (
          <em key={i}>
            <Nodes nodes={n.c} />
          </em>
        )
      default:
        return (
          <span key={i}>
            <Nodes nodes={n.c} />
            {n.href === '' ? '' : ` (${n.href})`}
          </span>
        )
    }
  })

const SHORT = 12

const lengthOf = (nodes: Inline[]): number =>
  nodes.reduce(
    (n, node) => n + (node.t === 'text' || node.t === 'code' ? node.v.length : lengthOf(node.c)),
    0,
  )

const short = (cell: Inline[]): string | undefined => (lengthOf(cell) <= SHORT ? 'is-short' : undefined)

const Piece = ({ block }: { block: Block }): ReactNode => {
  switch (block.t) {
    case 'heading':
      return (
        <p className="as-heading">
          <Nodes nodes={block.c} />
        </p>
      )
    case 'para':
      return (
        <p>
          <Nodes nodes={block.c} />
        </p>
      )
    case 'code':
      return <CodeBlock code={block.v} label={block.lang ? `${block.lang} snippet` : 'snippet'} />
    case 'list': {
      const List = block.ordered ? 'ol' : 'ul'
      return (
        <List>
          {block.items.map((item, j) => (
            <li key={j}>
              <Nodes nodes={item} />
            </li>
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
                <th key={j} scope="col" className={short(cell)}>
                  <Nodes nodes={cell} />
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {block.rows.map((row, r) => (
              <tr key={r}>
                {row.map((cell, j) => (
                  <td key={j} className={short(cell)}>
                    <Nodes nodes={cell} />
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </Table>
      )
    case 'quote':
      return (
        <blockquote>
          <Nodes nodes={block.c} />
        </blockquote>
      )
    default:
      return <hr />
  }
}

/** Model text as paragraphs, lists, bold, code and tables; HTML, images and addresses stay inert text, and a link shows its target next to its label. */
export const ChatText = ({ text }: { text: string }) => {
  const blocks = useMemo(() => parseMarkdown(text), [text])
  return (
    <div className="as-text">
      {blocks.map((b, i) => (
        <Piece key={i} block={b} />
      ))}
    </div>
  )
}
