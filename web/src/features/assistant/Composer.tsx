import type { KeyboardEvent } from 'react'
import { Button, usesFinger } from '../../ui'
import type { Chat } from './chat'
import { stopTurn } from './chatStore'
import { tooLong } from './usage'

const lastAnswer = (chat: Chat) => chat.messages.findLast((m) => m.role === 'assistant')

const statusText = (chat: Chat): string => {
  const last = lastAnswer(chat)
  if (chat.busy) return 'Mitoshi is answering'
  if (last === undefined) return ''
  if (last.state === 'done') return 'The answer is complete'
  if (last.state === 'stopped') return 'The answer was stopped'
  return last.state === 'failed' ? 'The answer failed' : ''
}

const startHere = (box: HTMLTextAreaElement | null): void => {
  if (box && !usesFinger()) box.focus({ preventScroll: true })
}

export type ComposerProps = {
  chat: Chat
  /** True while there is no repository to ask about. */
  blocked: boolean
  draft: string
  onDraft: (text: string) => void
  onAsk: (text: string) => void
}

/** The question box: Enter sends, Shift+Enter adds a line, and the send button becomes Stop while an answer streams. */
export const Composer = ({ chat, blocked, draft, onDraft, onAsk }: ComposerProps) => {
  const over = tooLong(draft)
  const ready = draft.trim() !== '' && over === '' && !blocked && !chat.busy
  const submit = () => {
    if (!ready) return
    onAsk(draft.trim())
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
        <textarea
          ref={startHere}
          id="as-question"
          className="field-input field-textarea as-input"
          aria-label="Ask a question"
          aria-invalid={over !== ''}
          aria-describedby="as-fine"
          placeholder={blocked ? 'Choose a repository first' : 'Ask about a run, a failure, a trend…'}
          rows={1}
          value={draft}
          spellCheck
          onChange={(e) => onDraft(e.target.value)}
          onKeyDown={onKeyDown}
        />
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
      <p className={over ? 'as-fine is-danger' : 'as-fine'} id="as-fine">
        {over || 'Your question and what it reads may go to the model provider your organization chose.'}
      </p>
      <p className="visually-hidden" role="status">
        {statusText(chat)}
      </p>
    </form>
  )
}
