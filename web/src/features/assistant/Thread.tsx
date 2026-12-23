import { useEffect, useRef } from 'react'
import { Button, Icon, LinkButton, Note, Tip } from '../../ui'
import { canRetry, type AssistantMessage, type Block, type Chat, type UserMessage } from './chat'
import { ChatText } from './ChatText'
import { retryQuestion } from './chatStore'
import { endNote, failureCopy } from './errors'
import type { ChatContext } from './protocol'
import { piecesOf } from './steps'
import { ToolStep } from './ToolStep'
import { answeredBy, tokensLine } from './usage'

const FOLLOW_SLACK = 48

const tailOf = (chat: Chat): string => {
  const last = chat.messages.at(-1)
  if (last?.role !== 'assistant') return `${chat.messages.length}`
  const weight = last.blocks.reduce(
    (n, b) => n + (b.kind === 'text' ? b.text.length : b.step.outcome === null ? 1 : 2),
    0,
  )
  return `${chat.messages.length}:${weight}:${last.state}`
}

const showsWork = (last: Block | undefined): boolean =>
  last !== undefined && (last.kind === 'text' || last.step.outcome === null)

const Question = ({ message }: { message: UserMessage }) => (
  <article className="as-msg as-user" aria-label="You">
    <p>{message.text}</p>
  </article>
)

const Credit = ({ message }: { message: AssistantMessage }) => {
  const { model, state, usage } = message
  const line = answeredBy(state === 'failed' ? '' : model, usage)
  if (line === '') return null
  return (
    <p className="as-by">
      {usage === null ? (
        line
      ) : (
        <Tip tip={tokensLine(usage)} align="start">
          {line}
        </Tip>
      )}
    </p>
  )
}

type AnswerProps = { message: AssistantMessage; about: ChatContext | null; last: boolean }

const Answer = ({ message, about, last }: AnswerProps) => {
  const live = message.state === 'streaming'
  const note = endNote(message.state, message.stop)
  const copy = message.failure === null ? null : failureCopy(message.failure)
  const again =
    last && canRetry(message.failure, message.state) ? (
      <Button icon="refresh" onClick={retryQuestion}>
        Ask again
      </Button>
    ) : null
  return (
    <article className="as-msg as-answer" aria-label="Mitoshi" data-state={message.state}>
      {piecesOf(message.blocks).map((piece, i) =>
        piece.kind === 'text' ? (
          <ChatText key={i} text={piece.text} />
        ) : (
          <ul key={i} className="as-steps" aria-label="What it read">
            {piece.steps.map((step) => (
              <ToolStep key={step.callId} step={step} about={about} live={live} />
            ))}
          </ul>
        ),
      )}
      {live && !showsWork(message.blocks.at(-1)) ? <p className="as-working">Working on it</p> : null}
      {note === null ? null : (
        <Note icon="info" action={again}>
          {note}
        </Note>
      )}
      {copy === null ? null : (
        <div className="as-failure" role="alert">
          <Icon name="alert" size={16} />
          <div className="as-failure-text">
            <p className="as-failure-title">{copy.title}</p>
            <p>{copy.detail}</p>
          </div>
          {again}
          {copy.fix ? (
            <LinkButton href={copy.fix.href} variant="secondary">
              {copy.fix.label}
            </LinkButton>
          ) : null}
        </div>
      )}
      {live ? null : <Credit message={message} />}
    </article>
  )
}

const Start = ({ starters, onAsk }: Pick<ThreadProps, 'starters' | 'onAsk'>) => (
  <div className="as-start">
    <p>
      Mitoshi reads the runs, findings, logs, trends and pull requests that you may see. It never changes
      anything.
    </p>
    {starters.length === 0 ? null : (
      <ul className="as-starters" aria-label="Questions to begin with">
        {starters.map((s) => (
          <li key={s}>
            <button type="button" className="as-starter" onClick={() => onAsk(s)}>
              {s}
            </button>
          </li>
        ))}
      </ul>
    )}
  </div>
)

export type ThreadProps = { chat: Chat; starters: string[]; onAsk: (text: string) => void }

/** The messages of the open conversation; it follows the answer while the person is at the bottom and stops following once they scroll up. */
export const Thread = ({ chat, starters, onAsk }: ThreadProps) => {
  const body = useRef<HTMLDivElement>(null)
  const follow = useRef(true)
  const tail = tailOf(chat)
  const last = chat.messages.at(-1)
  const fresh = last?.role === 'assistant' && last.blocks.length === 0 && last.state === 'streaming'
  useEffect(
    function followAnswer() {
      const el = body.current
      if (fresh) follow.current = true
      if (el && follow.current) el.scrollTop = el.scrollHeight
    },
    [tail, fresh],
  )
  const onScroll = () => {
    const el = body.current
    if (el) follow.current = el.scrollHeight - el.scrollTop - el.clientHeight < FOLLOW_SLACK
  }
  return (
    <div
      className="drawer-body"
      ref={body}
      role="region"
      aria-label="Conversation"
      aria-busy={chat.busy}
      tabIndex={0}
      onScroll={onScroll}
    >
      {chat.messages.length === 0 ? (
        <Start starters={starters} onAsk={onAsk} />
      ) : (
        <div className="as-thread">
          {chat.messages.map((m, i) =>
            m.role === 'user' ? (
              <Question key={m.id} message={m} />
            ) : (
              <Answer key={m.id} message={m} about={chat.context} last={i === chat.messages.length - 1} />
            ),
          )}
        </div>
      )}
    </div>
  )
}
