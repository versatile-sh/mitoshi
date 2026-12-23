import { isAlike, readBoard, sizedShort, type Node } from '../../lib/board'
import { isRecord } from '../../lib/record'
import { isFigure } from './known'
import { cleanName, MAX_NAME, STANDARD } from './open'

export const MAX_BOARDS = 12

/** What a dashboard is called at first when nothing says a better name. */
export const FIRST_NAME = 'My dashboard'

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

/** The dashboards after this one was saved. The standard one is not kept when it is again what everybody gets. */
export const afterSave = (boards: Boards, board: NamedBoard, standard: Node): Boards =>
  board.id === STANDARD && isAlike(board.root, standard, isFigure)
    ? withoutBoard(boards, STANDARD)
    : withBoard(boards, { ...board, root: sizedShort(board.root) })

type Names = readonly { name: string }[]

const isTaken = (names: Names, name: string): boolean =>
  names.some((b) => b.name.toLowerCase() === name.toLowerCase())

/** A name that no dashboard has yet: the name itself, or with the first free number behind it. */
export const freeName = (names: Names, name: string): string => {
  const wanted = cleanName(name)
  let free = wanted
  for (let i = 2; isTaken(names, free); i += 1) free = `${wanted.slice(0, MAX_NAME - 3).trimEnd()} ${i}`
  return free
}

/** Why a dashboard cannot have what was typed as its name, where `names` are those of the others. */
export const nameProblem = (names: Names, typed: string): string | undefined => {
  const name = cleanName(typed)
  if (name === '') return 'Give it a name'
  return isTaken(names, name) ? 'Another dashboard has this name' : undefined
}

const wordsOf = (name: string): string =>
  name
    .normalize('NFKD')
    .replaceAll(/\p{M}/gu, '')
    .toLowerCase()
    .replaceAll(/[^a-z0-9]+/g, '-')
    .slice(0, 40)
    .replaceAll(/^-|-$/g, '')

/** An id for a dashboard, made of the words of its name, for its address. It stays when the name changes, so that a link still finds it. */
export const boardIdFor = (taken: readonly string[], name: string): string => {
  const words = wordsOf(name) || 'board'
  let id = words
  for (let i = 2; id === STANDARD || taken.includes(id); i += 1) id = `${words}-${i}`
  return id
}
