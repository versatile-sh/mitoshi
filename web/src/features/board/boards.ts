import { readBoard, type Node } from '../../lib/board'
import { isRecord } from '../../lib/record'

export const MAX_BOARDS = 12
export const MAX_NAME = 60

/** The id of the dashboard that everybody has. A person who changed it keeps their own version under this id. */
export const STANDARD = 'default'
export const STANDARD_NAME = 'Dashboard'

/** One dashboard of a person. */
export type NamedBoard = { id: string; name: string; root: Node }

/** The dashboards of a person, and the one that was saved last. */
export type Boards = { open: string; list: readonly NamedBoard[] }

const noBoards: Boards = { open: STANDARD, list: [] }

const readOne = (v: unknown): NamedBoard[] => {
  if (!isRecord(v) || typeof v['id'] !== 'string' || typeof v['name'] !== 'string') return []
  const root = readBoard(v['root'])
  return root ? [{ id: v['id'], name: v['name'], root }] : []
}

/** The dashboards a stored value stands for, without the ones that cannot be read. */
export const readBoards = (v: unknown): Boards => {
  if (!isRecord(v) || !Array.isArray(v['list'])) return noBoards
  const list = v['list'].flatMap(readOne)
  const open = v['open']
  return { open: typeof open === 'string' && list.some((b) => b.id === open) ? open : STANDARD, list }
}

export const boardNamed = (boards: Boards, id: string): NamedBoard | undefined =>
  boards.list.find((b) => b.id === id)

/** The dashboards with this one in the place of the one with its id, or at the end; it is the one that is open. */
export const withBoard = (boards: Boards, board: NamedBoard): Boards => ({
  open: board.id,
  list: boardNamed(boards, board.id)
    ? boards.list.map((b) => (b.id === board.id ? board : b))
    : [...boards.list, board],
})

export const withoutBoard = (boards: Boards, id: string): Boards => ({
  open: boards.open === id ? STANDARD : boards.open,
  list: boards.list.filter((b) => b.id !== id),
})

const wordsOf = (name: string): string =>
  name
    .normalize('NFKD')
    .replaceAll(/\p{M}/gu, '')
    .toLowerCase()
    .replaceAll(/[^a-z0-9]+/g, '-')
    .slice(0, 40)
    .replaceAll(/^-|-$/g, '')

/** A free id for a dashboard of this name. */
export const boardIdFor = (boards: Boards, name: string): string => {
  const words = wordsOf(name) || 'board'
  const taken = (id: string): boolean => id === STANDARD || boardNamed(boards, id) !== undefined
  let id = words
  for (let i = 2; taken(id); i += 1) id = `${words}-${i}`
  return id
}
