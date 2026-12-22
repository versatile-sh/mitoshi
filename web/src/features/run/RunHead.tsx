import { ExtensionLinks } from '../extensions/ExtensionLinks'
import { runValues } from '../extensions/read'
import { baselineOf, type Attempt } from './attempts'
import { shortSha } from '../../lib/format'
import { branchWeb, commitWeb } from '../../lib/githubWeb'
import { useMedia } from '../../lib/media'
import { runName, runWorkflowLine } from '../../lib/runName'
import type { RunView } from '../../model/types'
import { Button, Chip, InTopBar, Meter, Picker, statusLook } from '../../ui'
import { attemptOptions, AttemptPickerView } from './AttemptPicker'
import { RunActions } from '../actions/RunActions'
import { FollowButton } from '../follow/FollowButton'
import { CopyForAI } from './CopyForAI'
import { overallPct } from './derive'

type RunHeadProps = {
  view: RunView
  attempts: Attempt[]
  baseline: number | undefined
  onCompare: (a: number, b: number) => void
  onAttempt: (attempt: number, latest: number) => void
}

const Attempts = ({ view, attempts, baseline, onCompare, onAttempt }: RunHeadProps) => {
  const { attempt } = view.run
  const latest = attempts[0]?.attempt ?? attempt
  const previous = baselineOf(attempts, attempt)
  if (attempts.length < 2 || !previous) return null
  if (!baseline)
    return (
      <span className="attempt-trigger">
        <AttemptPickerView attempts={attempts} shown={attempt} onPick={onAttempt} />
        <Button variant="ghost" onClick={() => onCompare(previous, attempt)}>
          Compare
        </Button>
      </span>
    )
  return (
    <span className="attempt-trigger">
      <Picker
        label="Baseline attempt"
        trigger={`From #${baseline}`}
        options={attemptOptions(attempts, latest)}
        value={String(baseline)}
        onSelect={(v) => onCompare(Number(v), Number(v) === attempt ? baseline : attempt)}
      />
      <Picker
        label="Target attempt"
        trigger={`To #${attempt}`}
        options={attemptOptions(attempts, latest)}
        value={String(attempt)}
        onSelect={(v) => onCompare(Number(v) === baseline ? attempt : baseline, Number(v))}
      />
    </span>
  )
}

const OUT = { className: 'goes', target: '_blank', rel: 'noreferrer' } as const

/** What a run is and what can be done with it: beside its name in the top bar when the window is wide, in a row of its own under it otherwise. */
export const RunHead = (props: RunHeadProps) => {
  const { run, analysis } = props.view
  const wide = useMedia('(min-width: 112rem)')
  const running = run.status !== 'completed'
  const look = statusLook(run.status, run.conclusion)
  const pct = Math.round(overallPct(props.view))
  const line = runWorkflowLine(run)
  const bar = (
    <div className="run-bar">
      <div className="run-facts">
        <span className={`state tone-${look.tone}`}>
          {look.label}
          {run.status === 'in_progress' ? <span className="mono"> {pct}%</span> : null}
        </span>
        {line && run.url ? (
          <a {...OUT} className="run-fact goes" href={run.url} title={`${line}: open on GitHub`}>
            {line}
          </a>
        ) : line ? (
          <span className="run-fact" title={line}>
            {line}
          </span>
        ) : null}
        {run.branch ? (
          <a
            {...OUT}
            className="run-branch goes"
            href={branchWeb(run, run.branch)}
            title="Open the branch on GitHub"
          >
            <Chip icon="branch">{run.branch}</Chip>
          </a>
        ) : null}
        {run.sha ? (
          <a {...OUT} href={commitWeb(run, run.sha)} title="Open the commit on GitHub">
            <Chip icon="commit">{shortSha(run.sha)}</Chip>
          </a>
        ) : null}
        {run.actor ? (
          <span className="run-fact" title={run.actor}>
            {run.actor}
          </span>
        ) : null}
        <Attempts {...props} />
      </div>
      <div className="run-actions">
        <FollowButton view={props.view} />
        <RunActions run={run} />
        <ExtensionLinks on="run" values={runValues(run)} />
        <CopyForAI analysis={analysis} />
      </div>
    </div>
  )
  return (
    <section className="run-head" aria-label="Run summary">
      <h1 className="run-h1">{runName(run)}</h1>
      {wide ? <InTopBar>{bar}</InTopBar> : bar}
      {running ? (
        <div className="run-progress">
          <Meter value={pct} label={`Run ${pct}% done`} tone="accent" />
        </div>
      ) : null}
    </section>
  )
}
