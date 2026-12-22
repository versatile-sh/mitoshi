import { ExtensionLinks } from '../extensions/ExtensionLinks'
import { runValues } from '../extensions/read'
import { baselineOf, type Attempt } from './attempts'
import { shortSha } from '../../lib/format'
import { runName, runWorkflowLine } from '../../lib/runName'
import type { RunView } from '../../model/types'
import { Button, Picker, Chip, LinkButton, Meter, StatusIcon, statusLook, Tooltip } from '../../ui'
import { attemptOptions, AttemptPickerView } from './AttemptPicker'
import { RunActions } from '../actions/RunActions'
import { CopyForAI } from './CopyForAI'
import { overallPct } from './derive'

const LONG_TITLE = 110

type RunHeadProps = {
  view: RunView
  attempts: Attempt[]
  baseline: number | undefined
  onCompare: (a: number, b: number) => void
  onAttempt: (attempt: number, latest: number) => void
}

export const RunHead = ({ view, attempts, baseline, onCompare, onAttempt }: RunHeadProps) => {
  const { run, analysis } = view
  const latest = attempts[0]?.attempt ?? run.attempt
  const previous = baselineOf(attempts, run.attempt)
  const running = run.status !== 'completed'
  const look = statusLook(run.status, run.conclusion)
  const pct = overallPct(view)
  const title = runName(run)
  const workflowLine = runWorkflowLine(run)

  return (
    <section className="run-head" aria-label="Run summary">
      <div className="run-id">
        <div className="run-title">
          <StatusIcon status={run.status} conclusion={run.conclusion} />
          <div className="run-id-text">
            <Tooltip title={title} placement="below" align="start" disabled={title.length <= LONG_TITLE}>
              {(bind) => (
                <h1 {...bind} className="run-h1 clamp-2">
                  {title}
                </h1>
              )}
            </Tooltip>
            <p className="run-sub">
              {workflowLine ? <span>{workflowLine}</span> : null}
              {run.branch ? <Chip icon="branch">{run.branch}</Chip> : null}
              {run.sha ? <Chip icon="commit">{shortSha(run.sha)}</Chip> : null}
              {run.event ? <span>{run.event}</span> : null}
              {run.actor ? <span>{run.actor}</span> : null}
              {attempts.length > 1 && previous ? (
                <span className="attempt-trigger">
                  {baseline ? (
                    <>
                      <Picker
                        label="Baseline attempt"
                        trigger={`From #${baseline}`}
                        options={attemptOptions(attempts, latest)}
                        value={String(baseline)}
                        onSelect={(v) =>
                          onCompare(Number(v), Number(v) === run.attempt ? baseline : run.attempt)
                        }
                      />
                      <Picker
                        label="Target attempt"
                        trigger={`To #${run.attempt}`}
                        options={attemptOptions(attempts, latest)}
                        value={String(run.attempt)}
                        onSelect={(v) =>
                          onCompare(Number(v) === baseline ? run.attempt : baseline, Number(v))
                        }
                      />
                    </>
                  ) : (
                    <>
                      <AttemptPickerView attempts={attempts} shown={run.attempt} onPick={onAttempt} />
                      <Button variant="ghost" onClick={() => onCompare(previous, run.attempt)}>
                        Compare
                      </Button>
                    </>
                  )}
                </span>
              ) : (
                <span className="mono">attempt {run.attempt}</span>
              )}
              {run.status === 'in_progress' ? (
                <span className="live-pill">
                  <span className="live-dot" aria-hidden />
                  <span aria-hidden>running</span>
                  <span className="visually-hidden">{look.label}</span>
                </span>
              ) : (
                <span className={`state tone-${look.tone}`}>{look.label}</span>
              )}
            </p>
          </div>
        </div>
        <div className="run-actions">
          <RunActions run={run} />
          <ExtensionLinks on="run" values={runValues(run)} />
          {run.url ? (
            <LinkButton href={run.url} icon="external" external>
              Open on GitHub
            </LinkButton>
          ) : null}
          <CopyForAI analysis={analysis} />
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
