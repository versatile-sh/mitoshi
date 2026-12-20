import { useId, useState, type ReactNode } from 'react'
import { panelParam } from '../../lib/panelLink'
import { go } from '../../app/navigate'
import { Button, Cell, Icon, Meter } from '../../ui'
import { AiSetup } from './AiSetup'
import { StepBody } from './StepBodies'
import { dismissSetup } from './setupState'
import { firstOpen, progressOf, type StepId } from './steps'
import { useSetup } from './useSetup'
import './onboarding.css'

type Picked = StepId | 'done' | 'none' | null

const finish = (): void => {
  dismissSetup()
  go('#/')
  document.getElementById('content')?.focus()
}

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

export const SetupGuideBody = () => {
  const { facts, steps, settled, recheck } = useSetup()
  const [expanded, setExpanded] = useState<boolean | null>(null)
  const [picked, setPicked] = useState<Picked>(null)
  const [first, setFirst] = useState<Picked>(null)
  const { done, total } = progressOf(steps)
  const next = firstOpen(steps)
  if (settled && first === null) setFirst(next ?? 'done')
  const open: Picked = picked ?? first ?? 'none'
  const toggle = (id: Exclude<Picked, null>) => setPicked(open === id ? 'none' : id)
  const linked = panelParam() === 'setup-guide'
  const show = linked || (expanded ?? !facts.followed.length)
  const toggleGuide = () => {
    setExpanded(!show)
    if (linked) go('#/')
    requestAnimationFrame(() => document.getElementById('setup-toggle')?.focus())
  }
  const dismiss = (
    <Button
      variant="ghost"
      icon="x"
      aria-label="Dismiss the setup guide. Reopen it from Help."
      onClick={dismissSetup}
    />
  )
  if (!show)
    return (
      <div className="su-compact" id="setup-guide">
        <Button
          variant="ghost"
          icon="chevron-right"
          id="setup-toggle"
          aria-expanded={false}
          onClick={toggleGuide}
        >
          Set up Mitoshi
        </Button>
        <span className="mono">
          {done} of {total} done
        </span>
        <Meter value={(100 * done) / total} label="Setup progress" tone="ok" />
        {dismiss}
      </div>
    )
  return (
    <Cell
      id="setup-guide"
      title="Set up Mitoshi"
      meta={`${done} of ${total} done`}
      info="Five short steps from a first start to your own runs, with your AI attached. Each step checks itself against the API. Reopen this guide any time from Help."
      actions={
        <>
          <Button variant="ghost" icon="chevron-down" id="setup-toggle" onClick={toggleGuide}>
            Collapse
          </Button>
          {dismiss}
        </>
      }
    >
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
              <Button variant="primary" icon="arrow-right" onClick={finish}>
                Open the fleet overview
              </Button>
            </div>
          </StepRow>
        </ol>
      </div>
    </Cell>
  )
}
