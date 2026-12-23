import { ExtensionItems, ExtensionLinks } from '../extensions/ExtensionLinks'
import { runValues } from '../extensions/read'
import { baselineOf, type Attempt } from './attempts'
import { shortSha } from '../../lib/format'
import { branchWeb, commitWeb } from '../../lib/githubWeb'
import { useMedia } from '../../lib/media'
import { runName, runWorkflowLine } from '../../lib/runName'
import type { RunView } from '../../model/types'
import { Button, Chip, HeadBar, Picker } from '../../ui'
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

const PHONE = '(max-width: 40rem)'

const OUT = { className: 'goes', target: '_blank', rel: 'noreferrer' } as const

/** Where a run comes from and what can be done with it, beside its name; the sign before the name is its state, and the line under the head how far it is. */
export const RunHead = (props: RunHeadProps) => {
  const { run, analysis } = props.view
  const isNewest = (props.attempts[0]?.attempt ?? run.attempt) <= run.attempt
  const pct = Math.round(overallPct(props.view))
  const line = runWorkflowLine(run)
  const added = { on: 'run', values: runValues(run) } as const
  const phone = useMedia(PHONE)
  return (
    <HeadBar
      title={runName(run)}
      {...(run.status === 'completed' ? {} : { progress: { value: pct, label: `Run ${pct}% done` } })}
      facts={
        <>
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
        </>
      }
      actions={
        <>
          <FollowButton view={props.view} />
          <RunActions
            run={run}
            view={isNewest ? props.view : undefined}
            more={phone ? (close) => <ExtensionItems {...added} onSelect={close} /> : undefined}
          />
          {phone ? null : <ExtensionLinks {...added} />}
          <CopyForAI analysis={analysis} />
        </>
      }
    />
  )
}
