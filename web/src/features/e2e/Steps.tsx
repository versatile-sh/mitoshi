import { Icon, Note, Tooltip } from '../../ui'
import { ms } from './derive'
import { cutText } from './evidence'
import type { E2EAttempt, E2EStep } from './types'

const StepRow = ({ step: s, longest }: { step: E2EStep; longest: number }) => (
  <li
    className={`e2e-step${s.failed ? ' is-failed' : ''}`}
    style={{ ['--depth' as string]: Math.min(6, s.depth) }}
  >
    <span className="e2e-step-name">
      {s.failed ? (
        <span className="status-icon tone-danger" role="img" aria-label="Failed">
          <Icon name="x" size={14} />
        </span>
      ) : (
        <span className="e2e-step-dot" aria-hidden />
      )}
      <Tooltip title={<span className="e2e-tip-text">{s.error ? `${s.title}. ${s.error}` : s.title}</span>}>
        {(bind) => (
          <span className="clip" tabIndex={0} {...bind}>
            {s.title}
          </span>
        )}
      </Tooltip>
    </span>
    <span className="e2e-step-bar" aria-hidden>
      <span style={{ inlineSize: `${(100 * s.duration_ms) / longest}%` }} />
    </span>
    <span className="mono e2e-step-time">{ms(s.duration_ms)}</span>
    <span className="mono muted e2e-step-at">{s.offset_ms === null ? '' : `at ${ms(s.offset_ms)}`}</span>
  </li>
)

/** The steps of an attempt in order, with the share of the time each one took. */
export const Steps = ({ attempt }: { attempt: E2EAttempt }) => {
  const longest = Math.max(1, ...attempt.steps.map((s) => s.duration_ms))
  return (
    <>
      <ol className="e2e-steps">
        {attempt.steps.map((s, i) => (
          <StepRow key={i} step={s} longest={longest} />
        ))}
      </ol>
      {attempt.steps_cut > 0 ? <Note icon="info">{cutText(attempt.steps_cut)}</Note> : null}
    </>
  )
}
