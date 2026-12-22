import type { JobView } from '../../model/types'
import { Icon } from '../../ui'
import { inRun } from '../context/target'
import { jobNames, kindOfFailure, stepOf } from '../diagnosis/derive'
import type { Failure } from '../diagnosis/types'
import './findings.css'

export type FailureRowProps = {
  f: Failure
  jobs: readonly JobView[]
  open?: boolean
  onOpen: (f: Failure) => void
}

/** One failure in a list: what failed, then its kind, its job and its step. */
export const FailureRow = ({ f, jobs, open = false, onOpen }: FailureRowProps) => (
  <li
    data-context={inRun({ job: f.job_id, step: f.step_number, line: f.log_line })}
    data-context-text={f.message || f.title}
  >
    <button
      type="button"
      className={open ? 'finding-row has-mark is-selected' : 'finding-row has-mark'}
      aria-current={open ? 'true' : undefined}
      onClick={() => onOpen(f)}
    >
      <Icon
        name={f.kind === 'cancelled' ? 'slash' : 'x'}
        size={14}
        className={f.kind === 'cancelled' ? 'finding-mark' : 'finding-mark is-failed'}
      />
      <span className="finding-name">
        <span className="finding-title">{f.title}</span>
        <span className="finding-place">
          {[kindOfFailure(f), jobNames(f, jobs), stepOf(f, jobs)].filter(Boolean).join(' · ')}
        </span>
      </span>
      {f.flaky ? <span className="finding-flaky">flaky</span> : null}
    </button>
  </li>
)
