import { useState, type MouseEvent } from 'react'
import { useAppSelector } from '../../app/hooks'
import { useOnlyRepo } from '../../app/pageFilters'
import { useRoute } from '../../app/route'
import { Button, Drawer, DrawerHead, usesFinger } from '../../ui'
import { useAllRepos } from '../workspace/org'
import { newConversation, sendQuestion, useChat } from './chatStore'
import { Composer } from './Composer'
import { ContextBar } from './ContextBar'
import {
  candidateKey,
  candidateOf,
  chipsOf,
  effectiveContext,
  startersOf,
  subjectOf,
  type ChipId,
} from './context'
import { History } from './History'
import { usePageNames } from './names'
import { closeAssistant, showAssistantView, useAssistantPanel } from './panel'
import { Thread } from './Thread'
import './assistant.css'

type Removal = { key: string; ids: ChipId[]; picked: string }

const Head = ({ history, started }: { history: boolean; started: boolean }) => (
  <DrawerHead
    title={history ? 'Past conversations' : 'Ask Mitoshi'}
    closeLabel="Close the assistant"
    onClose={closeAssistant}
    actions={
      <>
        {started && !history ? (
          <Button variant="ghost" icon="plus" aria-label="New conversation" onClick={newConversation}>
            New
          </Button>
        ) : null}
        <Button
          variant="ghost"
          icon={history ? 'arrow-left' : 'list'}
          aria-label={history ? 'Back to the question' : 'Past conversations'}
          onClick={() => showAssistantView(history ? 'chat' : 'history')}
        >
          {history ? 'Back' : 'Past conversations'}
        </Button>
      </>
    }
  />
)

const Conversation = ({ draft, onDraft }: { draft: string; onDraft: (text: string) => void }) => {
  const chat = useChat()
  const remembered = useAppSelector((s) => s.ui.repo)
  const repos = useAllRepos()
  const names = usePageNames()
  const candidate = candidateOf(useRoute(), useOnlyRepo() ?? remembered)
  const key = candidateKey(candidate)
  const [stored, setStored] = useState<Removal>({ key, ids: [], picked: '' })
  const removal: Removal = stored.key === key ? stored : { key, ids: [], picked: '' }
  const started = chat.messages.length > 0
  const context = started ? chat.context : effectiveContext(candidate, removal.ids, removal.picked)
  const about = started ? chat.about : subjectOf(context, names)
  const ask = (text: string) => sendQuestion(text, context, about)
  const without = (id: ChipId): ChipId[] => [...new Set([...removal.ids, id])]
  return (
    <>
      <Thread chat={chat} starters={startersOf(context)} onAsk={ask} />
      <div className="as-dock">
        {started && about === '' ? null : (
          <ContextBar
            about={started ? about : ''}
            chips={chipsOf(context, names)}
            repos={repos}
            canRestore={candidate.repo !== '' && removal.ids.length > 0}
            onPick={(picked) => setStored({ key, ids: without('repo'), picked })}
            onRemove={(id) =>
              setStored({ key, ids: without(id), picked: id === 'repo' ? '' : removal.picked })
            }
            onRestore={() => setStored({ key, ids: [], picked: '' })}
          />
        )}
        <Composer
          chat={chat}
          blocked={!started && context === null}
          draft={draft}
          onDraft={onDraft}
          onAsk={ask}
        />
      </div>
    </>
  )
}

const leaveWithLink = (e: MouseEvent) => {
  if (e.defaultPrevented && e.target instanceof Element && e.target.closest('a')) closeAssistant()
}

const Panel = () => {
  const { view } = useAssistantPanel()
  const started = useChat().messages.length > 0
  const [draft, setDraft] = useState('')
  const history = view === 'history'
  return (
    <div className="drawer-frame as" onClick={leaveWithLink}>
      <Head history={history} started={started} />
      {history ? <History /> : <Conversation draft={draft} onDraft={setDraft} />}
    </div>
  )
}

const questionBox = (): HTMLElement | null => (usesFinger() ? null : document.getElementById('as-question'))

/** The right-hand drawer of the assistant: a conversation with what it is about and the question box, or the list of past ones. */
export const AssistantDrawer = () => {
  const { open } = useAssistantPanel()
  return (
    <Drawer
      open={open}
      onClose={closeAssistant}
      label="Ask Mitoshi"
      side="end"
      className="assistant-drawer"
      initialFocus={questionBox}
    >
      <Panel />
    </Drawer>
  )
}
