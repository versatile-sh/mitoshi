import { useState } from 'react'
import { relative } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { Empty, ErrorState, Skeleton } from '../../ui'
import { AskFirst, problemIn } from '../settings/AskFirst'
import { useConversationsQuery, useDeleteConversationMutation, useLazyConversationQuery } from './api'
import { currentChat, loadConversation, newConversation } from './chatStore'
import { whereOf, type ConversationSummary } from './history'
import { showAssistantView } from './panel'

const Row = ({ item, now }: { item: ConversationSummary; now: number }) => {
  const [remove] = useDeleteConversationMutation()
  const [load] = useLazyConversationQuery()
  const [opening, setOpening] = useState(false)
  const [problem, setProblem] = useState('')
  const title = item.title || 'A question without a title'
  const when = item.updatedAt === '' ? '' : relative(item.updatedAt, now)

  const open = async () => {
    setProblem('')
    setOpening(true)
    const answer = await load(item.id, false)
    setOpening(false)
    if (!answer.data) {
      setProblem(problemIn(answer, 'This conversation could not be read. Try again.'))
      return
    }
    loadConversation(answer.data)
    showAssistantView('chat')
  }

  const drop = async (): Promise<string> => {
    const answer = await remove(item.id)
    const wrong = problemIn(answer, 'The conversation is still there. Try again.')
    if (wrong === '' && currentChat().conversationId === item.id) newConversation()
    return wrong
  }

  return (
    <li className="as-conv">
      <button type="button" className="as-conv-open" disabled={opening} onClick={() => void open()}>
        <span className="as-conv-title">{title}</span>
        <span className="as-conv-meta">{[whereOf(item.context), when].filter(Boolean).join(', ')}</span>
      </button>
      <AskFirst label="Delete" name={`Delete ${title}`} sure="Delete it" doing="Deleting" onDo={drop} />
      {problem ? (
        <span className="field-error st-problem" role="alert">
          {problem}
        </span>
      ) : null}
    </li>
  )
}

const Rows = () => {
  const { data, isLoading, isError, error, refetch } = useConversationsQuery(undefined, {
    refetchOnMountOrArgChange: true,
  })
  const now = useNow(RELATIVE_TICK_MS)
  if (isLoading) return <Skeleton lines={5} />
  if (isError) return <ErrorState error={error} onRetry={() => void refetch()} />
  if (!data?.length)
    return (
      <Empty title="No past conversations">
        Your questions and their answers appear here. Your organization decides how long they are kept.
      </Empty>
    )
  return (
    <ul className="as-convs">
      {data.map((c) => (
        <Row key={c.id} item={c} now={now} />
      ))}
    </ul>
  )
}

/** Past conversations of the signed-in person: open one, or delete it after a second click in the same place. */
export const History = () => (
  <div className="drawer-body">
    <Rows />
  </div>
)
