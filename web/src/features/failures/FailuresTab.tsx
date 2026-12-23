import { useMemo, useState } from 'react'
import { useMedia } from '../../lib/media'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { usePrefs } from '../../lib/prefs'
import { runName, runWorkflowLine } from '../../lib/runName'
import { AtTabsEnd, Cell, ErrorState, Skeleton, useFirstLoad } from '../../ui'
import { saveCsv } from '../fleet/csv'
import { OPEN, usePicked } from '../fleet/pick'
import { BESIDE } from '../fleet/room'
import { usePlaceQuery } from '../fleet/usePlaceQuery'
import { SCOPE } from '../scope/tabs'
import { CauseBody, CopyCause } from './CauseItem'
import { OpenFailedRun, RunBody } from './FailedRuns'
import { useFleetFailures } from './fleetApi'
import {
  causesCsv,
  causesOf,
  failedRunsCsv,
  failKindLabel,
  filterRows,
  readFailFilter,
  writeFailFilter,
  type CauseRow,
  type FailedRow,
  type FailFilter,
} from './fleetCauses'
import { causeKey, failedKey } from './pickItems'
import { ShowSwitch, WhyPanel } from './WhyPanel'
import '../run/parts.css'
import '../fleet/fleetPage.css'
import '../insights/insights.css'
import '../insights/fleetInsights.css'
import './fleetFailures.css'

const OpenCause = ({ c }: { c: CauseRow }) => {
  const now = useNow(RELATIVE_TICK_MS)
  return (
    <Cell
      id="failure"
      size="fill"
      title={c.name}
      data={{
        ...c.cause,
        title: c.title,
        kind: failKindLabel[c.kind],
        places: c.places,
        jobs: c.jobs,
        runs: c.rows.map((r) => r.run.id),
      }}
      actions={<CopyCause c={c} />}
    >
      <div className="pick-open">
        <CauseBody c={c} now={now} />
      </div>
    </Cell>
  )
}

const OpenRow = ({ row }: { row: FailedRow }) => (
  <Cell
    id="failure"
    size="fill"
    title={runName(row.run)}
    meta={runWorkflowLine(row.run)}
    data={row}
    actions={<OpenFailedRun row={row} />}
  >
    <div className="pick-open">
      <RunBody row={row} />
    </div>
  </Cell>
)

const Opening = () => (
  <Cell id="failure" size="fill" title="What failed">
    <Skeleton lines={8} />
  </Cell>
)

const useView = (loading: boolean, rows: readonly FailedRow[], asked: boolean): FailFilter['view'] | null => {
  const [start, setStart] = useState<FailFilter['view'] | null>(null)
  if (start === null && !loading && rows.length > 0)
    setStart(rows.some((r) => r.hits.length > 0) ? 'causes' : 'runs')
  return asked ? null : start
}

/** Why the open repository fails: the causes of its failed runs, or the runs, with the chosen one open beside the list; a window without room for two opens it in its row. The runs come first while none of them was read. */
export const FailuresTab = () => {
  const { data, runs, rows, reading, why, isLoading, isError, error, refetch } = useFleetFailures()
  const first = useFirstLoad(isLoading, data !== undefined)
  const loading = first || (why.isLoading && rows.length > 0)
  const both = useMedia(BESIDE)
  const now = useNow(null)
  const { timezone } = usePrefs()
  const [query, change] = usePlaceQuery()
  const start = useView(loading, rows, query.has('view'))
  const filter = useMemo(() => {
    const asked = readFailFilter(query)
    return start ? { ...asked, view: start } : asked
  }, [query, start])
  const shown = useMemo(() => filterRows(rows, filter, timezone), [rows, filter, timezone])
  const causes = useMemo(() => causesOf(shown), [shown])
  const finished = useMemo(() => runs.filter((r) => r.status === 'completed').length, [runs])
  const cause = usePicked(causes, causeKey)
  const run = usePicked(shown, failedKey)
  const asRuns = filter.view === 'runs'
  const onFilter = (next: Partial<FailFilter>): void =>
    change((q) => {
      writeFailFilter(q, next)
      if (!next.view) return
      q.set('view', next.view)
      q.delete(OPEN)
    })

  if (isError && data === undefined)
    return (
      <Cell id="fleet-failures" size="fill" title="Causes">
        <ErrorState error={error} onRetry={() => void refetch()} />
      </Cell>
    )
  const picked = asRuns ? run && failedKey(run) : cause && causeKey(cause)
  return (
    <div className="fill-host">
      <AtTabsEnd base={SCOPE}>
        <ShowSwitch value={filter.view} onFilter={onFilter} />
      </AtTabsEnd>
      <div className="panel-frame pick-frame">
        <WhyPanel
          rows={rows}
          shown={shown}
          causes={causes}
          reading={reading}
          filter={filter}
          loading={loading}
          room
          finished={finished}
          why={why}
          one
          picked={both ? (picked ?? '') : null}
          more={[
            {
              label: 'Save as CSV',
              icon: 'download',
              disabled: picked === undefined,
              run: () =>
                saveCsv(
                  `mitoshi-${asRuns ? 'failed-runs' : 'causes'}-${new Date(now).toISOString().slice(0, 10)}.csv`,
                  asRuns ? failedRunsCsv(shown) : causesCsv(causes),
                ),
            },
          ]}
          onFilter={onFilter}
        />
        {!both ? null : loading ? (
          <Opening />
        ) : asRuns ? (
          run && <OpenRow key={picked} row={run} />
        ) : (
          cause && <OpenCause key={picked} c={cause} />
        )}
      </div>
    </div>
  )
}
