import { useId, useState, type ReactNode } from 'react'
import { Button, Icon, Meter } from '../../ui'
import { AiSetup } from './AiSetup'
import { StepBody } from './StepBodies'
import { firstOpen, progressOf, type StepId } from './steps'
import type { Setup } from './useSetup'
import './onboarding.css'

type Picked = StepId | 'done' | 'none' | null

const Marker = ({ done, n }: { done: boolean; n: number }) => (
  <span className="su-mark" aria-hidden>
    {done ? <Icon name="check" size={14} /> : n}
  </span>
)

type RowProps = {
  n: number
  title: string
  detail: string
  done: boolean
  open: boolean
  onToggle: () => void
  children: ReactNode
}

const StepRow = ({ n, title, detail, done, open, onToggle, children }: RowProps) => {
  const bodyId = useId()
  return (
    <li className={['su-step', done ? 'is-done' : '', open ? 'is-open' : ''].filter(Boolean).join(' ')}>
      <button
        type="button"
        className="su-head"
        aria-expanded={open}
        aria-controls={bodyId}
        onClick={onToggle}
      >
        <Marker done={done} n={n} />
        <span className="su-title">
          {title}
          {done ? <span className="visually-hidden"> (done)</span> : null}
        </span>
        <span className="su-detail">{detail}</span>
        <Icon name={open ? 'chevron-down' : 'chevron-right'} />
      </button>
      <div id={bodyId} className="su-body" hidden={!open}>
        {children}
      </div>
    </li>
  )
}

/** The steps from a first start to the reader's own runs, one open at a time, each checked against the API. */
export const SetupSteps = ({ setup, onFinish }: { setup: Setup; onFinish: () => void }) => {
  const { facts, steps, settled, recheck } = setup
  const [picked, setPicked] = useState<Picked>(null)
  const [first, setFirst] = useState<Picked>(null)
  const { done, total } = progressOf(steps)
  const next = firstOpen(steps)
  if (settled && first === null) setFirst(next ?? 'done')
  const open: Picked = picked ?? first ?? 'none'
  const toggle = (id: Exclude<Picked, null>) => setPicked(open === id ? 'none' : id)
  return (
    <div className="su">
      <AiSetup />
      <Meter value={(100 * done) / total} label={`Setup progress, ${done} of ${total} steps`} tone="ok" />
      <ol className="su-steps">
        {steps.map((s, i) => (
          <StepRow
            key={s.id}
            n={i + 1}
            title={s.title}
            detail={s.detail}
            done={s.done}
            open={open === s.id}
            onToggle={() => toggle(s.id)}
          >
            <StepBody id={s.id} facts={facts} recheck={recheck} />
          </StepRow>
        ))}
        <StepRow
          n={total + 1}
          title="Done"
          detail={
            next
              ? `${total - done} step${total - done === 1 ? '' : 's'} left, all optional`
              : 'Everything is set'
          }
          done={next === null}
          open={open === 'done'}
          onToggle={() => toggle('done')}
        >
          <p className="su-text">
            {next
              ? 'You can start with what you have. The steps you skipped stay in Help, under Setup guide.'
              : 'Mitoshi is connected to your repositories and your AI.'}
          </p>
          <div>
            <Button variant="primary" icon="check" onClick={onFinish}>
              Finish
            </Button>
          </div>
        </StepRow>
      </ol>
    </div>
  )
}
