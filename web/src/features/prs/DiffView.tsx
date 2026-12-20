import { Fragment } from 'react'
import { parsePatch, type DiffLine } from '../../lib/diff'
import type { Highlighter, Language } from '../../lib/highlight'
import { SyntaxText } from '../../ui/SyntaxText'

const SIGN: Record<DiffLine['kind'], string> = { add: '+', del: '−', ctx: ' ', note: '' }

export type DiffViewProps = {
  patch: string
  lang: Language | null
  highlighter: Highlighter | null
  label: string
}

/** A unified diff as a table: old and new line numbers from the hunk headers, a sign, and the line with its syntax colors. */
export const DiffView = ({ patch, lang, highlighter, label }: DiffViewProps) => {
  const hunks = parsePatch(patch)
  return (
    <div className="diff-scroll" tabIndex={0} role="region" aria-label={label}>
      <table className="diff">
        <tbody>
          {hunks.map((h, hi) => (
            <Fragment key={hi}>
              <tr className="diff-hunk">
                <td colSpan={4}>{h.header}</td>
              </tr>
              {h.lines.map((l, li) =>
                l.kind === 'note' ? (
                  <tr key={li} className="diff-row diff-note">
                    <td colSpan={4}>{l.text}</td>
                  </tr>
                ) : (
                  <tr key={li} className={`diff-row diff-${l.kind}`}>
                    <td className="diff-no">{l.oldNo}</td>
                    <td className="diff-no">{l.newNo}</td>
                    <td
                      className="diff-sign"
                      aria-label={l.kind === 'add' ? 'added' : l.kind === 'del' ? 'removed' : undefined}
                    >
                      {SIGN[l.kind]}
                    </td>
                    <td className="diff-code">
                      {l.text === '' ? (
                        ' '
                      ) : (
                        <SyntaxText text={l.text} lang={lang} highlighter={highlighter} />
                      )}
                    </td>
                  </tr>
                ),
              )}
            </Fragment>
          ))}
        </tbody>
      </table>
    </div>
  )
}
