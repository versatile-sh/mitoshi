import { useId, useState } from 'react'
import { MOTION } from '../../lib/motion'
import { Collapse, Icon, StatusIcon, useLinger, type IconName } from '../../ui'
import type { ToolStep as Step } from './chat'
import type { ChatContext } from './protocol'
import { askedWith, stepLook, summarizeInput, toolLabel, type StepLook } from './steps'
import { ToolOutcomeView } from './ToolOutcomeView'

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

/** One thing the answer read, as a line that opens to what it found and what was asked. */
export const ToolStep = ({ step, about, live }: { step: Step; about: ChatContext | null; live: boolean }) => {
  const [open, setOpen] = useState(false)
  const mounted = useLinger(open, MOTION.settle)
  const body = useId()
  const look = stepLook(step.outcome, live)
  const summary = summarizeInput(step.input, about)
  const asked = askedWith(step.input)
  return (
    <li className="as-step" data-look={look}>
      <button
        type="button"
        className="as-step-head"
        aria-expanded={open}
        aria-controls={body}
        onClick={() => setOpen((v) => !v)}
      >
        <Mark look={look} />
        <span className="as-step-name">{toolLabel(step.tool)}</span>
        <span className="as-step-sum">{summary}</span>
        <Icon name="chevron-down" size={14} className="as-step-chev" />
      </button>
      <Collapse open={open} id={body}>
        {mounted ? (
          <div className="as-step-body">
            <ToolOutcomeView tool={step.tool} outcome={step.outcome} live={live} />
            {asked === '' ? null : (
              <p className="as-step-asked">
                Asked with <span className="mono">{asked}</span>
              </p>
            )}
          </div>
        ) : null}
      </Collapse>
    </li>
  )
}
