import { useMemo, useState } from 'react'
import { roomFor, useFirstRows } from '../../lib/firstRows'
import { count, plural } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { isNotFound } from '../../lib/problem'
import { nameOf } from '../../lib/repo'
import {
  Button,
  Cell,
  Chip,
  ErrorState,
  MultiSelect,
  Segmented,
  Skeleton,
  Toolbar,
  type PanelAction,
} from '../../ui'
import { PickList } from '../fleet/PickList'
import { ReadMore } from '../fleet/ReadMore'
import { useWhichRepos } from '../fleet/whichRepos'
import { docsAction, GuidedEmpty, NothingInRange } from '../onboarding/empty'
import { CauseItem } from './CauseItem'
import { FailedRuns } from './FailedRuns'
import type { useFleetFailures } from './fleetApi'
import {
  failKindLabel,
  failKinds,
  hours,
  noFailFilter,
  weekdays,
  type CauseRow,
  type FailedRow,
  type FailFilter,
} from './fleetCauses'
import { causeItem, runItem } from './pickItems'

const PAGE = 50
const WHOLE = 14
const MOST_ROWS = 300

const verb = { done: 'read', doing: 'Reading', ask: 'Read' }

/** `one` is for the page of one repository; there `picked` names the row that is open beside the list, and is null where rows open in place. */
export type WhyPanelProps = {
  rows: FailedRow[]
  shown: FailedRow[]
  causes: CauseRow[]
  reading: number
  filter: FailFilter
  loading: boolean
  room: boolean
  finished: number
  why: ReturnType<typeof useFleetFailures>['why']
  one?: boolean
  picked?: string | null
  more?: readonly PanelAction[]
  onFilter: (next: Partial<FailFilter>) => void
}

const slotName = (slot: string): string => {
  const [day, hour] = slot.split('-').map(Number)
  return `${weekdays[day ?? 0] ?? ''} ${hours[hour ?? 0] ?? ''}:00`
}

const mostName = (id: string): string => {
  const at = id.indexOf(':')
  return `${id.slice(at + 1)} in ${nameOf(id.slice(0, at))}`
}

const Empty = ({ rows, shown, finished, filter, onFilter }: WhyPanelProps) => {
  const where = useWhichRepos()
  if (rows.length === 0)
    return (
      <NothingInRange
        title={finished > 0 ? 'No failed runs' : 'No finished run in this range'}
        why={
          finished > 0
            ? `${plural(finished, 'finished run')} in the range, and none failed.`
            : `Failures are read from the runs of ${where} that finished.`
        }
      />
    )
  if (shown.length === 0)
    return (
      <GuidedEmpty
        title="No failed run matches the filters"
        why={`${plural(rows.length, 'failed run')} in the range, none ${filter.red ? 'of them the newest run of its workflow on a default branch' : 'with these filters'}.`}
        action={{ kind: 'button', label: 'Clear the filters', onClick: () => onFilter(noFailFilter) }}
      />
    )
  return (
    <GuidedEmpty
      title={shown.some((r) => r.read) ? 'No cause found' : 'No failed run was read yet'}
      why={
        shown.some((r) => r.read)
          ? 'The logs of these runs did not name one.'
          : 'Mitoshi lists every run and reads the logs of one when somebody opens it, or when you ask for more here. It costs a few GitHub requests per run, so it never starts on its own.'
      }
      action={docsAction('DIAGNOSIS.md', 'Read how failures are diagnosed')}
    />
  )
}

const LEAD = 5

const behindFirst = (causes: readonly CauseRow[]): number =>
  causes.length <= LEAD ? 0 : new Set(causes.slice(0, LEAD).flatMap((c) => c.rows)).size

const Lead = ({ hit, failed }: { hit: number; failed: number }) => (
  <p className="fleet-lead">
    {`The first ${LEAD} causes are behind `}
    <b>{`${count(hit)} of ${plural(failed, 'failed run')}`}</b>.
  </p>
)

const Picked = ({ filter, onFilter }: Pick<WhyPanelProps, 'filter' | 'onFilter'>) => (
  <>
    {filter.red ? (
      <Chip removeLabel="Show every failure" onRemove={() => onFilter({ red: false })}>
        Red now
      </Chip>
    ) : null}
    {filter.most ? (
      <Chip removeLabel="Show every job, step and test" onRemove={() => onFilter({ most: '' })}>
        {mostName(filter.most)}
      </Chip>
    ) : null}
    {filter.slot ? (
      <Chip removeLabel="Show every hour" onRemove={() => onFilter({ slot: '' })}>
        {slotName(filter.slot)}
      </Chip>
    ) : null}
  </>
)

type RowsProps = Pick<WhyPanelProps, 'one' | 'picked'> & {
  asRuns: boolean
  found: readonly CauseRow[]
  failed: readonly FailedRow[]
  limit: number
}

const causeId = (c: CauseRow): string => c.id

const Causes = ({ causes, one }: { causes: readonly CauseRow[]; one: boolean }) => {
  const { rows, waiting } = useFirstRows(causes, causeId)
  return (
    <ol className={one ? 'ins-list is-fleet is-one' : 'ins-list is-fleet'} style={roomFor(waiting)}>
      {rows.map((c) => (
        <CauseItem key={c.id} c={c} one={one} />
      ))}
    </ol>
  )
}

const Rows = ({ asRuns, found, failed, limit, one = false, picked = null }: RowsProps) => {
  const causes = useMemo(() => found.slice(0, limit), [found, limit])
  const runs = useMemo(() => failed.slice(0, limit), [failed, limit])
  const now = useNow(RELATIVE_TICK_MS)
  const beside = picked !== null
  const items = useMemo(
    () => (!beside ? [] : asRuns ? runs.map((r) => runItem(r, now)) : causes.map((c) => causeItem(c, now))),
    [beside, asRuns, runs, causes, now],
  )
  if (beside) return <PickList label={asRuns ? 'Failed runs' : 'Causes'} items={items} picked={picked} />
  return asRuns ? <FailedRuns rows={runs} one={one} /> : <Causes causes={causes} one={one} />
}

/** The switch between the causes and the runs they failed. */
export const ShowSwitch = ({
  value,
  onFilter,
}: {
  value: FailFilter['view']
  onFilter: (next: Partial<FailFilter>) => void
}) => (
  <Segmented
    label="Show"
    value={value}
    options={[
      { value: 'causes', label: 'Causes' },
      { value: 'runs', label: 'Runs' },
    ]}
    onChange={(view) => onFilter({ view })}
  />
)

/** The causes of the failed runs, or the runs themselves, with the filters of the page. */
export const WhyPanel = (p: WhyPanelProps) => {
  const { rows, shown, causes, reading, filter, loading, room, why, one = false, picked = null, onFilter } = p
  const asRuns = filter.view === 'runs'
  const total = asRuns ? shown.length : causes.length
  const view = JSON.stringify(filter)
  const [more, setMore] = useState({ view, pages: 0 })
  const pages = more.view === view ? more.pages : 0
  const limit = room ? MOST_ROWS : Math.min(MOST_ROWS, WHOLE + pages * PAGE)
  const hidden = Math.max(0, total - limit)
  const read = rows.filter((r) => r.read).length
  const kinds = failKinds.filter((k) => rows.some((r) => r.kind === k))
  const narrowed = filter.red || filter.most !== '' || filter.slot !== ''
  const hit = one || asRuns || narrowed ? 0 : behindFirst(causes)
  const leads = hit > LEAD
  const partial = read < rows.length && !why.isError
  const unknown = why.isError && !asRuns && rows.length > 0
  const beside = picked !== null && total > 0 && !unknown
  const meta =
    asRuns && shown.length < rows.length
      ? `${count(shown.length)} of ${count(rows.length)}`
      : one
        ? count(total)
        : plural(total, asRuns ? 'run' : 'cause')
  const kind =
    kinds.length > 1 || filter.kinds.length > 0 ? (
      <MultiSelect
        label="Kind"
        options={kinds}
        labels={failKindLabel}
        value={filter.kinds}
        onChange={(next) => onFilter({ kinds: failKinds.filter((k) => next.includes(k)) })}
      />
    ) : null
  return (
    <Cell
      id="fleet-failures"
      size={room ? 'fill' : 'grow'}
      title={asRuns ? 'Failed runs' : 'Causes'}
      info={`Why the runs failed, read from their logs. A cause counts once per run, and the same cause in several jobs or runs is one line.${one ? '' : ' Runner and network errors are one cause across repositories.'} The one that failed most runs stands first.`}
      meta={loading || rows.length === 0 ? undefined : meta}
      metaReserve={one ? '00' : '00 causes'}
      more={p.more}
      actions={
        one ? (
          kind
        ) : (
          <Toolbar>
            <ShowSwitch value={filter.view} onFilter={onFilter} />
            {kind}
          </Toolbar>
        )
      }
    >
      {loading ? (
        <Skeleton lines={8} />
      ) : (
        <>
          {rows.length > 0 && (narrowed || leads || partial) ? (
            <div className={beside ? 'pick-top' : 'fleet-top'}>
              {narrowed ? (
                <div className="fail-picks">
                  <Picked filter={filter} onFilter={onFilter} />
                </div>
              ) : leads ? (
                <Lead hit={hit} failed={shown.length} />
              ) : null}
              {why.isError ? null : (
                <ReadMore
                  read={read}
                  total={rows.length}
                  reading={reading}
                  noun="failed"
                  verb={verb}
                  failed
                />
              )}
            </div>
          ) : null}
          {unknown ? (
            isNotFound(why.error) ? (
              <GuidedEmpty
                title="This server does not say why runs fail"
                why="It is older than this page. The failed runs are listed; the causes need a newer Mitoshi."
                action={{
                  kind: 'button',
                  label: 'Show the failed runs',
                  onClick: () => onFilter({ view: 'runs' }),
                }}
              />
            ) : (
              <ErrorState error={why.error} onRetry={why.refetch} />
            )
          ) : total === 0 ? (
            <Empty {...p} />
          ) : (
            <Rows asRuns={asRuns} found={causes} failed={shown} limit={limit} one={one} picked={picked} />
          )}
          {hidden > 0 ? (
            <p className={picked === null ? 'ins-more' : 'ins-more pick-more'}>
              {limit < MOST_ROWS ? (
                <Button onClick={() => setMore({ view, pages: pages + 1 })}>
                  {`Show ${Math.min(PAGE, hidden)} more`}
                </Button>
              ) : null}
              <span className="muted">{`${count(limit)} of ${count(total)} shown`}</span>
            </p>
          ) : null}
        </>
      )}
    </Cell>
  )
}
