import type { ReactNode } from 'react'
import { plural } from '../../lib/format'
import { Button, Cell, ErrorState, Skeleton } from '../../ui'
import { GuidedEmpty, useWidenAction } from '../onboarding/empty'
import { KEEP_HISTORY_COMMAND } from '../onboarding/snippets'
import { CsvButton, type CsvList } from './csv'
import { PAGE_ROWS } from './e2eApi'
import { MOST_ROWS, setUpReports } from './parts'
import type { Coverage } from './types'

/** How many rows a ranking has and over how many runs, and whether a limit kept older runs of the time range out of it. */
export const rankedOver = (rows: string, c: Coverage): string =>
  `${rows} in ${plural(c.runs, 'run')}${c.truncated ? ', older runs left out' : ''}`

type ListQuery = {
  isError: boolean
  error?: unknown
  refetch: () => unknown
  hasNextPage: boolean
  isFetchingNextPage: boolean
  fetchNextPage: () => unknown
}

const LIST = 'e2e-list'

/** Back to the first row of the list, for a choice that changes which rows it has. */
export const toFirstRow = (): void =>
  document.getElementById(LIST)?.querySelector('.cell-body')?.scrollTo({ top: 0 })

/** True while the rows on screen are those of the last choice and the ones of the new choice are on their way. */
export const isSwapping = (q: { data?: unknown; currentData?: unknown; isFetching: boolean }): boolean =>
  q.isFetching && q.currentData === undefined && q.data !== undefined

/** One list over the time range with its paging, waiting, failed and empty states; `csv` saves all of its rows, also the ones past `MOST_ROWS`. */
export const StatList = ({
  title,
  info,
  meta,
  query,
  loaded,
  busy = false,
  rows,
  empty,
  actions,
  csv,
  children,
}: {
  title: string
  info: string
  meta: string | undefined
  query: ListQuery
  loaded: boolean
  busy?: boolean
  rows: number
  empty: ReactNode
  actions?: ReactNode
  csv: CsvList
  children: ReactNode
}) => (
  <Cell
    id={LIST}
    size="fill"
    body="list"
    scroll
    title={title}
    info={info}
    meta={meta}
    actions={
      <>
        {actions}
        {loaded && rows === 0 ? null : <CsvButton {...csv} />}
      </>
    }
    stale={query.isError && loaded}
    busy={busy}
  >
    {query.isError && !loaded ? (
      <ErrorState error={query.error} onRetry={() => void query.refetch()} />
    ) : !loaded ? (
      <Skeleton lines={8} />
    ) : rows === 0 ? (
      empty
    ) : (
      <>
        {children}
        {!query.hasNextPage ? null : rows >= MOST_ROWS ? (
          <p className="e2e-more muted">The first {rows} rows are shown. The CSV file has all of them.</p>
        ) : (
          <p className="e2e-more">
            <Button
              variant="ghost"
              disabled={query.isFetchingNextPage}
              onClick={() => void query.fetchNextPage()}
            >
              Show {PAGE_ROWS} more
            </Button>
          </p>
        )}
      </>
    )}
  </Cell>
)

/** A list or a chart that the filters left without a run. */
export const NothingLeft = ({ onClear }: { onClear: () => void }) => (
  <GuidedEmpty
    title="Nothing matches these filters"
    why="No result of the time range has everything that is chosen above."
    action={{ kind: 'button', label: 'Clear the filters', onClick: onClear }}
  />
)

/** Why a list over the time range is empty and what fills it. */
export const NoReports = ({ kept }: { kept: boolean }) => {
  const widen = useWidenAction()
  return kept ? (
    <GuidedEmpty
      title="No test result in this time range"
      why="Upload the report of a test suite as an artifact of a workflow run and it is counted here: JUnit, go test -json, TRX, Jest, Vitest, TAP, libtest, a Playwright blob report or Cypress results."
      action={widen ?? setUpReports}
    />
  ) : (
    <GuidedEmpty
      title="This server keeps no test history"
      why="The runs, files and tests over time are read from the store. Start Mitoshi with one, and each new run is added."
      action={{ kind: 'command', code: KEEP_HISTORY_COMMAND, label: 'keep history command' }}
    />
  )
}
