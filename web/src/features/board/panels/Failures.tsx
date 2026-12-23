import { useMemo, useState } from 'react'
import { go } from '../../../app/navigate'
import { href } from '../../../app/route'
import { usePrefs } from '../../../lib/prefs'
import { ratesOver } from '../../../lib/rates'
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

type FailuresOfProps = PanelProps & {
  failures: Pick<ReturnType<typeof useFleetFailures>, 'runs' | 'rows' | 'reading' | 'why'>
  loading: boolean
}

const Chart = ({ panel, failures: { runs, rows }, loading }: FailuresOfProps) => {
  const [filter, setFilter] = useState(plain)
  const onFilter = (next: Partial<FailFilter>): void => {
    if (next.slot) go(failuresWith({ over: 'hours', slot: next.slot }))
    else setFilter((f) => ({ ...f, ...next }))
  }
  const shared = { runs, rows, filter, loading, room: true, onFilter }
  return panel === 'failures-most' ? (
    <Most {...shared} toOf={(most) => failuresWith({ by: filter.by, most })} />
  ) : (
    <OverTime {...shared} />
  )
}

const Causes = ({ failures: { runs, rows, reading, why }, loading }: FailuresOfProps) => {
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
      finished={ratesOver(runs).of}
      why={why}
      onFilter={(next) => setFilter((f) => ({ ...f, ...next }))}
    />
  )
}

/** A panel about failures with the runs it is to show. */
export const FailuresOf = (drawn: FailuresOfProps) => {
  switch (drawn.panel) {
    case 'failures-over-time':
    case 'failures-most':
      return <Chart {...drawn} />
    case 'failures-causes':
      return <Causes {...drawn} />
    default:
      return <Figures runs={drawn.failures.runs} rows={drawn.failures.rows} loading={drawn.loading} />
  }
}

/** The panels of the page about failures, each alone in its place on a board. */
export const FailuresPanel = ({ panel }: PanelProps) => {
  const failures = useFleetFailures()
  const { data, rows, why, isLoading, error, refetch } = failures
  const first = useFirstLoad(isLoading, data !== undefined)
  if (isUnread(failures)) return <NotRead panel={panel} error={error} onRetry={refetch} />
  return (
    <FailuresOf panel={panel} failures={failures} loading={first || (why.isLoading && rows.length > 0)} />
  )
}
