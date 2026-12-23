import { useState } from 'react'
import { asSentence, toProblem } from '../../lib/problem'
import { Button, Tip } from '../../ui'
import { useLocked } from './locked'
import { Setting } from './Setting'
import './askFirst.css'

type Step = 'rest' | 'asking' | 'doing' | 'kept' | 'done'

type Question = {
  /** The button that does it, and what it says meanwhile. */
  sure: string
  doing: string
  /** Does it and answers with what went wrong, or with nothing. */
  onDo: () => Promise<string>
}

export type AskFirstProps = Question & {
  /** The button at rest. */
  label: string
  /** The whole action for a screen reader, such as "Sign ana out". */
  name: string
}

export type AskRowProps = Question & {
  /** The name of the setting in an address and in the search. */
  id: string
  label: string
  help: string
  /** The button at rest. */
  act: string
  /** The whole action for a screen reader, when the name of the row does not say what it is done to. */
  name?: string
  /** True while there is nothing to do; `rest` says why. */
  off?: boolean
  /** What stands beside the button: what is true now, what is lost with it, and what was done. */
  rest?: string
  warns?: string
  done?: string
  /** True for a setting of this browser. */
  mine?: boolean
}

type Asked = {
  step: Step
  problem: string
  ask: () => void
  keep: () => void
  go: () => Promise<void>
}

const useQuestion = (onDo: Question['onDo']): Asked => {
  const [step, setStep] = useState<Step>('rest')
  const [problem, setProblem] = useState('')
  return {
    step,
    problem,
    ask: () => {
      setProblem('')
      setStep('asking')
    },
    keep: () => setStep('kept'),
    go: async () => {
      setStep('doing')
      const wrong = await onDo()
      setProblem(wrong)
      setStep(wrong === '' ? 'done' : 'kept')
    },
  }
}

const isAsking = ({ step }: Asked): boolean => step === 'asking' || step === 'doing'

const focusKeep = (acts: HTMLElement | null): void =>
  acts?.querySelector<HTMLElement>('button:last-child')?.focus({ preventScroll: true })

const focusAction = (acts: HTMLElement | null): void =>
  acts?.querySelector<HTMLElement>('button')?.focus({ preventScroll: true })

const focusPlace = (acts: HTMLElement | null): void => acts?.focus({ preventScroll: true })

/** Where the button stands. What was kept gives the focus back to it; what was done gives it to its place, because there may be nothing left to do and the button is off then. */
const atRest = ({ step }: Asked) => ({
  className: 'st-acts',
  tabIndex: -1,
  ...(step === 'kept' ? { ref: focusAction } : step === 'done' ? { ref: focusPlace } : {}),
})

/** What went wrong in the answer of a save, as a sentence; empty when it went well. */
export const problemIn = (answer: object, fallback: string): string => {
  if (!('error' in answer) || !answer.error) return ''
  const { detail, title } = toProblem(answer.error)
  return asSentence(detail || title || fallback)
}

type AnswersProps = { name: string; sure: string; doing: string; q: Asked }

const Answers = ({ name, sure, doing, q }: AnswersProps) => {
  const busy = q.step === 'doing'
  return (
    <span
      ref={focusKeep}
      className="st-acts is-asking"
      role="group"
      aria-label={name}
      onKeyDown={(e) => {
        if (e.key !== 'Escape' || busy) return
        e.stopPropagation()
        q.keep()
      }}
    >
      <Button disabled={busy} onClick={() => void q.go()}>
        {busy ? doing : sure}
      </Button>
      <Button variant="ghost" disabled={busy} onClick={q.keep}>
        Keep
      </Button>
    </span>
  )
}

/** The action of a row that cannot be taken back: the first click asks in the same place, and the second one does it. */
export const AskFirst = ({ label, name, sure, doing, onDo }: AskFirstProps) => {
  const q = useQuestion(onDo)
  const locked = useLocked()
  if (!locked && isAsking(q)) return <Answers name={name} sure={sure} doing={doing} q={q} />
  const button = (
    <Button variant="ghost" aria-label={name} disabled={locked !== ''} onClick={q.ask}>
      {label}
    </Button>
  )
  return (
    <>
      <span {...atRest(q)}>{locked ? <Tip tip={locked}>{button}</Tip> : button}</span>
      {q.problem ? (
        <span className="field-error st-problem" role="alert">
          {q.problem}
        </span>
      ) : null}
    </>
  )
}

/** A setting whose button cannot be taken back: it asks in the same place, and what stands beside it says first what is lost and then what was done. */
export const AskRow = ({
  id,
  label,
  help,
  act,
  name = label,
  sure,
  doing,
  off = false,
  rest = '',
  warns = rest,
  done = rest,
  mine = false,
  onDo,
}: AskRowProps) => {
  const q = useQuestion(onDo)
  const said = isAsking(q) ? warns : q.step === 'done' ? done : rest
  return (
    <Setting
      id={id}
      label={label}
      help={help}
      mine={mine}
      aside={
        q.problem ? (
          <span className="field-error" role="alert">
            {q.problem}
          </span>
        ) : said ? (
          <span role="status">{said}</span>
        ) : null
      }
    >
      {isAsking(q) ? (
        <Answers name={name} sure={sure} doing={doing} q={q} />
      ) : (
        <span {...atRest(q)}>
          <Button disabled={off} onClick={q.ask} {...(name === label ? {} : { 'aria-label': name })}>
            {act}
          </Button>
        </span>
      )}
    </Setting>
  )
}
