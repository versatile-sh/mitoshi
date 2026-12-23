import { duration } from '../../lib/format'
import { StatusIcon, Tooltip } from '../../ui'
import { errorsLabel, linesLabel } from '../logs/derive'
import { Caret } from '../run/Caret'
import type { LogSection } from './types'

export type StepHeadProps = {
  section: LogSection
  place: string | undefined
  errors: number
  open: boolean
  onToggle: () => void
}

/** The head of one step in a log: it opens and closes its lines, and stays in view while they pass under it. */
export const StepHead = ({ section, place, errors, open, onToggle }: StepHeadProps) => {
  const { step, title } = section
  const full = step?.name.trim() ?? title
  return (
    <Tooltip title={full} align="start" disabled={full === title}>
      {(bind) => (
        <button
          {...bind}
          type="button"
          className="log-head"
          data-context={place}
          aria-expanded={open}
          onClick={onToggle}
        >
          <Caret open={open} />
          {step ? <StatusIcon status={step.status} conclusion={step.conclusion} size={14} /> : null}
          <span className="log-head-title">{title}</span>
          <span className="log-head-meta">
            {errors > 0 ? `${errorsLabel(errors)} · ` : ''}
            {linesLabel(section.to - section.from)}
          </span>
          <span className="log-head-dur mono">
            {step && step.status !== 'pending' ? duration(step.duration_s) : ''}
          </span>
        </button>
      )}
    </Tooltip>
  )
}
