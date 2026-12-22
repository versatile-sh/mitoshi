import { useMemo, useRef, type CSSProperties } from 'react'
import { parsePatch, type DiffHunk, type DiffLine } from '../../lib/diff'
import type { Highlighter, Language } from '../../lib/highlight'
import { useNearView } from '../../lib/useNearView'
import { SyntaxText } from '../../ui/SyntaxText'

const SIGN: Record<DiffLine['kind'], string> = { add: '+', del: '−', ctx: ' ', note: '' }

/** The rows of a long diff that enter and leave the page together. */
export const BLOCK_ROWS = 60

const WHOLE_BLOCKS = 4

const TAB = 4

type DiffRow = DiffLine | { kind: 'hunk'; text: string }

type Colors = { lang: Language | null; highlighter: Highlighter | null }

const rowsOf = (hunks: DiffHunk[]): DiffRow[] =>
  hunks.flatMap((h): DiffRow[] => [{ kind: 'hunk', text: h.header }, ...h.lines])

const blocksOf = (rows: DiffRow[]): DiffRow[][] =>
  Array.from({ length: Math.ceil(rows.length / BLOCK_ROWS) }, (_, i) =>
    rows.slice(i * BLOCK_ROWS, (i + 1) * BLOCK_ROWS),
  )

const columnsOf = (text: string): number => text.length + (text.split('\t').length - 1) * (TAB - 1)

const Row = ({ row, lang, highlighter }: Colors & { row: DiffRow }) => {
  if (row.kind === 'hunk')
    return (
      <tr className="diff-hunk">
        <td colSpan={4}>{row.text}</td>
      </tr>
    )
  if (row.kind === 'note')
    return (
      <tr className="diff-row diff-note">
        <td colSpan={4}>{row.text}</td>
      </tr>
    )
  return (
    <tr className={`diff-row diff-${row.kind}`}>
      <td className="diff-no">{row.oldNo}</td>
      <td className="diff-no">{row.newNo}</td>
      <td
        className="diff-sign"
        aria-label={row.kind === 'add' ? 'added' : row.kind === 'del' ? 'removed' : undefined}
      >
        {SIGN[row.kind]}
      </td>
      <td className="diff-code">
        {row.text === '' ? ' ' : <SyntaxText text={row.text} lang={lang} highlighter={highlighter} />}
      </td>
    </tr>
  )
}

const Block = ({ rows, lazy, lang, highlighter }: Colors & { rows: DiffRow[]; lazy: boolean }) => {
  const body = useRef<HTMLTableSectionElement>(null)
  const near = useNearView(body, !lazy)
  const hunks = rows.filter((r) => r.kind === 'hunk').length
  const size: CSSProperties = {
    ['--diff-hunks' as string]: hunks,
    ['--diff-lines' as string]: rows.length - hunks,
  }
  return (
    <tbody ref={body}>
      {near ? (
        rows.map((row, i) => <Row key={i} row={row} lang={lang} highlighter={highlighter} />)
      ) : (
        <tr className="diff-gap" style={size}>
          <td colSpan={4} />
        </tr>
      )}
    </tbody>
  )
}

export type DiffViewProps = Colors & {
  patch: string
  label: string
  /** Lets a diff of more than a few blocks keep only the rows near the screen in the page; the rest hold their height. */
  lazy?: boolean
}

/** A unified diff as a table: old and new line numbers from the hunk headers, a sign, and the line with its syntax colors. */
export const DiffView = ({ patch, lang, highlighter, label, lazy = false }: DiffViewProps) => {
  const blocks = useMemo(() => blocksOf(rowsOf(parsePatch(patch))), [patch])
  const split = lazy && blocks.length > WHOLE_BLOCKS
  const columns = useMemo(
    () => blocks.reduce((most, rows) => rows.reduce((n, r) => Math.max(n, columnsOf(r.text)), most), 0),
    [blocks],
  )
  const width: CSSProperties | undefined = split ? { ['--diff-columns' as string]: columns } : undefined
  return (
    <div className="diff-scroll" tabIndex={0} role="region" aria-label={label}>
      <table className={split ? 'diff is-split' : 'diff'} style={width}>
        {blocks.map((rows, i) => (
          <Block key={i} rows={rows} lazy={split} lang={lang} highlighter={highlighter} />
        ))}
      </table>
    </div>
  )
}
