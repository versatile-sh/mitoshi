import type { KeyboardEvent } from 'react'
import { Button, Textarea } from '../../ui'
import type { Chat } from './chat'
import { sendQuestion, stopTurn } from './chatStore'
import type { ChatContext } from './protocol'
import { MAX_MESSAGE_BYTES, messageBytes, usageLine } from './usage'

const lastAnswer = (chat: Chat) => chat.messages.findLast((m) => m.role === 'assistant')

const statusText = (chat: Chat): string => {
  const last = lastAnswer(chat)
  if (chat.busy) return 'Mitoshi is answering'
  if (last === undefined) return ''
  if (last.state === 'done') return 'The answer is complete'
  if (last.state === 'stopped') return 'The answer was stopped'
  return last.state === 'failed' ? 'The answer failed' : ''
}

export type ComposerProps = {
  chat: Chat
  context: ChatContext | null
  draft: string
  onDraft: (text: string) => void
}

/** The question box: Enter sends, Shift+Enter adds a line, and the send button becomes Stop while an answer streams. */
export const Composer = ({ chat, context, draft, onDraft }: ComposerProps) => {
  const size = messageBytes(draft)
  const tooLong = size > MAX_MESSAGE_BYTES
  const blocked = context === null
  const ready = draft.trim() !== '' && !tooLong && !blocked && !chat.busy
  const answer = lastAnswer(chat)
  const line = usageLine(answer?.model ?? '', answer?.usage ?? null)
  const submit = () => {
    if (!ready) return
    sendQuestion(draft.trim(), context)
    onDraft('')
  }
  const onKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key !== 'Enter' || e.shiftKey || e.nativeEvent.isComposing) return
    e.preventDefault()
    submit()
  }
  return (
    <form
      className="as-composer"
      onSubmit={(e) => {
        e.preventDefault()
        submit()
      }}
    >
      <div className="as-compose-row">
        <div className="as-input">
          <Textarea
            aria-label="Ask a question"
            aria-invalid={tooLong}
            placeholder={blocked ? 'Choose a repository first' : 'Ask about a run, a failure, a trend…'}
            rows={1}
            value={draft}
            autoFocus
            spellCheck
            onChange={(e) => onDraft(e.target.value)}
            onKeyDown={onKeyDown}
          />
        </div>
        {chat.busy ? (
          <Button className="as-send" icon="stop" onClick={stopTurn}>
            Stop
          </Button>
        ) : (
          <Button className="as-send" variant="primary" icon="arrow-up" type="submit" disabled={!ready}>
            Send
          </Button>
        )}
      </div>
      <div className="as-foot">
        <p className="as-usage mono muted">
          {tooLong ? `${size} of ${MAX_MESSAGE_BYTES} bytes: shorten the question` : line}
        </p>
      </div>
      <p className="visually-hidden" role="status">
        {statusText(chat)}
      </p>
    </form>
  )
}
