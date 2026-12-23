import { useMemo } from 'react'
import { replacePlace } from '../../app/address'
import { useAppDispatch, useAppSelector } from '../../app/hooks'
import { go } from '../../app/navigate'
import { setBoards } from '../../app/workspaceSlice'
import { isAlike, sizedShort, withoutHidden, type Node } from '../../lib/board'
import { own } from '../../lib/own'
import type { PanelSpec } from '../overview/types'
import type { Change } from './BoardPane'
import {
  afterSave,
  boardIdFor,
  boardNamed,
  FIRST_NAME,
  freeName,
  MAX_BOARDS,
  readBoards,
  withBoard,
  withoutBoard,
  type Boards,
} from './boards'
import { arrange, forget, useKeptBoard } from './kept'
import { isFigure } from './known'
import { boardOfCode } from './layoutCode'
import {
  asShared,
  boardPlace,
  keptAs,
  linkedOf,
  sharedIdOf,
  STANDARD,
  STANDARD_NAME,
  useOpenBoard,
  type Named,
} from './open'
import { isChanged, renameDraft, startEditing, stopEditing, useDrafts, type Draft } from './session'
import { useShared, type Presence, type Refusal } from './shared'
import { operatorBoard, usualBoard } from './usual'

/** A dashboard in the list; `isUnsaved` while it has changes, or is new, and nobody pressed Save. */
export type Listed = Named & { isUnsaved: boolean }

/** What became of something that was asked for: nothing to say, or why it was not done. */
export type Done = Promise<Refusal | null>

/** The dashboards on Home, those of the reader and those that everybody on the server sees, and the one on screen with its `draft` while it is edited. `standard` is what everybody gets, and `mayEdit` is null until the server said it.
 * `linked` is the one on screen when it came with a link, and `shown` what of it can be copied: every panel but those about a repository that the reader may not see.
 * `change` arranges the one on screen on this device; everything else that changes it, or adds and removes one, is kept with the account or, for a shared one, by the server for everybody. */
export type HomeBoards = {
  standard: Node
  mine: readonly Listed[]
  shared: readonly Listed[]
  linked: Listed | null
  isFull: boolean
  isLost: boolean
  id: string
  name: string
  root: Node
  shown: Node | null
  draft: Draft | null
  presence: Presence
  error: unknown
  retry: () => void
  isSaved: boolean
  isAsked: boolean
  isShared: boolean
  mayShare: boolean
  mayEdit: boolean | null
  change: Change
  edit: (hasTwoRows: boolean) => Refusal | null
  save: (inPlaceOfTheirs?: boolean) => Done
  giveUp: () => void
  begin: (name: string) => void
  copy: (name: string) => void
  keepAsCopy: () => void
  rename: (name: string) => Done
  share: (name: string) => Done
  unshare: () => Done
  remove: () => Done
}

const listed = (all: readonly Named[], isUnsaved: (id: string) => boolean): Listed[] =>
  all.map(({ id, name }) => ({ id, name, isUnsaved: isUnsaved(id) }))

const idsOf = (all: readonly Named[]): string[] => all.map((b) => b.id)

const nameIn = (all: readonly Named[], id: string): string | undefined => all.find((b) => b.id === id)?.name

const nothingToShare: Refusal = {
  why: 'refused',
  text: 'Every panel left on it is about a repository that you may not see here, so there is nothing you can share.',
}

const noRoom: Refusal = {
  why: 'refused',
  text: `You have ${MAX_BOARDS} dashboards, as many as there can be. Delete one of them to edit a copy of this one.`,
}

export const useHomeBoards = (panels: readonly PanelSpec[]): HomeBoards => {
  const dispatch = useAppDispatch()
  const stored = useAppSelector((s) => s.workspace.prefs.boards)
  const boards = useMemo(() => readBoards(stored), [stored])
  const standard = useMemo(() => operatorBoard(panels) ?? usualBoard, [panels])
  const drafts = useDrafts()
  const wanted = useOpenBoard()
  const ofAll = useShared(sharedIdOf(wanted.id))
  const presenceOf = (k: string): Presence => {
    const of = sharedIdOf(k)
    const link = linkedOf(k)
    if (link) return boardOfCode(link.layout) ? 'there' : 'gone'
    if (k === STANDARD || own(drafts, k) !== undefined) return 'there'
    if (k === wanted.id && of !== null) return ofAll.presence
    return boardNamed(boards, k) || ofAll.all.some((b) => b.id === of) ? 'there' : 'gone'
  }
  const id = wanted.isAsked || presenceOf(wanted.id) !== 'gone' ? wanted.id : STANDARD
  const sharedId = sharedIdOf(id)
  const theirs = sharedId === null ? null : ofAll.one
  const draft = own(drafts, id) ?? null
  const saved = boardNamed(boards, id)
  const link = linkedOf(id)
  const layout = link?.layout
  const brought = useMemo(() => (layout === undefined ? null : boardOfCode(layout)), [layout])
  const base = brought ?? theirs?.root ?? saved?.root ?? (id === STANDARD ? standard : null)
  const [root, change] = useKeptBoard(keptAs(id), base ?? standard)

  const isUnsaved = (k: string): boolean => {
    const d = own(drafts, k)
    return d !== undefined && (d.before !== undefined || isChanged(d))
  }
  const begun = Object.entries(drafts).map(([k, d]): Named => ({ id: k, name: d.name }))
  const mine = listed(
    [
      { id: STANDARD, name: STANDARD_NAME },
      ...boards.list.filter((b) => b.id !== STANDARD),
      ...begun.filter((b) => b.id !== STANDARD && sharedIdOf(b.id) === null && !boardNamed(boards, b.id)),
    ],
    isUnsaved,
  )
  const onServer = ofAll.all.map((b): Named => ({ id: asShared(b.id), name: b.name }))
  const shared = listed(
    [...onServer, ...begun.filter((b) => sharedIdOf(b.id) !== null && nameIn(onServer, b.id) === undefined)],
    isUnsaved,
  )
  const isFull = mine.length >= MAX_BOARDS
  const name = theirs?.name ?? nameIn(mine, id) ?? nameIn(shared, id) ?? wanted.name
  const onScreen = withoutHidden(draft ? draft.root : root)
  const mayEdit = link ? false : sharedId === null ? true : ofAll.isKnown ? ofAll.mayChange : null

  const store = (next: Boards): void => void dispatch(setBoards(next))
  const leave = (next: string): void => {
    stopEditing(id)
    forget(keptAs(id))
    replacePlace(boardPlace(next))
  }
  const begin = (text: string, filled: Node | null = null, hasTwoRows = false): void => {
    const next = boardIdFor(idsOf(mine), text)
    startEditing(next, { name: text, root: filled, before: id, hasTwoRows })
    go(boardPlace(next))
  }
  const addMine = (text: string, at: Node): string => {
    const next = boardIdFor(idsOf(mine), text)
    store(withBoard(boards, { id: next, name: text, root: sizedShort(at) }))
    return next
  }

  const saveForAll = async (of: string, next: Node, inPlaceOfTheirs: boolean): Done => {
    const version = inPlaceOfTheirs ? (theirs?.version ?? 0) : (draft?.version ?? 0)
    if (draft && !isChanged(draft) && version !== theirs?.version) return null
    const at = withoutHidden(next, version > 0 ? theirs?.root : null)
    if (!at) return nothingToShare
    const answer = await ofAll.put({ id: of, name, version, root: sizedShort(at) })
    return 'refusal' in answer ? answer.refusal : null
  }

  return {
    standard,
    mine,
    shared,
    linked: link && { id, name, isUnsaved: false },
    isFull,
    isLost: ofAll.isLost,
    id,
    name,
    root,
    shown: onScreen,
    draft,
    presence: presenceOf(id),
    error: ofAll.error,
    retry: ofAll.retry,
    isSaved: id === STANDARD || saved !== undefined,
    isAsked: wanted.isAsked,
    isShared: sharedId !== null,
    mayShare: ofAll.mayChange,
    mayEdit,
    change,
    edit: (hasTwoRows) => {
      if (mayEdit) {
        const version = sharedId === null ? {} : { version: theirs?.version ?? 0 }
        startEditing(id, { name, root, hasTwoRows, ...version })
        return null
      }
      if (isFull) return noRoom
      const called = link ? link.name || FIRST_NAME : `Copy of ${name}`
      begin(freeName(mine, called), withoutHidden(root), hasTwoRows)
      return null
    },
    save: async (inPlaceOfTheirs = false) => {
      const next = draft?.root
      if (!draft || !next) return null
      const isAsSaved = base !== null && isAlike(next, base, isFigure)
      if (sharedId !== null && !isAsSaved) {
        const refusal = await saveForAll(sharedId, next, inPlaceOfTheirs)
        if (refusal) return refusal
      } else {
        if (base) arrange(id, base, next)
        const kept = isAsSaved ? null : withoutHidden(next)
        if (kept) store(afterSave(boards, { id, name, root: kept }, standard))
      }
      stopEditing(id)
      return null
    },
    giveUp: () => {
      stopEditing(id)
      if (draft?.before === undefined || saved) return
      replacePlace(boardPlace(presenceOf(draft.before) === 'gone' ? STANDARD : draft.before))
    },
    begin: (text) => begin(text),
    copy: (text) => {
      if (onScreen) go(boardPlace(addMine(text, onScreen)))
      else begin(text)
    },
    keepAsCopy: () => {
      if (onScreen) leave(addMine(freeName(mine, name), onScreen))
    },
    rename: async (text) => {
      if (sharedId === null) {
        if (saved) store(withBoard(boards, { ...saved, name: text }))
        renameDraft(id, text)
        return null
      }
      if (!theirs) return null
      const answer = await ofAll.put({ ...theirs, name: text })
      if ('refusal' in answer) return answer.refusal
      renameDraft(id, text, draft?.version === theirs.version ? answer.saved.version : undefined)
      return null
    },
    share: async (text) => {
      if (!onScreen) return nothingToShare
      const next = boardIdFor(
        ofAll.all.map((b) => b.id),
        text,
      )
      const answer = await ofAll.put({ id: next, name: text, version: 0, root: sizedShort(onScreen) })
      if ('refusal' in answer) return answer.refusal
      if (id === STANDARD || link) {
        go(boardPlace(asShared(next)))
        return null
      }
      if (saved) store(withoutBoard(boards, id))
      leave(asShared(next))
      return null
    },
    unshare: async () => {
      if (!theirs) return null
      const refusal = await ofAll.drop(theirs)
      if (refusal) return refusal
      leave(onScreen ? addMine(freeName(mine, name), onScreen) : STANDARD)
      return null
    },
    remove: async () => {
      if (theirs) {
        const refusal = await ofAll.drop(theirs)
        if (refusal) return refusal
      } else if (saved) store(withoutBoard(boards, id))
      leave(STANDARD)
      return null
    },
  }
}
