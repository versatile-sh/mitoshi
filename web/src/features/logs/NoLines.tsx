import { Button, Empty } from '../../ui'
import { useWhichRepos } from '../fleet/whichRepos'
import { docsAction, GuidedEmpty, NothingInRange, useUnfilterAction } from '../onboarding/empty'
import type { LogCoverage } from './types'

const examples = ['level:error', '-level:info']

export type NoLinesProps = {
  query: string
  fallback: string
  coverage: LogCoverage | null | undefined
  onQuery: (q: string) => void
}

/** Why a search shows no line: no log is here, no error was written, or nothing matches. */
export const NoLines = ({ query, fallback, coverage, onQuery }: NoLinesProps) => {
  const where = useWhichRepos()
  const clear = useUnfilterAction()
  if (coverage && coverage.runs_scanned === 0)
    return (
      <NothingInRange
        title="No log to search"
        why={`No run of ${where} finished in the time range, so there is no log.`}
      />
    )
  if (coverage && coverage.jobs_searched === 0)
    return (
      <GuidedEmpty
        title="No log to search yet"
        why="Mitoshi keeps the log of a failed job once somebody opens its run or asks to read it, and a team server can store every log. The search itself never downloads one."
        action={docsAction('CONFIG.md', 'Read how a server stores logs')}
      />
    )
  if (query && query === fallback)
    return (
      <GuidedEmpty
        title="No error line"
        why="The logs searched have none in the time range."
        action={{ kind: 'button', label: 'Show every line', onClick: () => onQuery('') }}
        also={clear}
      />
    )
  return (
    <Empty title="No line matches this query">
      <p>
        Words find the lines that hold all of them.{' '}
        <span className="mono">repo: workflow: job: step: level: run:</span> narrow one field, a value with
        spaces stands in quotes, and a <span className="mono">-</span> in front leaves lines out.
      </p>
      <p className="logs-examples">
        {examples
          .filter((example) => example !== query)
          .map((example) => (
            <Button key={example} className="mono" onClick={() => onQuery(example)}>
              {example}
            </Button>
          ))}
        {clear ? <Button onClick={clear.onClick}>{clear.label}</Button> : null}
      </p>
    </Empty>
  )
}
