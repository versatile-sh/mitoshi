import type { AppDispatch } from '../../app/store'
import { api, currentTransport } from '../../api/api'
import { readBoard, type Node } from '../../lib/board'
import { isNotFound } from '../../lib/problem'
import { asRecord, list, num, str, type Json } from '../../model/read'

/** A dashboard that everybody on the server sees, without its panels; every change of it makes another `version`. */
export type SharedName = { id: string; name: string; version: number }

/** A shared dashboard as this reader may see it: a panel about a repository they cannot read is `hidden`. */
export type SharedBoard = SharedName & { root: Node }

/** The shared dashboards by name, and whether the reader may change them. */
export type SharedList = { mayChange: boolean; all: readonly SharedName[] }

const readName = (v: Json): SharedName => ({
  id: str(v['id']),
  name: str(v['name']),
  version: num(v['version']),
})

/** Reads `GET /api/dashboards`. */
export const readSharedList = (body: unknown): SharedList => {
  const v = asRecord(body)
  return {
    mayChange: v['can_share'] === true,
    all: list(v['list'])
      .map(readName)
      .filter((b) => b.id !== '' && b.name !== ''),
  }
}

/** Reads one shared dashboard; null for a value that is none. */
export const readShared = (body: unknown): SharedBoard | null => {
  const v = asRecord(body)
  const root = readBoard(v['root'])
  const name = readName(v)
  return root && name.id !== '' ? { ...name, root } : null
}

const byName = (a: SharedName, b: SharedName): number =>
  a.name.localeCompare(b.name, 'en', { sensitivity: 'base' }) || a.id.localeCompare(b.id)

/** The list with this dashboard in the state it has now. */
export const withShared = (had: SharedList, { id, name, version }: SharedName): SharedList => ({
  ...had,
  all: [...had.all.filter((b) => b.id !== id), { id, name, version }].toSorted(byName),
})

export const withoutShared = (had: SharedList, id: string): SharedList => ({
  ...had,
  all: had.all.filter((b) => b.id !== id),
})

const samples = new Map<string, SharedBoard | null>()

const withSamples = (read: SharedList): SharedList =>
  [...samples].reduce((had, [id, b]) => (b ? withShared(had, b) : withoutShared(had, id)), read)

const isSample = (): boolean => currentTransport().mode === 'demo'

const unreadable = { status: 'PARSING_ERROR' }

const sharedApi = api.injectEndpoints({
  endpoints: (b) => ({
    sharedBoards: b.query<SharedList, void>({
      query: () => ({ path: 'dashboards' }),
      providesTags: ['Live'],
      transformResponse: (body: unknown) => withSamples(readSharedList(body)),
    }),
    sharedBoard: b.query<SharedBoard | null, string>({
      providesTags: ['Live'],
      async queryFn(id, _api, _extra, ask) {
        const sample = samples.get(id)
        if (sample !== undefined) return { data: sample }
        const { data, error } = await ask({ path: `dashboards/${id}` })
        if (error) return isNotFound(error) || isSample() ? { data: null } : { error }
        return { data: readShared(data) }
      },
    }),
    putShared: b.mutation<SharedBoard, SharedBoard>({
      async queryFn({ id, name, root, version }, { dispatch }, _extra, ask) {
        if (isSample()) {
          const next = { id, name, root, version: version + 1 }
          samples.set(id, next)
          await show(dispatch, id, next)
          return { data: next }
        }
        const answer = await ask({ path: `dashboards/${id}`, method: 'PUT', body: { version, name, root } })
        if (answer.error) return { error: answer.error }
        const data = readShared(answer.data)
        if (!data) return { error: unreadable }
        await show(dispatch, id, data)
        return { data }
      },
    }),
    dropShared: b.mutation<null, SharedName>({
      async queryFn({ id, version }, { dispatch }, _extra, ask) {
        if (isSample()) samples.set(id, null)
        else {
          const { error } = await ask({ path: `dashboards/${id}`, method: 'DELETE', body: { version } })
          if (error && !isNotFound(error)) return { error }
        }
        await show(dispatch, id, null)
        return { data: null }
      },
    }),
  }),
})

const show = async (dispatch: AppDispatch, id: string, now: SharedBoard | null): Promise<void> => {
  dispatch(
    sharedApi.util.updateQueryData('sharedBoards', undefined, (had) =>
      now ? withShared(had, now) : withoutShared(had, id),
    ),
  )
  await dispatch(sharedApi.util.upsertQueryData('sharedBoard', id, now))
}

export const { useSharedBoardsQuery, useSharedBoardQuery } = sharedApi
export const { sharedBoards, sharedBoard, putShared, dropShared } = sharedApi.endpoints
