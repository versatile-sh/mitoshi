import { useState, type ReactNode } from 'react'
import { count, plural } from '../../lib/format'
import { AtTabsEnd, Badge, Button, ErrorState, Icon, Menu, MenuItem, Popover, Skeleton, Tip } from '../../ui'
import { isLocalRepo } from '../fleet/derive'
import { GuidedEmpty, useWidenAction } from '../onboarding/empty'
import { KEEP_HISTORY_COMMAND } from '../onboarding/snippets'
import { BadgeDialog } from './BadgeDialog'
import { Beside, OpenedWaiting } from './Beside'
import type { CsvList } from './csv'
import { PAGE_ROWS } from './e2eApi'
import { SaveItem } from './ListBar'
import { MOST_ROWS, setUpReports } from './parts'
import type { Coverage } from './types'

/** The name of the strip of tabs, whose end has what a list can do. */
export const RESULTS = 'e2e'

/** How many rows a ranking has and over how many runs, and whether a limit kept older runs of the time range out of it. */
export const rankedOver = (rows: string, c: Coverage): { count: string; more: string[] } => ({
  count: `${rows} in ${plural(c.runs, 'run')}`,
  more: c.truncated ? ['older runs left out'] : [],
})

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
export const isSwapping = (q: { data?: unknown; currentData?: unknown; isError: boolean }): boolean =>
  q.currentData === undefined && q.data !== undefined && !q.isError

const Stale = () => (
  <Tip tip="The last refresh failed. The rows are from the one before." placement="below" align="end">
    <Badge tone="warn">stale</Badge>
  </Tip>
)

/** What can be done with a section of the results, at the end of its tabs: saving its list, and the badge of its repository. */
export const ResultsMenu = ({
  csv,
  repo,
  stale = false,
}: {
  csv?: CsvList
  repo: string
  stale?: boolean
}) => {
  const [badge, setBadge] = useState<boolean>()
  const badged = repo !== '' && !isLocalRepo(repo)
  if (!csv && !badged) return null
  return (
    <AtTabsEnd base={RESULTS}>
      {stale ? <Stale /> : null}
      <Popover
        label="More about these results"
        placement="end"
        caret={false}
        triggerClassName="is-quiet"
        trigger={<Icon name="more" size={16} />}
      >
        {(close) => (
          <Menu label="More about these results">
            {csv ? (
              <SaveItem path={csv.path} params={csv.params} onDone={close}>
                {`Save ${csv.name} as CSV`}
              </SaveItem>
            ) : null}
            {badged ? (
              <MenuItem
                icon="image"
                onSelect={() => {
                  close()
                  setBadge(true)
                }}
              >
                Badge for a README
              </MenuItem>
            ) : null}
          </Menu>
        )}
      </Popover>
      {badge === undefined ? null : <BadgeDialog repo={repo} open={badge} onClose={() => setBadge(false)} />}
    </AtTabsEnd>
  )
}

/** What is open beside a list: `row` names it, `label` says it for a reader of the screen, and `asked` is true when the address has it. */
export type Pane = {
  row: string
  label: string
  asked: boolean
  beside: boolean
  body: ReactNode
  onClose: () => void
}

type StatListProps = {
  label: string
  view: string
  repo: string
  query: ListQuery
  loaded: boolean
  busy?: boolean
  rows: number
  empty: ReactNode
  csv: CsvList
  pane?: Pane
  children: ReactNode
}

const closed = { beside: false, asked: false, onClose: () => {} }

/** The end of a list that comes page by page: a button for the next rows, and from `MOST_ROWS` on where the rest of them are. */
export const NextRows = ({ query, rows }: { query: ListQuery; rows: number }) =>
  !query.hasNextPage ? null : rows >= MOST_ROWS ? (
    <p className="e2e-more muted">The first {count(rows)} rows are shown. The CSV file has all of them.</p>
  ) : (
    <p className="e2e-more">
      <Button variant="ghost" disabled={query.isFetchingNextPage} onClick={() => void query.fetchNextPage()}>
        Show {PAGE_ROWS} more
      </Button>
    </p>
  )

/** One list over the time range with its paging, waiting, failed and empty states, and what is open beside it; its `csv` has all of its rows, also the ones past `MOST_ROWS`. */
export const StatList = ({
  label,
  view,
  repo,
  query,
  loaded,
  busy = false,
  rows,
  empty,
  csv,
  pane,
  children,
}: StatListProps) => {
  const failed = query.isError && !loaded
  const none = loaded && rows === 0
  const { beside, asked, onClose } = pane ?? closed
  const waiting = beside && !asked && !loaded && !failed
  return (
    <>
      <ResultsMenu repo={repo} stale={query.isError && loaded} {...(none ? {} : { csv })} />
      <Beside
        id={LIST}
        label={label}
        view={view}
        busy={busy}
        beside={beside}
        asked={asked}
        openId={pane?.row}
        openLabel={pane?.label ?? label}
        name={pane?.label ?? label}
        onClose={onClose}
        opened={waiting ? <OpenedWaiting /> : asked || !(failed || none) ? pane?.body : null}
        list={
          failed ? (
            <ErrorState error={query.error} repo={repo} onRetry={() => void query.refetch()} />
          ) : !loaded ? (
            <Skeleton lines={12} />
          ) : none ? (
            empty
          ) : (
            <>
              {children}
              <NextRows query={query} rows={rows} />
            </>
          )
        }
      />
    </>
  )
}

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
