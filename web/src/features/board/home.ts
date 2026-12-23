import { useCallback, useMemo } from 'react'
import { useAppDispatch, useAppSelector } from '../../app/hooks'
import { setBoards } from '../../app/workspaceSlice'
import { isAlike, sizedShort, type Node } from '../../lib/board'
import type { PanelSpec } from '../overview/types'
import type { Change } from './BoardPane'
import { boardNamed, readBoards, STANDARD, STANDARD_NAME, withBoard, withoutBoard } from './boards'
import { useKeptBoard } from './kept'
import { operatorBoard, usualBoard } from './usual'

/** The dashboard of Home: `standard` is the one that everybody gets, `root` the one on screen. `change` arranges it on this device, `save` keeps it with the account. */
export type HomeBoard = {
  standard: Node
  root: Node
  change: Change
  save: (root: Node) => void
}

export const useHomeBoard = (panels: readonly PanelSpec[]): HomeBoard => {
  const dispatch = useAppDispatch()
  const stored = useAppSelector((s) => s.workspace.prefs.boards)
  const boards = useMemo(() => readBoards(stored), [stored])
  const standard = useMemo(() => operatorBoard(panels) ?? usualBoard, [panels])
  const saved = boardNamed(boards, STANDARD)?.root ?? standard
  const [root, change] = useKeptBoard(saved)
  const save = useCallback(
    (next: Node) => {
      change(() => next)
      if (isAlike(next, saved)) return
      dispatch(
        setBoards(
          isAlike(next, standard)
            ? withoutBoard(boards, STANDARD)
            : withBoard(boards, { id: STANDARD, name: STANDARD_NAME, root: sizedShort(next) }),
        ),
      )
    },
    [dispatch, change, boards, saved, standard],
  )
  return { standard, root, change, save }
}
