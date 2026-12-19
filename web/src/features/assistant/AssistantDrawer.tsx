import { useState } from 'react'
import { useAppSelector } from '../../app/hooks'
import { useRoute } from '../../app/route'
import { Button, Drawer, Icon } from '../../ui'
import { useAllRepos } from '../workspace/org'
import { newConversation, sendQuestion, useChat } from './chatStore'
import { Composer } from './Composer'
import { ContextBar } from './ContextBar'
import { candidateKey, candidateOf, chipsOf, effectiveContext, startersOf, type ChipId } from './context'
import { History } from './History'
import { closeAssistant, showAssistantView, useAssistantPanel } from './panel'
import { Thread } from './Thread'
import './assistant.css'

type Removal = { key: string; ids: ChipId[]; picked: string }

const Panel = () => {
  const { view } = useAssistantPanel()
  const chat = useChat()
  const remembered = useAppSelector((s) => s.ui.repo)
  const repos = useAllRepos()
  const route = useRoute(remembered)
  const candidate = candidateOf(route, remembered)
  const key = candidateKey(candidate)
  const [stored, setStored] = useState<Removal>({ key, ids: [], picked: '' })
  const [draft, setDraft] = useState('')
  const removal: Removal = stored.key === key ? stored : { key, ids: [], picked: '' }
  const started = chat.messages.length > 0
  const context = started ? chat.context : effectiveContext(candidate, removal.ids, removal.picked)
  const repoRemoved = !started && removal.ids.includes('repo')
  const ask = (text: string) => sendQuestion(text, context)
  const history = view === 'history'
  return (
    <div className="as">
      <header className="as-head">
        <h2 className="as-title">
          <Icon name="spark" size={16} /> Ask Mitoshi
        </h2>
        <div className="as-head-actions">
          <Button
            variant="ghost"
            icon="plus"
            aria-label="New conversation"
            disabled={!started}
            onClick={() => {
              newConversation()
              showAssistantView('chat')
            }}
          />
          <Button
            variant="ghost"
            icon="list"
            aria-label="Past conversations"
            aria-pressed={history}
            className={history ? 'is-on' : ''}
            onClick={() => showAssistantView(history ? 'chat' : 'history')}
          />
          <Button variant="ghost" icon="x" aria-label="Close the assistant" onClick={closeAssistant} />
        </div>
      </header>
      <p className="as-disclosure">
        <Icon name="info" size={14} />
        <span>
          Your questions and the CI data the assistant reads may be sent to the model provider your
          organization chose. It only reads; it never changes anything.
        </span>
      </p>
      {history ? (
        <History />
      ) : (
        <>
          <Thread chat={chat} starters={startersOf(context)} onAsk={ask} />
          <div className="as-dock">
            <ContextBar
              chips={chipsOf(context)}
              fixed={started}
              canRestore={!started && removal.ids.length > 0}
              onRestore={() => setStored({ key, ids: [], picked: '' })}
              picker={
                repoRemoved
                  ? {
                      repos,
                      value: removal.picked,
                      onPick: (picked) => setStored({ ...removal, picked }),
                    }
                  : null
              }
              onRemove={(id) =>
                setStored({
                  key,
                  ids: [...removal.ids, id],
                  picked: id === 'repo' ? '' : removal.picked,
                })
              }
            />
            <Composer chat={chat} context={context} draft={draft} onDraft={setDraft} />
          </div>
        </>
      )}
    </div>
  )
}

/** The right-hand drawer of the assistant: conversation, context chips and question box, or the list of past conversations. */
export const AssistantDrawer = () => {
  const { open } = useAssistantPanel()
  return (
    <Drawer open={open} onClose={closeAssistant} label="Ask Mitoshi" side="end" className="assistant-drawer">
      <Panel />
    </Drawer>
  )
}
