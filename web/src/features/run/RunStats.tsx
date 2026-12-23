import { bytes, duration, pct, plural, signedPct, usd } from '../../lib/format'
import type { RunView } from '../../model/types'
import { Stat, StatGrid, type StatTone } from '../../ui'
import { Moving } from './Moving'
import { NotMeasured } from './NotMeasured'
import { didRun, jobs, keptJobs, longestQueue, resources, totalQueue, wallOf } from './derive'
import { isSlower, usualOf } from './usual'

/** Sampler installation guide for resource telemetry. */
export const SAMPLER_DOCS = 'https://github.com/versatile-sh/mitoshi/blob/main/action/README.md'

const SAMPLED = ['CPU', 'memory', 'disk', 'pressure']

const LONG_WAIT_S = 60

const stoodFor = { cpu: 'the CPU', memory: 'memory', io: 'the disk' } as const

const above = (v: number, limit: number): StatTone => (v < limit ? 'neutral' : 'warn')

const atOnce = (view: RunView): string => {
  const wall = wallOf(view, 0)
  const { runner_s } = view.analysis.totals
  if (runner_s <= 0 || wall <= 0)
    return view.run.status === 'completed' ? 'no job ran' : 'no job has started yet'
  const jobsAtOnce = Math.round((runner_s / wall) * 10) / 10
  if (jobsAtOnce < 1) return 'less than one job at a time'
  return `${plural(jobsAtOnce, 'job')} at a time`
}

type StillMoving = { view: RunView; drift: number }

const DURATION =
  'How long somebody waited for this run: from its first job being queued to its last job ending.'

const comparedWith = (n: number): string =>
  n === 0
    ? 'There is no earlier run of its branch that passed, so there is nothing to compare it with.'
    : `It is compared with the ${n === 1 ? 'one earlier run' : `last ${n} runs`} of its branch that passed.`

const ONLY_SOME =
  'Only some of the jobs ran again in this attempt, so its duration is not compared with that of whole runs.'

const Took = ({ view, drift }: StillMoving) => {
  const wall = wallOf(view, drift)
  const { trend } = view
  const kept = keptJobs(view).length
  const ran = kept > 0 ? `${jobs(view).length} of ${view.jobs?.length ?? 0} jobs ran again` : ''
  const differs = trend?.verdict === 'better' || trend?.verdict === 'worse'
  return (
    <Stat
      id="stat-wall"
      title="Duration"
      info={`${DURATION} ${ran ? ONLY_SOME : comparedWith(trend?.n ?? 0)}`}
      value={duration(wall)}
      tone={isSlower(trend) ? 'warn' : 'neutral'}
      sub={
        ran ||
        (usualOf(trend) ?? (view.run.status === 'completed' ? 'no earlier run to compare with' : 'so far'))
      }
      {...(trend && differs
        ? {
            delta: {
              text: signedPct(trend.delta_pct),
              tone: isSlower(trend) ? 'warn' : 'neutral',
              dir: trend.delta_s > 0 ? 'up' : 'down',
            },
          }
        : {})}
      menu={{ data: { wall_s: wall, trend: trend ?? null } }}
    />
  )
}

const Waited = ({ view, drift }: StillMoving) => {
  const waited = totalQueue(view, drift)
  const longest = longestQueue(view, drift)
  return (
    <Stat
      id="stat-queue"
      title="Waiting time"
      info="How long the jobs waited for a free machine to run on, all jobs added up. A long wait means too few machines, not slow code. GitHub calls these machines runners."
      value={duration(waited)}
      tone={above(longest, LONG_WAIT_S)}
      sub={longest > 0 ? `longest wait ${duration(longest)}` : 'no job waited'}
      menu={{ data: { queue_s: waited, longest_wait_s: longest } }}
    />
  )
}

const billedAs = (view: RunView): string => {
  const { billed_min, earlier_usd } = view.analysis.totals
  const minutes = Object.values(billed_min ?? {}).reduce((n, m) => n + m, 0)
  const before = view.run.attempt === 2 ? 'attempt\u00a01' : 'earlier attempts'
  return [
    minutes > 0 ? plural(minutes, 'billed minute') : 'no billed minutes',
    earlier_usd ? `${before} cost ${usd(earlier_usd)}` : '',
  ]
    .filter(Boolean)
    .join(', ')
}

/** How long a run took, how long its jobs waited, what the machines worked and what that costs; then how busy the machines were, or one line when nobody measured it. While a run goes on only the time and the wait are drawn again. */
export const RunStats = ({ view }: { view: RunView }) => {
  const { run, analysis } = view
  const t = analysis.totals
  const over = run.status === 'completed'
  const res = resources(view)
  const ran = jobs(view).filter(didRun).length

  return (
    <>
      <StatGrid>
        <Moving view={view}>{(d) => <Took view={view} drift={d} />}</Moving>
        <Moving view={view}>{(d) => <Waited view={view} drift={d} />}</Moving>
        <Stat
          id="stat-runner"
          title="Machine time"
          info="How long every job ran, all jobs added up. Jobs that run side by side make it larger than the duration. This is what a bill counts."
          value={duration(t.runner_s)}
          sub={atOnce(view)}
          menu={{ data: { runner_s: t.runner_s, jobs_ran: ran } }}
        />
        <Stat
          id="stat-cost"
          title="Cost"
          info="An estimate at the list price of GitHub for the minutes of its machines, each job rounded up to a full minute. Machines of your own cost nothing here."
          value={usd(t.cost_usd)}
          sub={billedAs(view)}
          menu={{
            data: { cost_usd: t.cost_usd, billed_min: t.billed_min, earlier_usd: t.earlier_usd ?? null },
          }}
        />
      </StatGrid>
      {res ? (
        <StatGrid>
          <Stat
            id="stat-cpu"
            title="CPU"
            info="How busy the processors of the busiest machine were for 95% of the time, so one short peak does not count. Near 100% the machine is what holds the jobs up."
            value={pct(res.cpuP95)}
            tone={above(res.cpuP95, 90)}
            sub={`at its busiest, ${pct(res.cpuAvg)} on average`}
            gauge={res.cpuP95}
            menu={{ data: { cpu_avg: res.cpuAvg, cpu_p95: res.cpuP95, samples: res.samples } }}
          />
          <Stat
            id="stat-memory"
            title="Memory"
            info="The most memory that was in use on one machine. A job that needs more than its machine has is killed."
            value={bytes(res.memPeak)}
            tone={above(res.memPeakPct, 90)}
            sub={`at its fullest, ${pct(res.memPeakPct)} of the machine`}
            gauge={res.memPeakPct}
            menu={{ data: { mem_peak: res.memPeak, mem_peak_pct: res.memPeakPct } }}
          />
          <Stat
            id="stat-disk"
            title="Disk wait"
            info="How much of the time the processors did nothing but wait for the disk. Above 20% the disk is what holds a step up."
            value={pct(res.iowait, 1)}
            tone={above(res.iowait, 20)}
            sub="of the time, on average"
            gauge={res.iowait}
            menu={{ data: { iowait_avg: res.iowait } }}
          />
          <Stat
            id="stat-pressure"
            title="Pressure"
            info="How much of the time some work stood still because the CPU, the memory or the disk was busy, for the worst of the three. Above 20% the machine is too small for what runs on it."
            value={pct(res.psi)}
            tone={above(res.psi, 20)}
            sub={res.psi > 0 ? `of the time, work waited for ${stoodFor[res.psiOf]}` : 'no work had to wait'}
            gauge={res.psi}
            menu={{ data: { psi_max: res.psi, resource: res.psiOf } }}
          />
        </StatGrid>
      ) : over && ran === 0 ? null : (
        <NotMeasured repo={run.repo} what={SAMPLED} where={over ? 'this run' : 'this run so far'} />
      )}
    </>
  )
}
