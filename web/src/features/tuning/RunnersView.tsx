import { useMemo, useState } from 'react'
import type { PerformanceRoute } from '../../app/performance'
import { count, plural } from '../../lib/format'
import { Cell, ErrorState, Segmented, Skeleton, Table, Th, capped, useFirstLoad } from '../../ui'
import { GuidedEmpty, NothingInRange, docsAction } from '../onboarding/empty'
import { CsvLink } from '../performance/CsvLink'
import { Evidence } from '../performance/Evidence'
import { readsLine, sampledLine } from '../performance/reads'
import { isWithoutFile, NoFile } from './NoFile'
import { inScope } from './report'
import { pickJobs, runnerFilters, type RunnerFilter, type RunnerReport } from './runners'
import { SizedRow } from './SizedRow'
import { runnersCsv, useRunnerSizes } from './tuningApi'

type TuningRoute = Extract<PerformanceRoute, { name: 'tuning' }>

const ROWS = 60

const names: Record<RunnerFilter, string> = {
  all: 'All',
  change: 'To change',
  sampled: 'Measured',
  unknown: 'Not measured',
}

const nothing: Record<RunnerFilter, { title: string; why: string }> = {
  all: {
    title: 'No job in this range',
    why: 'The jobs of the runs in the selected time range are listed here.',
  },
  change: {
    title: 'No runner to change',
    why: 'Every measured job has the smallest runner that fits it.',
  },
  sampled: { title: 'No job was measured', why: 'The sampler has not measured a job of this range yet.' },
  unknown: { title: 'Every job was measured', why: 'Nothing is missing in this range.' },
}

const Sizes = ({ data }: { data: RunnerReport }) =>
  data.sizesSource ? (
    <p className="pf-note">
      The sizes come from{' '}
      <a className="goes" href={data.sizesSource} target="_blank" rel="noreferrer noopener">
        GitHub&apos;s list of runners
      </a>
      {data.sizesAsOf ? `, read on ${data.sizesAsOf}` : ''}. For a runner of your own only what the job needs
      is shown.
    </p>
  ) : null

/** The processor and the memory each job used, the runner it has, the smallest one that fits and what moving would do to its time and its price. */
export const RunnersView = ({ route }: { route: TuningRoute }) => {
  const { data, isLoading, isError, error, refetch, arg } = useRunnerSizes(route.only, route.workflow)
  const first = useFirstLoad(isLoading, data !== undefined)
  const [asked, setAsked] = useState<RunnerFilter>()
  const all = useMemo(
    () => (data?.jobs ?? []).filter(inScope({ repo: route.only, workflow: route.workflow })),
    [data, route.only, route.workflow],
  )
  const filter = asked ?? (pickJobs(all, 'sampled').length > 0 ? 'sampled' : 'all')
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
      info="Which runner fits each job, judged by the processor and the memory it used. The runner that fits keeps a quarter of the memory free and makes the job at most a tenth slower. A larger one is advised only when the processor was full for half of the time or more."
      data={all}
      actions={
        <>
          <Segmented
            label="Jobs"
            value={filter}
            options={runnerFilters.map((f) => ({
              value: f,
              label: all.length > 0 ? `${names[f]} ${count(pickJobs(all, f).length)}` : names[f],
            }))}
            onChange={setAsked}
          />
          <CsvLink to={runnersCsv(arg)} part={Boolean(route.only ?? route.workflow)} />
        </>
      }
    >
      {isError && !data ? (
        <ErrorState error={error} repo={route.only} onRetry={() => void refetch()} />
      ) : first || !data ? (
        <Skeleton lines={8} />
      ) : (
        <div className="pf-slot">
          {none ? (
            <GuidedEmpty
              title="No job was measured yet"
              why="Which runner fits is judged by the processor and the memory a job uses. Add the sampler to a workflow and its jobs get an answer after three runs."
              action={docsAction('guide/04-sampler-action.md', 'Add the sampler')}
            />
          ) : null}
          {rows.length > 0 ? (
            <Table
              label="Runner sizes by job"
              className="tn-runners"
              density="tight"
              sticky={!none}
              stack="lines"
            >
              <thead>
                <tr>
                  <th scope="col">Job</th>
                  <Th tip="The runner of the job and, after the arrow, the one that fits it better.">
                    Runner
                  </Th>
                  <Th tip="How busy the processor was, all cores together, in all but the busiest 5% of the time.">
                    CPU
                  </Th>
                  <Th tip="The most memory in use at any moment.">Memory</Th>
                  <Th tip="Whether the runner is right for what the job used.">Fit</Th>
                  <Th num tip="The time of one machine today.">
                    Time
                  </Th>
                  <Th
                    num
                    tip="The time of one machine on the runner after the arrow. With more cores it is the best the job can do."
                  >
                    After
                  </Th>
                  <Th num tip="What the move does to the bill of 30 days, at the pace of the range.">
                    30 days
                  </Th>
                </tr>
              </thead>
              <tbody>
                {rows.map((j) => (
                  <SizedRow key={`${j.repo}/${j.workflow}/${j.job}/${j.runner}`} j={j} />
                ))}
              </tbody>
            </Table>
          ) : isWithoutFile(route.workflow) ? (
            <NoFile />
          ) : all.length === 0 ? (
            <NothingInRange {...nothing.all} />
          ) : none ? null : (
            <GuidedEmpty {...nothing[filter]} />
          )}
          {hidden > 0 ? (
            <p className="pf-note">
              The first {ROWS} of {plural(picked.length, 'job')}. The CSV holds every one.
            </p>
          ) : null}
          {unknown > 0 && !none ? (
            <p className="pf-note">
              {plural(unknown, 'job was', 'jobs were')} not measured: add{' '}
              <a
                className="goes"
                href="https://github.com/versatile-sh/mitoshi/blob/main/docs/guide/04-sampler-action.md"
                target="_blank"
                rel="noreferrer noopener"
              >
                the sampler
              </a>{' '}
              to {unknown === 1 ? 'its workflow' : 'their workflows'} to know what fits.
            </p>
          ) : null}
          {all.length > 0 ? <Sizes data={data} /> : null}
          <Evidence lines={[sampledLine(data.coverage), readsLine(data.reads)]} />
        </div>
      )}
    </Cell>
  )
}
