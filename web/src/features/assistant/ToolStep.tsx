import { useId, useState } from 'react'
import { MOTION } from '../../lib/motion'
import { Collapse, Icon, StatusIcon, useLinger, type IconName } from '../../ui'
import type { ToolStep as Step } from './chat'
import { ToolOutcomeView } from './ToolOutcomeView'
import { stepLook, summarizeInput, toolLabel, type StepLook } from './steps'

const INPUT_LIMIT = 2000

const inputText = (input: unknown): string => {
  if (input === undefined) return ''
  try {
    return (JSON.stringify(input, null, 2) ?? '').slice(0, INPUT_LIMIT)
  } catch {
    return ''
  }
}

const lookIcon: Record<Exclude<StepLook, 'running'>, IconName> = {
  done: 'check',
  failed: 'alert',
  idle: 'slash',
}

const Mark = ({ look }: { look: StepLook }) =>
  look === 'running' ? (
    <StatusIcon status="in_progress" size={14} />
  ) : (
    <span className={`as-step-mark is-${look}`}>
      <Icon name={lookIcon[look]} size={14} />
    </span>
  )

/** One tool call as a compact line that opens to its input and its result. */
export const ToolStep = ({ step, live }: { step: Step; live: boolean }) => {
  const [open, setOpen] = useState(false)
  const mounted = useLinger(open, MOTION.settle)
  const body = useId()
  const look = stepLook(step.outcome, live)
  const summary = summarizeInput(step.input)
  const input = inputText(step.input)
  return (
    <div className="as-step" data-look={look}>
      <button
        type="button"
        className="as-step-head"
        aria-expanded={open}
        aria-controls={body}
        onClick={() => setOpen((v) => !v)}
      >
        <Mark look={look} />
        <span className="as-step-name">{toolLabel(step.tool)}</span>
        {summary === '' ? null : <span className="as-step-sum mono">{summary}</span>}
        <Icon name="chevron-down" size={14} className="as-step-chev" />
      </button>
      <Collapse open={open} id={body}>
        {mounted ? (
          <div className="as-step-body">
            <ToolOutcomeView tool={step.tool} outcome={step.outcome} live={live} />
            {input === '' ? null : (
              <details className="as-step-input">
                <summary>Input</summary>
                <pre className="mono">{input}</pre>
              </details>
            )}
          </div>
        ) : null}
      </Collapse>
    </div>
  )
}
