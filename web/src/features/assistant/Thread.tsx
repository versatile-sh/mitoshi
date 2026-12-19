import { useEffect, useRef } from 'react'
import { Button, Icon } from '../../ui'
import { canRetry, type AssistantMessage, type Chat, type UserMessage } from './chat'
import { ChatText } from './ChatText'
import { endNote, failureCopy } from './errors'
import { retryQuestion } from './chatStore'
import { ToolStep } from './ToolStep'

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

const Question = ({ message }: { message: UserMessage }) => (
  <article className="as-msg as-user" aria-label="You">
    <p>{message.text}</p>
  </article>
)

const Answer = ({ message, last }: { message: AssistantMessage; last: boolean }) => {
  const live = message.state === 'streaming'
  const note = endNote(message.state, message.stop)
  const copy = message.failure === null ? null : failureCopy(message.failure)
  return (
    <article className="as-msg as-answer" aria-label="Mitoshi" data-state={message.state}>
      {message.blocks.map((b, i) =>
        b.kind === 'text' ? (
          <ChatText key={`t${i}`} text={b.text} />
        ) : (
          <ToolStep key={`c${b.step.callId}`} step={b.step} live={live} />
        ),
      )}
      {live && message.blocks.length === 0 ? <p className="as-working muted">Working on it</p> : null}
      {note === null ? null : <p className="as-end muted">{note}</p>}
      {copy === null ? null : (
        <div className="as-failure" role="alert">
          <Icon name="alert" size={16} />
          <div>
            <p className="as-failure-title">{copy.title}</p>
            <p className="as-failure-detail">{copy.detail}</p>
          </div>
        </div>
      )}
      {last && canRetry(message.failure, message.state) ? (
        <div className="as-retry">
          <Button icon="refresh" onClick={retryQuestion}>
            Ask again
          </Button>
        </div>
      ) : null}
    </article>
  )
}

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
      className="as-body"
      ref={body}
      role="region"
      aria-label="Conversation"
      aria-busy={chat.busy}
      tabIndex={0}
      onScroll={onScroll}
    >
      {chat.messages.length === 0 ? (
        <div className="as-start">
          <p className="as-start-title">Ask about your pipelines</p>
          <p className="as-start-text muted">
            It reads runs, findings, logs, trends and pull requests that you can already see. It never changes
            anything.
          </p>
          {starters.length === 0 ? null : (
            <ul className="as-starters">
              {starters.map((s) => (
                <li key={s}>
                  <button type="button" className="as-starter" onClick={() => onAsk(s)}>
                    <Icon name="spark" size={14} />
                    <span>{s}</span>
                  </button>
                </li>
              ))}
            </ul>
          )}
        </div>
      ) : (
        <div className="as-thread">
          {chat.messages.map((m, i) =>
            m.role === 'user' ? (
              <Question key={m.id} message={m} />
            ) : (
              <Answer key={m.id} message={m} last={i === chat.messages.length - 1} />
            ),
          )}
        </div>
      )}
    </div>
  )
}
