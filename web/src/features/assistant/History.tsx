import { useEffect, useState } from 'react'
import { relative } from '../../lib/format'
import { useNow } from '../../lib/now'
import { runIdLabel } from '../../lib/runName'
import { toProblem } from '../../lib/problem'
import { Banner, Button, Empty, ErrorState, Icon, Skeleton } from '../../ui'
import { useConversationsQuery, useDeleteConversationMutation, useLazyConversationQuery } from './api'
import { currentChat, loadConversation, newConversation } from './chatStore'
import { showAssistantView } from './panel'
import type { ConversationSummary } from './history'

const CONFIRM_MS = 4000

const where = (c: ConversationSummary): string => {
  const ctx = c.context
  if (ctx === null) return ''
  if (ctx.run_id !== undefined) return `${ctx.repo} run ${runIdLabel(ctx.run_id)}`
  return ctx.pr === undefined ? ctx.repo : `${ctx.repo} pull request #${ctx.pr}`
}

const Row = ({
  item,
  now,
  armed,
  onArm,
  onOpen,
  onDelete,
  opening,
}: {
  item: ConversationSummary
  now: number
  armed: boolean
  onArm: () => void
  onOpen: () => void
  onDelete: () => void
  opening: boolean
}) => {
  const place = where(item)
  const name = item.title || 'this conversation'
  return (
    <li className="as-conv">
      <button type="button" className="as-conv-open" disabled={opening} onClick={onOpen}>
        <span className="as-conv-title">{item.title || 'Untitled question'}</span>
        <span className="as-conv-meta muted">
          {place}
          {place !== '' && item.updatedAt !== '' ? ' · ' : ''}
          {item.updatedAt === '' ? '' : relative(item.updatedAt, now)}
        </span>
      </button>
      <Button
        className={armed ? 'as-conv-del is-armed' : 'as-conv-del'}
        variant={armed ? 'secondary' : 'ghost'}
        aria-label={armed ? `Confirm: delete ${name}` : `Delete ${name}`}
        onClick={armed ? onDelete : onArm}
      >
        {armed ? 'Confirm' : 'Delete'}
      </Button>
    </li>
  )
}

/** Past conversations of the signed-in person: open one, or delete it with a second click to confirm. */
export const History = () => {
  const { data, isLoading, isError, error, refetch } = useConversationsQuery(undefined, {
    refetchOnMountOrArgChange: true,
  })
  const [removeOne, removal] = useDeleteConversationMutation()
  const [load] = useLazyConversationQuery()
  const [armed, setArmed] = useState<string | null>(null)
  const [opening, setOpening] = useState<string | null>(null)
  const [openError, setOpenError] = useState<unknown>(null)
  const now = useNow(60_000)

  useEffect(
    function disarmAfterDelay() {
      if (armed === null) return undefined
      const timer = setTimeout(() => setArmed(null), CONFIRM_MS)
      return () => clearTimeout(timer)
    },
    [armed],
  )

  const open = async (id: string) => {
    setOpening(id)
    setOpenError(null)
    const res = await load(id, false)
    setOpening(null)
    if (res.error !== undefined || !res.data) {
      setOpenError(res.error ?? new Error('The conversation could not be read'))
      return
    }
    loadConversation(res.data)
    showAssistantView('chat')
  }

  const remove = async (id: string) => {
    setArmed(null)
    const res = await removeOne(id)
    if (!('error' in res) && currentChat().conversationId === id) newConversation()
  }

  if (isLoading)
    return (
      <div className="as-body as-pad">
        <Skeleton lines={5} />
      </div>
    )
  if (isError)
    return (
      <div className="as-body as-pad">
        <ErrorState error={error} onRetry={() => void refetch()} />
      </div>
    )
  const rows = data ?? []
  return (
    <div className="as-body as-pad">
      {openError === null ? null : <Banner tone="warn">{toProblem(openError).title}</Banner>}
      {removal.isError ? <Banner tone="danger">{toProblem(removal.error).title}</Banner> : null}
      {rows.length === 0 ? (
        <Empty title="No saved conversations">
          <Icon name="spark" size={14} /> Conversations are kept for the retention your organization sets,
          then removed.
        </Empty>
      ) : (
        <ul className="as-convs">
          {rows.map((c) => (
            <Row
              key={c.id}
              item={c}
              now={now}
              armed={armed === c.id}
              opening={opening === c.id}
              onArm={() => setArmed(c.id)}
              onOpen={() => void open(c.id)}
              onDelete={() => void remove(c.id)}
            />
          ))}
        </ul>
      )}
    </div>
  )
}
