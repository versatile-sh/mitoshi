import { runHref } from '../../app/route'
import { duration, pct, plural, signedDuration } from '../../lib/format'
import type { Finding, RunView } from '../../model/types'
import { Badge, Cell, ClipLink, RouteLink, StatusIcon, Tip } from '../../ui'
import { inRun } from '../context/target'
import { BarAxis, share, ticksOf } from './bars'
import { didRun, isWaiting } from './derive'
import { longerThan, SHARD_TARGET } from './insight'
import { Moving } from './Moving'
import { splitsOf, splitWords, type Part, type Split } from './split'
import { runTabLabel, withFinding, type RunRoute } from './tabs'
import './shards.css'

const againstAverage = ({ job, seconds }: Part, average: number): string => {
  const off = Math.abs(seconds - average) < 1 ? 0 : seconds - average
  return didRun(job) && (job.status === 'completed' || off > 0) ? signedDuration(off) : ''
}

type RowProps = { part: Part; average: number; span: number; route: RunRoute }

const PartRow = ({ part, average, span, route }: RowProps) => {
  const { job, name, seconds, slow } = part
  return (
    <li className="part-row" data-context={inRun({ job: job.id })}>
      <span className="part-name">
        <StatusIcon status={job.status} conclusion={job.conclusion} size={14} />
        <ClipLink className="goes row-link" to={runHref(route, { tab: 'jobs', job: job.id })} tip={job.name}>
          {name}
        </ClipLink>
      </span>
      <span className="part-track bar-track" aria-hidden>
        {seconds > 0 ? (
          <span
            className={slow ? 'bar bar-slow' : 'bar bar-work'}
            style={{ inlineSize: share(seconds, span) }}
          />
        ) : null}
      </span>
      <span className="part-ran mono">
        {didRun(job) ? duration(seconds) : isWaiting(job) ? 'waiting' : 'never ran'}
      </span>
      <span className="part-off mono">{againstAverage(part, average)}</span>
    </li>
  )
}

const Verdict = ({ verdict, slowest, average }: Split) => {
  if (verdict === 'even') return <Badge tone="neutral">Even split</Badge>
  return verdict === 'uneven' && slowest ? (
    <Tip tip={`The slowest part ran ${longerThan((slowest.seconds / average - 1) * 100, 'the average one')}`}>
      <Badge tone="warn">Uneven split</Badge>
    </Tip>
  ) : null
}

type SplitProps = {
  split: Split
  first: boolean
  span: number
  route: RunRoute
  finding: Finding | undefined
}

const SplitJob = ({ split, first, span, route, finding }: SplitProps) => {
  const { name, parts, average } = split
  return (
    <section className="split" aria-label={name} style={{ ['--part-even' as string]: share(average, span) }}>
      <h3 className="split-name">
        {name}
        <Verdict {...split} />
      </h3>
      <p className="split-words">
        {splitWords(split, first)}{' '}
        {finding ? (
          <RouteLink className="goes" to={runHref(route, withFinding(route, finding.id))}>
            How to split it evenly
          </RouteLink>
        ) : null}
      </p>
      <div className="part-row split-average" aria-hidden>
        <span className="part-track">
          <span className="mono">average {duration(average)}</span>
        </span>
      </div>
      <ul className="part-list">
        {parts.map((p) => (
          <PartRow key={p.job.id} part={p} average={average} span={span} route={route} />
        ))}
      </ul>
    </section>
  )
}

const metaOf = (splits: readonly Split[]): string => {
  const jobs = plural(splits.length, 'job')
  const uneven = splits.filter((s) => s.verdict === 'uneven').length
  if (uneven > 0) return `${jobs} · ${splits.length > 1 ? `${uneven} ` : ''}split unevenly`
  if (splits.some((s) => s.verdict === null)) return jobs
  return `${jobs} · ${splits.length > 1 ? 'all ' : ''}split well`
}

const INFO = `A job can be split into parts that run side by side, each on a machine of its own (shards). The job is over when its slowest part is, so it ends soonest when all parts run equally long. The dashed line is their average: the time each part would take if the work were split evenly. An amber bar ran more than ${pct((SHARD_TARGET - 1) * 100)} longer than that.`

/** Whether the split jobs of a run are split evenly: their parts on one time axis with the average of each job, the one that loses most first. */
export const Shards = ({ view, route }: { view: RunView; route: RunRoute }) => (
  <Moving view={view}>
    {(d) => {
      const splits = splitsOf(view, d)
      const span = Math.max(0, ...splits.map((s) => s.slowest?.seconds ?? 0))
      const findings = (view.analysis.findings ?? []).filter((f) => f.detector === 'PAR001')
      return (
        <Cell
          id="shards"
          size="fill"
          title={runTabLabel.shards}
          meta={metaOf(splits)}
          info={INFO}
          menu={{ data: view.shards ?? [] }}
        >
          <div className="splits" style={ticksOf(span)}>
            <div className="part-row splits-head" aria-hidden>
              <span>Part</span>
              <BarAxis span={span} />
              <span className="part-ran">Duration</span>
              <span className="part-off">Against average</span>
            </div>
            {splits.map((s, i) => (
              <SplitJob
                key={s.name}
                split={s}
                first={i === 0}
                span={span}
                route={route}
                finding={findings.find((f) => f.target === s.name)}
              />
            ))}
          </div>
        </Cell>
      )
    }}
  </Moving>
)
