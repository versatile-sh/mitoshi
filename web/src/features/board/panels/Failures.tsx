import { useMemo, useState } from 'react'
import { go } from '../../../app/navigate'
import { href } from '../../../app/route'
import { usePrefs } from '../../../lib/prefs'
import { useFirstLoad } from '../../../ui'
import { useFleetFailures } from '../../failures/fleetApi'
import {
  causesOf,
  filterRows,
  readFailFilter,
  writeFailFilter,
  type FailFilter,
} from '../../failures/fleetCauses'
import { Most, OverTime } from '../../failures/FailureCharts'
import { Figures } from '../../failures/FleetFailuresPage'
import { WhyPanel } from '../../failures/WhyPanel'
import { isUnread, NotRead, type PanelProps } from './parts'

const plain = readFailFilter(new URLSearchParams())

const failuresWith = (picked: Partial<FailFilter>): string => {
  const query = new URLSearchParams()
  writeFailFilter(query, picked)
  return href({ name: 'failures', query: query.toString() })
}

type Failures = ReturnType<typeof useFleetFailures>
type Drawn = PanelProps & { failures: Failures; loading: boolean }

const Chart = ({ panel, failures: { runs, rows }, loading }: Drawn) => {
  const [filter, setFilter] = useState(plain)
  const onFilter = (next: Partial<FailFilter>): void => {
    if (next.slot) go(failuresWith({ over: 'hours', slot: next.slot }))
    else setFilter((f) => ({ ...f, ...next }))
  }
  const shared = { rows, filter, loading, room: true, onFilter }
  return panel === 'failures-most' ? (
    <Most {...shared} toOf={(most) => failuresWith({ by: filter.by, most })} />
  ) : (
    <OverTime {...shared} runs={runs} />
  )
}

const Causes = ({ failures: { runs, rows, reading, why }, loading }: Drawn) => {
  const [filter, setFilter] = useState(plain)
  const { timezone } = usePrefs()
  const shown = useMemo(() => filterRows(rows, filter, timezone), [rows, filter, timezone])
  const causes = useMemo(() => causesOf(shown), [shown])
  return (
    <WhyPanel
      rows={rows}
      shown={shown}
      causes={causes}
      reading={reading}
      filter={filter}
      loading={loading}
      room
      finished={runs.filter((r) => r.status === 'completed').length}
      why={why}
      onFilter={(next) => setFilter((f) => ({ ...f, ...next }))}
    />
  )
}

/** The panels of the page about failures, each alone in its place on a board. */
export const FailuresPanel = ({ panel }: PanelProps) => {
  const failures = useFleetFailures()
  const { data, runs, rows, why, isLoading, error, refetch } = failures
  const first = useFirstLoad(isLoading, data !== undefined)
  const loading = first || (why.isLoading && rows.length > 0)
  if (isUnread(failures)) return <NotRead panel={panel} error={error} onRetry={refetch} />
  switch (panel) {
    case 'failures-over-time':
    case 'failures-most':
      return <Chart panel={panel} failures={failures} loading={loading} />
    case 'failures-causes':
      return <Causes panel={panel} failures={failures} loading={loading} />
    default:
      return <Figures runs={runs} rows={rows} loading={loading} />
  }
}
