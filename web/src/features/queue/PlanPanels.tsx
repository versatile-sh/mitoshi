import { useMemo, useState } from 'react'
import { replacePlace } from '../../app/address'
import { go } from '../../app/navigate'
import type { PerformanceRoute } from '../../app/performance'
import { href } from '../../app/route'
import { HeatGrid, RankBars, TimeSeries } from '../../lib/chart'
import { duration, plural } from '../../lib/format'
import {
  Badge,
  Cell,
  ClipLink,
  ErrorState,
  Picker,
  Segmented,
  Skeleton,
  Table,
  Td,
  Th,
  useFirstLoad,
} from '../../ui'
import { NothingInRange } from '../onboarding/empty'
import { Evidence } from '../performance/Evidence'
import { readsLine } from '../performance/reads'
import { useQueue } from '../trends/api'
import { aroundNeed, DEFAULT_TARGET, hasHeat, needed, targets, verdictOf, type Capacity } from './plan'
import { useQueuePlan } from './planApi'
import '../performance/performance.css'
import './plan.css'

type QueueRoute = Extract<PerformanceRoute, { name: 'queue' }>

const DAYS = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun']
const HOURS = Array.from({ length: 24 }, (_, h) => `${String(h).padStart(2, '0')}:00`)

const measures = [
  { value: 'p95', label: 'p95 wait' },
  { value: 'p50', label: 'Median wait' },
  { value: 'jobs', label: 'Jobs' },
] as const

type Measure = (typeof measures)[number]['value']

/** The wait by hour of the week. */
export const Hours = ({ plan }: { plan: ReturnType<typeof useQueuePlan> }) => {
  const { data, isLoading, isError } = plan
  const first = useFirstLoad(isLoading, data !== undefined)
  const [measure, setMeasure] = useState<Measure>('p95')
  return (
    <Cell
      id="queue-hours"
      title="Wait by weekday and hour"
      span="full"
      size="m"
      info="Jobs by the hour they were created in, in the time zone of the display settings. p95: 95 of 100 jobs of that hour waited this long or less. An empty square had no job."
      data={data?.heat}
      stale={isError && data !== undefined}
      actions={
        <Segmented
          label="Measure"
          value={measure}
          options={measures.map((m) => ({ ...m }))}
          onChange={setMeasure}
        />
      }
    >
      {first || !data ? (
        <Skeleton lines={6} />
      ) : hasHeat(data.heat) ? (
        <div className="pf-slot">
          <HeatGrid
            label={`${measures.find((m) => m.value === measure)?.label ?? ''} by weekday and hour`}
            rows={DAYS}
            cols={HOURS}
            values={data.heat[measure]}
            kind={measure === 'jobs' ? 'count' : 'seconds'}
          />
          <Evidence lines={[readsLine(data.reads)]} />
        </div>
      ) : (
        <NothingInRange
          title="No started job in this range"
          why="The hours fill in once jobs ran inside the selected time range."
        />
      )}
    </Cell>
  )
}

const limitText = (c: Capacity | undefined): string =>
  c?.source === 'online' ? 'Runners online' : 'Most seen at once'

/** The jobs that ran and waited over time, against how many can run at once. */
export const Load = ({
  repo,
  label,
  capacity,
  onLabel,
}: {
  repo: string
  label: string | undefined
  capacity: Capacity[]
  onLabel: (label: string) => void
}) => {
  const { data, isLoading } = useQueue(repo)
  const first = useFirstLoad(isLoading, data !== undefined)
  const all = data?.saturation.series ?? []
  const shown = all.find((s) => s.label === label) ?? all[0]
  const known = capacity.find((c) => c.label === shown?.label)
  const axis = useMemo(
    () =>
      data
        ? { from: Date.parse(data.saturation.since), to: Date.parse(data.saturation.until) }
        : { from: 0, to: 1 },
    [data],
  )
  return (
    <Cell
      id="queue-load"
      title="Running and waiting"
      span="full"
      size="m"
      info="The most jobs of one runner label that ran at once in each interval, with those that waited on top. The dashed line is how many can run at once: the runners online, or the most seen running while another job waited."
      data={shown}
      actions={
        all.length > 1 && shown ? (
          <Picker
            label="Runner label"
            trigger={<span>{shown.label}</span>}
            options={all.map((s) => ({ value: s.label, text: s.label }))}
            value={shown.label}
            onSelect={onLabel}
          />
        ) : undefined
      }
    >
      {first ? (
        <Skeleton lines={6} />
      ) : shown && data ? (
        <TimeSeries
          label={`Jobs of ${shown.label} running and waiting over time`}
          axis={axis}
          size={data.saturation.bucket_s * 1000}
          form="stack"
          kind="count"
          series={[
            { key: 'running', label: 'Running', color: 'var(--running)', values: shown.running },
            { key: 'waiting', label: 'Waiting', color: 'var(--chart-queue)', values: shown.waiting },
          ]}
          limit={known?.now ? { value: known.now, label: limitText(known) } : undefined}
        />
      ) : (
        <NothingInRange
          title="No job ran in this range"
          why="Running and waiting jobs appear here once jobs ran inside the selected time range."
        />
      )}
    </Cell>
  )
}

const Needs = ({
  capacity,
  target,
  open,
  hrefOf,
}: {
  capacity: Capacity[]
  target: number
  open: string | undefined
  hrefOf: (label: string) => string
}) => (
  <Table label="Runners needed for the target" className="queue-needs pf-snug" density="tight" sticky stack>
    <thead>
      <tr>
        <th scope="col">Runner label</th>
        <Th num tip="95 of 100 jobs waited this long or less, as measured.">
          p95 wait
        </Th>
        <Th num tip="The runners online, or the most seen running at once while another job waited.">
          Today
        </Th>
        <Th num tip="The fewest runners that would have kept the p95 wait at or under the target.">
          Needed
        </Th>
        <th scope="col">Change</th>
      </tr>
    </thead>
    <tbody>
      {capacity.map((c) => {
        const need = needed(c, target)
        const verdict = verdictOf(c, target)
        return (
          <tr key={c.label}>
            <Td className="col-main">
              <span className="pf-name">
                <ClipLink
                  className="dt-name row-link"
                  to={hrefOf(c.label)}
                  current={c.label === open}
                  tip={c.label}
                >
                  {c.label}
                </ClipLink>
                <span className="pf-sub clip">{plural(c.jobs, 'job')}</span>
              </span>
            </Td>
            <Td className="col-num mono" label="p95 wait">
              {duration(c.measuredP95)}
            </Td>
            <Td className="col-num mono" label="Today">
              {c.now === null ? (
                <span className="muted">n/a</span>
              ) : (
                `${c.atLeast ? 'at least ' : ''}${c.now}`
              )}
            </Td>
            <Td className="col-num mono" label="Needed">
              {need ?? <span className="muted">n/a</span>}
            </Td>
            <Td label="Change">
              <Badge tone={verdict.tone}>{verdict.text}</Badge>
            </Td>
          </tr>
        )
      })}
    </tbody>
  </Table>
)

const Curve = ({ c, target }: { c: Capacity; target: number }) => {
  const need = needed(c, target)
  return (
    <div className="pf-slot">
      <RankBars
        label={`p95 wait of ${c.label} by number of runners`}
        kind="seconds"
        rows={aroundNeed(c, target).map((p) => ({
          id: String(p.runners),
          label: plural(p.runners, 'runner'),
          value: p.p95,
          note: [p.runners === c.now ? 'today' : '', p.runners === need ? 'enough for the target' : '']
            .filter(Boolean)
            .join(', '),
          color: need !== null && p.runners >= need ? 'var(--chart-passed)' : 'var(--chart-queue)',
        }))}
      />
      <p className="pf-note">
        {need === null
          ? `A job of this label waits ${duration(c.startS)} even with a free runner, so no number of runners keeps this target.`
          : `The jobs of the range replayed in the order they came, each taking the time it took. ${duration(c.startS)} of the wait is the start of a free runner.`}
      </p>
    </div>
  )
}

type TargetsProps = {
  capacity: Capacity[]
  first: boolean
  target: number
  open: string | undefined
  hrefOf: (label: string) => string
  onTarget: (target: number) => void
}

/** How many runners of each label would have kept the target. */
export const Targets = ({ capacity, first, target, open, hrefOf, onTarget }: TargetsProps) => (
  <Cell
    id="queue-needs"
    title="Runners for a target"
    size="flow"
    reason="At most twelve labels are listed, so the panel is as tall as its rows."
    info="How many runners of each label would have kept the p95 wait of the range at or under the target. The jobs are replayed in the order they came, each with the time it took."
    data={capacity}
    actions={
      <Segmented
        label="Longest p95 wait"
        value={String(target)}
        options={targets.map((t) => ({ value: String(t), label: duration(t) }))}
        onChange={(v) => onTarget(Number(v))}
      />
    }
  >
    {first ? (
      <Skeleton lines={5} />
    ) : capacity.length === 0 ? (
      <NothingInRange
        title="No job to replay"
        why="The plan needs jobs that started inside the selected time range."
      />
    ) : (
      <Needs capacity={capacity} target={target} open={open} hrefOf={hrefOf} />
    )}
  </Cell>
)

type OthersProps = { open: Capacity | undefined; first: boolean; target: number }

/** The wait that fewer or more runners of one label would have had. */
export const Others = ({ open, first, target }: OthersProps) => (
  <Cell
    id="queue-curve"
    title={open ? `With other numbers of ${open.label}` : 'With other numbers of runners'}
    size="flow"
    reason="At most ten numbers of runners are drawn, so the panel is as tall as its bars."
    info="The p95 wait the same jobs would have had with fewer or more runners of the chosen label."
    data={open?.curve}
  >
    {first ? (
      <Skeleton lines={5} />
    ) : open ? (
      <Curve c={open} target={target} />
    ) : (
      <NothingInRange title="No label to show" why="Choose a longer time range." />
    )}
  </Cell>
)

/** The wait by hour of the week, the load against the limit, and how many runners would have kept a target the reader picks. */
export const PlanPanels = ({ route }: { route: QueueRoute }) => {
  const plan = useQueuePlan(route.only)
  const { data, isLoading, isError, error, refetch } = plan
  const first = useFirstLoad(isLoading, data !== undefined)
  const target = route.target ?? DEFAULT_TARGET
  const capacity = data?.capacity ?? []
  const open = capacity.find((c) => c.label === route.label) ?? capacity[0]
  const at = (next: Partial<QueueRoute>): string => href({ ...route, ...next })
  if (isError && data === undefined)
    return (
      <Cell id="queue-hours" title="Wait by weekday and hour" span="full" size="s">
        <ErrorState error={error} onRetry={() => void refetch()} />
      </Cell>
    )
  return (
    <>
      <Hours plan={plan} />
      <Load
        repo={route.only ?? ''}
        label={open?.label}
        capacity={capacity}
        onLabel={(label) => go(at({ label }))}
      />
      <div className="pf-grid is-tables">
        <Targets
          capacity={capacity}
          first={first}
          target={target}
          open={open?.label}
          hrefOf={(label) => at({ label })}
          onTarget={(v) => replacePlace(at({ target: v }))}
        />
        <Others open={open} first={first} target={target} />
      </div>
    </>
  )
}
