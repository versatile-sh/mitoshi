import { runHref } from '../../app/route'
import { duration, plural } from '../../lib/format'
import type { RunView } from '../../model/types'
import { Cell, ClipLink, Empty, StatusIcon, Tooltip } from '../../ui'
import { inRun } from '../context/target'
import { BarAxis, share, ticksOf } from './bars'
import { chainOf, longestLinks, type Chain, type Link } from './chain'
import { didRun, jobs, keptJobs } from './derive'
import { Moving } from './Moving'
import { NotAgain } from './RanBefore'
import type { RunRoute } from './tabs'
import { isSlower, usualOf } from './usual'
import './longestPath.css'

const Track = ({ link: { waitFrom, runFrom, runTo }, span }: { link: Link; span: number }) => (
  <span className="path-track bar-track" aria-hidden>
    {runFrom - waitFrom >= 1 ? (
      <span
        className="bar bar-wait"
        style={{ insetInlineEnd: share(span - runFrom, span), inlineSize: share(runFrom - waitFrom, span) }}
      />
    ) : null}
    <span
      className="bar bar-work"
      style={{ insetInlineStart: share(runFrom, span), inlineSize: share(runTo - runFrom, span) }}
    />
  </span>
)

const Row = ({ link, span, route }: { link: Link; span: number; route: RunRoute }) => {
  const { job, waitFrom, runFrom, runTo, step } = link
  const usual = usualOf(job.trend)
  return (
    <li className="path-row" data-context={inRun({ job: job.id })}>
      <span className="path-job">
        <StatusIcon status={job.status} conclusion={job.conclusion} size={14} />
        <ClipLink className="goes row-link" to={runHref(route, { tab: 'jobs', job: job.id })} tip={job.name}>
          {job.name}
        </ClipLink>
      </span>
      {step ? (
        <span className="path-step">
          <Tooltip title={step.name} whenCut align="start">
            {(bind) => (
              <span {...bind} className="clip">
                {step.now ? `Now: ${step.name}` : step.name}
              </span>
            )}
          </Tooltip>
          <span className="mono">{duration(step.seconds)}</span>
        </span>
      ) : null}
      <Track link={link} span={span} />
      <span className="path-waited mono">
        <span className="visually-hidden">Waited </span>
        {duration(runFrom - waitFrom)}
      </span>
      <span className={isSlower(job.trend) ? 'path-ran is-slower' : 'path-ran'}>
        <span className="visually-hidden">Ran </span>
        <span className="mono">{job.started_at ? duration(runTo - runFrom) : '–'}</span>
        {usual ? <span className="path-usual">{usual}</span> : null}
      </span>
    </li>
  )
}

const summed = ({ work_s, wait_s }: Chain): string =>
  [`${duration(work_s)} of work`, wait_s >= 1 ? `${duration(wait_s)} of waiting` : '']
    .filter(Boolean)
    .join(', ')

const INFO =
  'These jobs ran one after the other until the run ended, so they decided how long it took. Make one of them or its wait shorter, and the run ends sooner.'

const restOf = (view: RunView, chain: Chain, left: number): string => {
  const onPath = new Set(chain.links.map((l) => l.job.id))
  const others = jobs(view).filter((j) => !onPath.has(j.id))
  const beside = others.filter(didRun).length
  const never = others.length - beside
  const over = view.run.status === 'completed'
  return [
    left > 0 ? `${plural(left, 'shorter job')} not shown here.` : '',
    over && beside > 0
      ? `${plural(beside, 'other job')} ran beside these and did not make the run longer.`
      : '',
    over && never > 0 ? `${plural(never, 'job')} did not run.` : '',
  ]
    .filter(Boolean)
    .join(' ')
}

export type LongestPathProps = { view: RunView; route: RunRoute; rows: number }

/** What set how long a run took: the jobs of its longest path one after the other on its time axis, each with the wait before it and what it took before. Of more than `rows` jobs only the longest are shown; a last line counts the jobs that are not here, also those that were not run again. */
export const LongestPath = ({ view, route, rows }: LongestPathProps) => (
  <Moving view={view}>
    {(d) => {
      const chain = chainOf(view, d)
      const shown = longestLinks(chain.links, rows)
      const rest = restOf(view, chain, chain.links.length - shown.length)
      const compared = shown.some((l) => usualOf(l.job.trend) !== null)
      const over = view.run.status === 'completed'
      return (
        <Cell
          id="longest-path"
          size={rows === Infinity ? 'fill' : 'grow'}
          title={over ? 'What took the time' : 'What takes the time'}
          meta={shown.length > 0 ? summed(chain) : undefined}
          info={INFO}
          menu={{ data: chain }}
        >
          {shown.length === 0 ? (
            <Empty title={over ? 'No job ran' : 'No job has started yet'} />
          ) : (
            <div className={compared ? 'path is-compared' : 'path'} style={ticksOf(chain.span)}>
              <div className="path-head" aria-hidden>
                <span>Job and its longest step</span>
                <BarAxis span={chain.span} />
                <span className="path-waited">
                  <span className="swatch bar-wait" />
                  Waited
                </span>
                <span className="path-ran">
                  <span className="swatch bar-work" />
                  Ran
                </span>
              </div>
              <ol className="path-list">
                {shown.map((l) => (
                  <Row key={l.job.id} link={l} span={chain.span} route={route} />
                ))}
              </ol>
              {rest || keptJobs(view).length > 0 ? (
                <p className="list-rest">
                  {rest} <NotAgain view={view} route={route} />
                </p>
              ) : null}
            </div>
          )}
        </Cell>
      )
    }}
  </Moving>
)
