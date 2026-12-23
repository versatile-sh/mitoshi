import { useTrendsQuery } from '../../api/api'
import { bytes, duration, pct, plural, signedPct, usd } from '../../lib/format'
import type { RunView } from '../../model/types'
import { Stat, StatGrid, type StatTone } from '../../ui'
import { Moving } from './Moving'
import { NotMeasured } from './NotMeasured'
import { didRun, jobs, longestQueue, resources, totalQueue, wallOf } from './derive'

/** Sampler installation guide for resource telemetry. */
export const SAMPLER_DOCS = 'https://github.com/versatile-sh/mitoshi/blob/main/action/README.md'

const HISTORY_RUNS = 20

const SAMPLED = ['CPU', 'memory', 'disk', 'pressure']

const level = (v: number, ok: number, warn: number): StatTone =>
  v < ok ? 'ok' : v < warn ? 'warn' : 'danger'

const wallTone = (view: RunView): StatTone => {
  const t = view.trend
  if (!t || t.verdict === 'unknown' || t.verdict === 'same') return 'neutral'
  if (t.verdict === 'better') return 'ok'
  return t.delta_pct >= 25 ? 'danger' : 'warn'
}

type StillMoving = { view: RunView; drift: number }

const WallTime = ({ view, drift, past }: StillMoving & { past: number[] }) => {
  const wall = wallOf(view, drift)
  const series = [...past, wall]
  const trend = view.trend && view.trend.n > 0 ? view.trend : null
  return (
    <Stat
      id="stat-wall"
      title="Wall time"
      info="How long someone waits for this run: from the first job being queued to the last job ending."
      value={duration(wall)}
      tone={wallTone(view)}
      sub={
        trend
          ? `median of ${plural(trend.n, 'earlier run')}: ${duration(trend.p50_s)}`
          : view.run.status === 'completed'
            ? 'no earlier green run on this branch'
            : 'so far'
      }
      {...(trend && (trend.verdict === 'better' || trend.verdict === 'worse')
        ? {
            delta: {
              text: signedPct(trend.delta_pct),
              tone: trend.verdict === 'better' ? 'ok' : 'warn',
              dir: trend.delta_s > 0 ? 'up' : 'down',
            },
          }
        : {})}
      spark={{
        values: past.length > 1 ? series : [],
        mark: series.length - 1,
        label: `Wall time of ${past.length} earlier runs of this workflow and of this run`,
      }}
      menu={{ data: { wall_s: wall, trend: view.trend ?? null, recent_s: series } }}
    />
  )
}

const QueueTime = ({ view, drift }: StillMoving) => {
  const waited = totalQueue(view, drift)
  const longest = longestQueue(view, drift)
  return (
    <Stat
      id="stat-queue"
      title="Queue"
      info="Time jobs waited for a runner, added up over all jobs. A long queue means too few runners, not slow code."
      value={duration(waited)}
      tone={level(longest, 30, 120)}
      sub={longest > 0 ? `longest wait ${duration(longest)}` : 'no job waited'}
      menu={{ data: { queue_s: waited, longest_wait_s: longest } }}
    />
  )
}

/** Timing, cost and resource measurements with earlier-run comparison context. While a run goes on only the time and the queue are drawn again. */
export const RunStats = ({ view }: { view: RunView }) => {
  const { run, analysis } = view
  const t = analysis.totals
  const over = run.status === 'completed'
  const { currentData: history } = useTrendsQuery({ repo: run.repo, workflow: run.workflow })
  const past = (history ?? [])
    .toSorted((a, b) => a.created_at.localeCompare(b.created_at))
    .filter((p) => p.run_id !== run.id && Date.parse(p.created_at) < Date.parse(run.created_at))
    .slice(-HISTORY_RUNS)
    .map((p) => p.duration_s)
  const res = resources(view)
  const ran = jobs(view).filter(didRun).length
  const billed = Object.values(t.billed_min ?? {}).reduce((n, m) => n + m, 0)

  return (
    <>
      <StatGrid>
        <Moving view={view}>{(d) => <WallTime view={view} drift={d} past={past} />}</Moving>
        <Moving view={view}>{(d) => <QueueTime view={view} drift={d} />}</Moving>
        <Stat
          id="stat-runner"
          title="Runner time"
          info="Every job running time added up. It is what the runners spent, and what hosted minutes are billed on."
          value={duration(t.runner_s)}
          sub={`${plural(ran, 'job')} ${over ? 'ran' : 'so far'}`}
          menu={{ data: { runner_s: t.runner_s, jobs_ran: ran } }}
        />
        <Stat
          id="stat-cost"
          title="Billed"
          info="Hosted runner minutes at the GitHub list price, rounded up per job. Self-hosted runners cost nothing here."
          value={usd(t.cost_usd)}
          sub={billed > 0 ? `${billed} billed min` : 'no billed minutes'}
          menu={{ data: { cost_usd: t.cost_usd, billed_min: t.billed_min } }}
        />
      </StatGrid>
      {res ? (
        <StatGrid>
          <Stat
            id="stat-cpu"
            title="CPU avg / p95"
            info="CPU use of the runners, averaged over every sample. The p95 is the level the CPU stayed under 95% of the time; near 100% means the runner is the bottleneck."
            value={pct(res.cpuAvg)}
            tone={level(res.cpuP95, 70, 90)}
            sub={`p95 ${pct(res.cpuP95)}`}
            gauge={res.cpuP95}
            menu={{ data: { cpu_avg: res.cpuAvg, cpu_p95: res.cpuP95, samples: res.samples } }}
          />
          <Stat
            id="stat-memory"
            title="Memory peak"
            info="The most memory any job used, as measured on the runner."
            value={bytes(res.memPeak)}
            tone={level(res.memPeakPct, 70, 90)}
            sub={`${pct(res.memPeakPct)} of runner memory`}
            gauge={res.memPeakPct}
            menu={{ data: { mem_peak: res.memPeak, mem_peak_pct: res.memPeakPct } }}
          />
          <Stat
            id="stat-disk"
            title="Disk I/O wait"
            info="Share of time the CPU sat idle waiting for the disk. Above 20% a step is disk bound."
            value={pct(res.iowait, 1)}
            tone={level(res.iowait, 10, 20)}
            sub="Average over all samples"
            gauge={res.iowait}
            menu={{ data: { iowait_avg: res.iowait } }}
          />
          <Stat
            id="stat-pressure"
            title="Pressure"
            info="Share of time tasks waited for CPU, memory or disk (Linux pressure stall). Above 20% means the runner was contended."
            value={pct(res.psi)}
            tone={level(res.psi, 10, 20)}
            sub={`worst: ${res.psiOf === 'io' ? 'disk' : res.psiOf}`}
            gauge={res.psi}
            menu={{ data: { psi_max: res.psi, resource: res.psiOf } }}
          />
        </StatGrid>
      ) : (
        <NotMeasured repo={run.repo} what={SAMPLED} where={over ? 'this run' : 'this run so far'} />
      )}
    </>
  )
}
