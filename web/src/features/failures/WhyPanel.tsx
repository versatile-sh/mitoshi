import { useState } from 'react'
import { plural } from '../../lib/format'
import { isNotFound } from '../../lib/problem'
import { nameOf } from '../../lib/repo'
import { Button, Cell, Chip, ErrorState, MultiSelect, Segmented, Skeleton, Toolbar } from '../../ui'
import { ReadMore } from '../fleet/ReadMore'
import { pageBase } from '../insights/copy'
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

const PAGE = 50
const WHOLE = 14
const MOST_ROWS = 300

const verb = { done: 'read', doing: 'Reading', ask: 'Read' }

type ListProps = {
  rows: FailedRow[]
  shown: FailedRow[]
  causes: CauseRow[]
  reading: number
  filter: FailFilter
  loading: boolean
  room: boolean
  finished: number
  why: ReturnType<typeof useFleetFailures>['why']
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

const Empty = ({ rows, shown, finished, filter, onFilter }: ListProps) => {
  if (rows.length === 0)
    return (
      <NothingInRange
        title="No failed runs"
        why={
          finished > 0
            ? `${plural(finished, 'finished run')} in the range, and none failed.`
            : 'No run of these repositories finished in the time range.'
        }
      />
    )
  if (shown.length === 0)
    return (
      <GuidedEmpty
        title={filter.red ? 'Every default branch is green' : 'No failed run matches the filters'}
        why={`${plural(rows.length, 'failed run')} in the range, none with these filters.`}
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

const Lead = ({ causes, shown }: Pick<ListProps, 'causes' | 'shown'>) => {
  const lead = causes.slice(0, LEAD)
  const hit = new Set(lead.flatMap((c) => c.rows)).size
  if (causes.length <= LEAD || hit <= LEAD) return null
  return (
    <p className="fleet-lead">
      {`The first ${LEAD} causes are behind `}
      <b>{`${hit} of ${plural(shown.length, 'failed run')}`}</b>.
    </p>
  )
}

const Picked = ({ filter, onFilter }: Pick<ListProps, 'filter' | 'onFilter'>) => (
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

/** The causes of the failed runs, or the runs themselves, with the filters of the page. */
export const WhyPanel = (p: ListProps) => {
  const { rows, shown, causes, reading, filter, loading, room, why, onFilter } = p
  const asRuns = filter.view === 'runs'
  const total = asRuns ? shown.length : causes.length
  const view = JSON.stringify(filter)
  const [more, setMore] = useState({ view, pages: 0 })
  const pages = more.view === view ? more.pages : 0
  const limit = Math.min(MOST_ROWS, (room ? PAGE : WHOLE) + pages * PAGE)
  const hidden = Math.max(0, total - limit)
  const base = pageBase()
  const meta = asRuns
    ? shown.length === rows.length
      ? plural(rows.length, 'run')
      : `${shown.length} of ${rows.length}`
    : plural(causes.length, 'cause')
  return (
    <Cell
      id="fleet-failures"
      size={room ? 'fill' : 'grow'}
      title={asRuns ? 'Failed runs' : 'Causes'}
      info="Causes are cut out of the logs and counted once per run; the same cause in several jobs or runs is one line. Runner and network errors are one cause across repositories. The one that failed most runs comes first."
      meta={loading ? undefined : meta}
      metaReserve="00 causes"
      actions={
        <Toolbar>
          <Segmented
            label="Show"
            value={filter.view}
            options={[
              { value: 'causes', label: 'Causes' },
              { value: 'runs', label: 'Runs' },
            ]}
            onChange={(v) => onFilter({ view: v })}
          />
          <MultiSelect
            label="Kind"
            options={failKinds.filter((k) => rows.some((r) => r.kind === k))}
            labels={failKindLabel}
            value={filter.kinds}
            onChange={(next) => onFilter({ kinds: failKinds.filter((k) => next.includes(k)) })}
          />
        </Toolbar>
      }
    >
      {loading ? (
        <Skeleton lines={8} />
      ) : (
        <>
          {rows.length > 0 ? (
            <div className="fleet-top">
              <div className="fail-picks">
                {filter.red || filter.most || filter.slot ? (
                  <Picked filter={filter} onFilter={onFilter} />
                ) : asRuns ? null : (
                  <Lead causes={causes} shown={shown} />
                )}
              </div>
              {why.isError ? null : (
                <ReadMore
                  read={rows.filter((r) => r.read).length}
                  total={rows.length}
                  reading={reading}
                  noun="failed"
                  verb={verb}
                  failed
                />
              )}
            </div>
          ) : null}
          {why.isError && !asRuns && rows.length > 0 ? (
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
          ) : asRuns ? (
            <FailedRuns rows={shown.slice(0, limit)} />
          ) : (
            <ol className="ins-list is-fleet">
              {causes.slice(0, limit).map((c) => (
                <CauseItem key={c.id} c={c} base={base} />
              ))}
            </ol>
          )}
          {hidden > 0 ? (
            <p className="ins-more">
              {limit < MOST_ROWS ? (
                <Button onClick={() => setMore({ view, pages: pages + 1 })}>
                  {`Show ${Math.min(PAGE, hidden)} more`}
                </Button>
              ) : null}
              <span className="muted">{`${limit} of ${total} shown`}</span>
            </p>
          ) : null}
        </>
      )}
    </Cell>
  )
}
