import { useMemo, useState } from 'react'
import type { PerformanceRoute } from '../../app/performance'
import { bytes, duration, pct, plural } from '../../lib/format'
import {
  Badge,
  Cell,
  ErrorState,
  Meter,
  Segmented,
  Skeleton,
  Table,
  Td,
  Th,
  capped,
  useFirstLoad,
} from '../../ui'
import { money } from '../cost/derive'
import { ClipText } from '../fleet/ClipText'
import { GuidedEmpty, NothingInRange, docsAction } from '../onboarding/empty'
import { CsvLink } from '../performance/CsvLink'
import { Evidence } from '../performance/Evidence'
import { readsLine, sampledLine } from '../performance/reads'
import { inScope } from './report'
import {
  pickJobs,
  runnerFilters,
  verdictText,
  type RunnerFilter,
  type RunnerReport,
  type SizedJob,
} from './runners'
import { runnersCsv, useRunnerSizes } from './tuningApi'

type TuningRoute = Extract<PerformanceRoute, { name: 'tuning' }>

const ROWS = 60

const names: Record<RunnerFilter, string> = {
  all: 'All',
  change: 'To change',
  sampled: 'Sampled',
  unknown: 'No samples',
}

const nothing: Record<RunnerFilter, { title: string; why: string }> = {
  all: {
    title: 'No job in this range',
    why: 'The jobs of the runs in the selected time range are listed here.',
  },
  change: {
    title: 'No runner to change',
    why: 'Every job that was sampled has the smallest runner that fits it.',
  },
  sampled: { title: 'No job was sampled', why: 'The sampler has not measured a job of this range yet.' },
  unknown: { title: 'Every job was sampled', why: 'No job of this range is without samples.' },
}

const Used = ({ value, label, hot }: { value: number; label: string; hot: boolean }) => (
  <span className="tn-used">
    <Meter value={value} label={label} tone={hot ? 'danger' : 'accent'} />
    <span className="mono">{pct(value)}</span>
  </span>
)

const change = (micros: number): string =>
  Math.abs(micros) < 10_000 ? 'the same' : `${money(Math.abs(micros))} ${micros > 0 ? 'less' : 'more'}`

const Row = ({ j }: { j: SizedJob }) => {
  const v = verdictText(j)
  const u = j.usage
  const none = <span className="muted">n/a</span>
  return (
    <tr>
      <Td className="col-main">
        <span className="pf-name">
          <ClipText className="dt-name" tip={`${j.job}, ${j.workflow} of ${j.repo}`}>
            {j.job}
          </ClipText>
          <span className="pf-sub clip">
            {j.repo} · {j.workflow}
          </span>
        </span>
      </Td>
      <Td className="col-text" label="Runner">
        <ClipText
          className="mono"
          tip={
            u
              ? `${j.runner}: ${plural(u.cores, 'core')} and ${bytes(u.memTotal)}, as the sampler saw it`
              : j.runner || 'Unknown'
          }
        >
          {j.runner || 'Unknown'}
        </ClipText>
      </Td>
      <Td label="CPU">
        {u ? (
          <Used value={u.cpuP95Pct} label={`CPU of ${j.job} at p95`} hot={j.verdict === 'larger'} />
        ) : (
          none
        )}
      </Td>
      <Td label="Memory">
        {u ? (
          <Used value={u.memPeakPct} label={`Memory peak of ${j.job}`} hot={j.verdict === 'memory'} />
        ) : (
          none
        )}
      </Td>
      <Td className="col-text" label="What fits">
        {j.verdict === 'no_samples' ? (
          <span className="muted">{v.text}</span>
        ) : (
          <Badge tone={v.tone} title={v.why}>
            {v.text}
          </Badge>
        )}
      </Td>
      <Td className="col-num mono" label="Time">
        {duration(j.durationS)}
        {j.class && Math.abs(j.afterS - j.durationS) >= 1 ? (
          <span className="tn-then">
            {j.bestCase ? 'at best ' : 'then '}
            {duration(j.afterS)}
          </span>
        ) : null}
      </Td>
      <Td className="col-num mono" label="30 days">
        {j.monthCostMicros === null ? (
          j.class ? (
            none
          ) : (
            <span className="muted">{u ? 'the same' : 'n/a'}</span>
          )
        ) : (
          change(j.monthCostMicros)
        )}
      </Td>
    </tr>
  )
}

const Sizes = ({ data }: { data: RunnerReport }) =>
  data.sizesSource ? (
    <p className="pf-note">
      Sizes and labels of the runners as{' '}
      <a href={data.sizesSource} target="_blank" rel="noreferrer noopener">
        GitHub lists them
      </a>
      {data.sizesAsOf ? ` on ${data.sizesAsOf}` : ''}. A runner of your own has no list, so only what the job
      needs is shown.
    </p>
  ) : null

/** The processor and the memory each job used, the runner it has, the smallest one that fits and what moving would do to its time and its price. */
export const RunnersView = ({ route }: { route: TuningRoute }) => {
  const { data, isLoading, isError, error, refetch, arg } = useRunnerSizes(route.only)
  const first = useFirstLoad(isLoading, data !== undefined)
  const [filter, setFilter] = useState<RunnerFilter>('all')
  const all = useMemo(
    () => (data?.jobs ?? []).filter(inScope({ repo: route.only, workflow: route.workflow })),
    [data, route.only, route.workflow],
  )
  const picked = pickJobs(all, filter)
  const { rows, hidden } = capped(picked, ROWS)
  const unknown = pickJobs(all, 'unknown').length
  const none = all.length > 0 && unknown === all.length
  return (
    <Cell
      id="tuning-runners"
      title="The runner of each job"
      span="full"
      size="fill"
      info="CPU is the 95th percentile and memory the peak of the samples. The runner that fits keeps a quarter of the memory free and the time within a tenth; a larger one is advised only when the processor was full for half of the time or more."
      data={all}
      actions={
        <>
          <Segmented
            label="Jobs"
            value={filter}
            options={runnerFilters.map((f) => ({
              value: f,
              label: `${names[f]} ${pickJobs(all, f).length}`,
            }))}
            onChange={setFilter}
          />
          <CsvLink to={runnersCsv(arg)} part={Boolean(route.only)} />
        </>
      }
    >
      {isError && !data ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : first || !data ? (
        <Skeleton lines={8} />
      ) : (
        <div className="pf-slot">
          {none ? (
            <GuidedEmpty
              title="No job was sampled yet"
              why="The size of a runner is judged from its processor and memory while the job works. Add the sampler to a workflow and its jobs get an answer after three runs."
              action={docsAction('guide/04-sampler-action.md', 'Add the sampler')}
            />
          ) : null}
          {rows.length > 0 ? (
            <Table label="Runner sizes by job" className="tn-runners" density="tight" sticky={!none} stack>
              <thead>
                <tr>
                  <th scope="col">Job</th>
                  <th scope="col">Runner</th>
                  <Th tip="The 95th percentile of the processor, of all of its cores.">CPU</Th>
                  <Th tip="The most memory in use at any moment.">Memory</Th>
                  <Th tip="The runner to move to, or that the one it has is right.">What fits</Th>
                  <Th num tip="The time of one machine today and, for another runner, what it would be.">
                    Time
                  </Th>
                  <Th
                    num
                    tip="What moving to the runner that fits changes on the bill, at the pace of the range."
                  >
                    30 days
                  </Th>
                </tr>
              </thead>
              <tbody>
                {rows.map((j) => (
                  <Row key={`${j.repo}/${j.workflow}/${j.job}`} j={j} />
                ))}
              </tbody>
            </Table>
          ) : all.length === 0 && filter === 'all' ? (
            <NothingInRange {...nothing.all} />
          ) : (
            <GuidedEmpty {...nothing[filter]} />
          )}
          {hidden > 0 ? (
            <p className="pf-note">
              The first {ROWS} of {plural(picked.length, 'job')}. The CSV holds every one.
            </p>
          ) : null}
          {unknown > 0 && !none ? (
            <p className="pf-note">
              {plural(unknown, 'job has', 'jobs have')} no samples: add{' '}
              <a
                href="https://github.com/versatile-sh/mitoshi/blob/main/docs/guide/04-sampler-action.md"
                target="_blank"
                rel="noreferrer noopener"
              >
                the sampler
              </a>{' '}
              to {unknown === 1 ? 'its workflow' : 'their workflows'} to know what fits.
            </p>
          ) : null}
          <Sizes data={data} />
          <Evidence lines={[sampledLine(data.coverage), readsLine(data.reads)]} />
        </div>
      )}
    </Cell>
  )
}
