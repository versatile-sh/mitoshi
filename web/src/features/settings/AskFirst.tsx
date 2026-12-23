import { useState } from 'react'
import { toProblem } from '../../lib/problem'
import { Button, Tip } from '../../ui'
import { useLocked } from './Sheet'

type Step = 'rest' | 'asking' | 'doing' | 'kept'

export type AskFirstProps = {
  /** The button at rest. */
  label: string
  /** The whole action for a screen reader, such as "Sign ana out". */
  name: string
  /** The button that does it, and what it says meanwhile. */
  sure: string
  doing: string
  /** Does it and answers with what went wrong, or with nothing. */
  onDo: () => Promise<string>
}

const focusOn =
  (button: string) =>
  (acts: HTMLElement | null): void =>
    acts?.querySelector<HTMLElement>(button)?.focus({ preventScroll: true })

const focusKeep = focusOn('button:last-child')
const focusAction = focusOn('button')

/** What went wrong in the answer of a save, in the words of the server; empty when it went well. */
export const problemIn = (answer: object, fallback: string): string => {
  if (!('error' in answer) || !answer.error) return ''
  const { detail, title } = toProblem(answer.error)
  return detail || title || fallback
}

/** The action of a row that cannot be taken back: the first click asks in the same place, and the second one does it. */
export const AskFirst = ({ label, name, sure, doing, onDo }: AskFirstProps) => {
  const [step, setStep] = useState<Step>('rest')
  const [problem, setProblem] = useState('')
  const locked = useLocked()
  const busy = step === 'doing'
  const run = async () => {
    setStep('doing')
    setProblem(await onDo())
    setStep('kept')
  }
  if (!locked && (busy || step === 'asking'))
    return (
      <span
        key="asking"
        ref={focusKeep}
        className="st-acts is-asking"
        role="group"
        aria-label={name}
        onKeyDown={(e) => {
          if (e.key !== 'Escape' || busy) return
          e.stopPropagation()
          setStep('kept')
        }}
      >
        <Button disabled={busy} onClick={() => void run()}>
          {busy ? doing : sure}
        </Button>
        <Button variant="ghost" disabled={busy} onClick={() => setStep('kept')}>
          Keep
        </Button>
      </span>
    )
  const button = (
    <Button
      variant="ghost"
      aria-label={name}
      disabled={locked !== ''}
      onClick={() => {
        setProblem('')
        setStep('asking')
      }}
    >
      {label}
    </Button>
  )
  return (
    <>
      <span key="rest" className="st-acts" {...(step === 'kept' ? { ref: focusAction } : {})}>
        {locked ? <Tip tip={locked}>{button}</Tip> : button}
      </span>
      {problem ? (
        <span className="field-error st-problem" role="alert">
          {problem}
        </span>
      ) : null}
    </>
  )
}
