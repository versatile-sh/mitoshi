import { useMemo } from 'react'
import { poll } from '../../api/api'
import { useConfig } from '../../app/config'
import { useAppDispatch } from '../../app/hooks'
import { toProblem } from '../../lib/problem'
import { isBoardId } from './open'
import {
  dropShared,
  putShared,
  sharedBoard,
  sharedBoards,
  useSharedBoardQuery,
  useSharedBoardsQuery,
  type SharedBoard,
  type SharedList,
  type SharedName,
} from './sharedApi'

/** Whether a dashboard can be shown: `failed` is one that the server could not be asked for. */
export type Presence = 'there' | 'waiting' | 'gone' | 'failed'

/** Why the server did not take a change: somebody else `changed` the dashboard or it is `gone`, else it was `refused` with this reason. */
export type Refusal = { why: 'changed' | 'gone' | 'refused'; text: string }

/** What became of a change of a shared dashboard. */
export type Answer = { saved: SharedBoard } | { refusal: Refusal }

/** What this server says of the dashboards that everybody sees, and of the one that is asked for; `isKnown` once it said which there are. A server without accounts has none and is not asked. */
export type Shared = SharedList & {
  isKnown: boolean
  one: SharedBoard | null
  presence: Presence
  isLost: boolean
  error: unknown
  retry: () => void
  put: (next: SharedBoard) => Promise<Answer>
  drop: (gone: SharedName) => Promise<Refusal | null>
}

const LOOK_AGAIN_MS = 300_000
const CONFLICT = 409
const NOT_FOUND = 404

const nothing: SharedList = { mayChange: false, all: [] }

const sentence = (text: string): string => {
  const said = text.trim()
  return `${said.slice(0, 1).toUpperCase()}${said.slice(1)}${/[.!?]$/.test(said) ? '' : '.'}`
}

/** The reason of the server as a person reads it. */
export const reasonOf = (error: unknown): string => {
  const { status, title, detail } = toProblem(error)
  return status === NOT_FOUND
    ? 'You may not change the shared dashboards here any more.'
    : sentence(detail || title)
}

const isConflict = (error: unknown): boolean => toProblem(error).status === CONFLICT

const afresh = { forceRefetch: true, subscribe: false } as const

type Query = { currentData?: SharedBoard | null | undefined; isError: boolean }

const presenceOf = (isAsked: boolean, { currentData, isError }: Query): Presence => {
  if (!isAsked || currentData === null) return 'gone'
  if (currentData) return 'there'
  return isError ? 'failed' : 'waiting'
}

export const useShared = (id: string | null): Shared => {
  const isOn = useConfig().shared_dashboards === true
  const dispatch = useAppDispatch()
  const isAsked = isOn && id !== null && isBoardId(id)
  const names = useSharedBoardsQuery(undefined, { skip: !isOn })
  const one = useSharedBoardQuery(id ?? '', { skip: !isAsked, ...poll(LOOK_AGAIN_MS) })
  const acts = useMemo((): Pick<Shared, 'put' | 'drop'> => {
    const lookAgain = async (which: string): Promise<SharedBoard | null | undefined> => {
      const [now] = await Promise.all([
        dispatch(sharedBoard.initiate(which, afresh)),
        dispatch(sharedBoards.initiate(undefined, afresh)),
      ])
      return now.data
    }
    return {
      put: async (next) => {
        const { data, error } = await dispatch(putShared.initiate(next, { track: false }))
        if (data) return { saved: data }
        if (!isConflict(error)) return { refusal: { why: 'refused', text: reasonOf(error) } }
        const now = await lookAgain(next.id)
        return { refusal: { why: now === null ? 'gone' : 'changed', text: reasonOf(error) } }
      },
      drop: async (gone) => {
        const { error } = await dispatch(dropShared.initiate(gone, { track: false }))
        if (!error) return null
        if (!isConflict(error)) return { why: 'refused', text: reasonOf(error) }
        await lookAgain(gone.id)
        return { why: 'changed', text: reasonOf(error) }
      },
    }
  }, [dispatch])
  return {
    ...((isOn ? names.data : undefined) ?? nothing),
    isKnown: names.data !== undefined || names.isError,
    one: (isAsked ? one.currentData : null) ?? null,
    presence: presenceOf(isAsked, one),
    isLost: isOn && names.isError,
    error: one.error,
    retry: () => {
      if (isAsked) void one.refetch()
      if (isOn) void names.refetch()
    },
    ...acts,
  }
}
