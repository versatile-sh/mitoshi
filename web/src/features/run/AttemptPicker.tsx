import { dateTime } from '../../lib/format'
import { Icon, Picker, StatusIcon, statusLook, type PickerOption } from '../../ui'
import { attemptTitle, attemptTrigger, type Attempt } from './attempts'

const detail = (a: Attempt): string =>
  [
    statusLook(a.status, a.conclusion).label,
    a.started_at || a.created_at ? dateTime(Date.parse(a.started_at || a.created_at)) : '',
    a.actor ? `by ${a.actor}` : '',
  ]
    .filter(Boolean)
    .join(' · ')

/** The picker options, newest first. */
export const attemptOptions = (attempts: Attempt[], latest: number): PickerOption[] =>
  attempts.map((a) => ({
    value: String(a.attempt),
    text: attemptTitle(a.attempt, latest),
    mark: <StatusIcon status={a.status} conclusion={a.conclusion} />,
    label: (
      <span className="attempt-opt">
        <span>{attemptTitle(a.attempt, latest)}</span>
        <span className="attempt-opt-detail">{detail(a)}</span>
      </span>
    ),
  }))

type PickerViewProps = { attempts: Attempt[]; shown: number; onPick: (attempt: number, latest: number) => void }

/** The attempts of a re-run run as a picker; a run with a single attempt has none. */
export const AttemptPickerView = ({ attempts, shown, onPick }: PickerViewProps) => {
  const latest = attempts[0]?.attempt ?? shown
  return (
    <Picker
      label="Run attempt"
      trigger={
        <span className="attempt-trigger mono">
          <Icon name="clock" size={12} />
          {attemptTrigger(shown, latest)}
        </span>
      }
      options={attemptOptions(attempts, latest)}
      value={String(shown)}
      onSelect={(v) => onPick(Number(v), latest)}
    />
  )
}
