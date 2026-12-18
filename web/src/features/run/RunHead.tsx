import { shortSha } from '../../lib/format'
import type { RunView } from '../../model/types'
import { Chip, LinkButton, Meter, StatusIcon, statusLook } from '../../ui'
import { OpenCanvas } from '../canvas/OpenCanvas'
import { CopyForAI } from './CopyForAI'
import { DataSources } from './DataSources'
import { overallPct } from './derive'

export const RunHead = ({ view }: { view: RunView }) => {
  const { run, analysis } = view
  const running = run.status !== 'completed'
  const look = statusLook(run.status, run.conclusion)
  const pct = overallPct(view)

  return (
    <section className="run-head" aria-label="Run summary">
      <div className="run-id">
        <StatusIcon status={run.status} conclusion={run.conclusion} size={20} />
        <div className="run-id-text">
          <h1 className="run-h1">{run.title || run.workflow}</h1>
          <p className="run-sub">
            <span>{run.workflow}</span>
            {run.branch ? <Chip icon="branch">{run.branch}</Chip> : null}
            {run.sha ? <Chip icon="commit">{shortSha(run.sha)}</Chip> : null}
            {run.event ? <span>{run.event}</span> : null}
            <span className="mono">attempt {run.attempt}</span>
            <span className={`state tone-${look.tone}`}>{look.label}</span>
            <DataSources view={view} />
          </p>
        </div>
        <div className="run-actions">
          <OpenCanvas run={run} name={run.title || run.workflow} />
          <CopyForAI analysis={analysis} />
          {run.url ? (
            <LinkButton href={run.url} icon="external" external>
              GitHub
            </LinkButton>
          ) : null}
        </div>
      </div>
      {running ? (
        <div className="run-progress">
          <Meter value={pct} label={`Run ${Math.round(pct)}% done`} tone="accent" />
          <span className="mono">{Math.round(pct)}%</span>
        </div>
      ) : null}
    </section>
  )
}
