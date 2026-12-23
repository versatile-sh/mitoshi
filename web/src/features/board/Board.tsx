import { useCallback, useEffect, useLayoutEffect, useState } from 'react'
import { panesOf, type Node } from '../../lib/board'
import { seamsOf } from '../../lib/boardLayout'
import { restoreOnEscape } from '../../ui/Restore'
import { BoardLine } from './BoardLine'
import { BoardPane, type Change } from './BoardPane'
import { kinds } from './known'
import { columnOf } from './column'
import { createStage } from './stage'
import { useWhole } from './whole'
import './board.css'

type BoardProps = { root: Node; label: string; change: Change; isEdited?: boolean }

const rowsOf = (rows: number): string => (rows > 1 ? `repeat(${rows - 1}, auto) 1fr` : '1fr')

/** Panels that fill the room together: the lines between them can be pulled, each can be minimised, and one can cover the others until Escape. On a phone they are one column and the page scrolls. */
export const Board = ({ root, label, change, isEdited = false }: BoardProps) => {
  const [oneColumn, setOneColumn] = useState(false)
  const [covering, setCovering] = useState<string | null>(null)
  const [stage] = useState(() => createStage(kinds, setOneColumn, setCovering))
  const whole = useWhole(root)
  const at = oneColumn || isEdited ? null : whole
  const isCovered = at !== null

  useLayoutEffect(
    function putPanesInPlace() {
      stage.show({ root, whole: at })
    },
    [stage, root, at, oneColumn],
  )
  useEffect(
    function hearEscapeWhereverTheFocusIs() {
      if (!isCovered) return undefined
      document.addEventListener('keydown', restoreOnEscape)
      return () => document.removeEventListener('keydown', restoreOnEscape)
    },
    [isCovered],
  )
  const onDone = useCallback((next: Node) => change(() => next), [change])
  const column = oneColumn ? columnOf(root) : null

  return (
    <div
      ref={stage.host}
      className="board"
      role="group"
      aria-label={label}
      data-column={column ? '' : undefined}
      style={column ? { gridTemplateRows: rowsOf(column.rows) } : undefined}
    >
      {panesOf(root).map((p) => (
        <BoardPane
          key={p.id}
          id={p.id}
          panel={p.panel}
          repo={p.repo}
          isHidden={p.hidden === true}
          stage={stage}
          isFolded={p.folded === true && p.id !== at}
          isWhole={p.id === at}
          isCovered={at !== null && covering === at && p.id !== at}
          isAlone={column?.alone.has(p.id) ?? false}
          isEdited={isEdited}
          oneColumn={oneColumn}
          change={change}
        />
      ))}
      {oneColumn || at !== null
        ? null
        : seamsOf(root).map((s) => (
            <BoardLine key={s.id} seam={s} stage={stage} root={root} onDone={onDone} />
          ))}
      {isEdited ? <div ref={stage.landing} className="board-mark" aria-hidden="true" /> : null}
    </div>
  )
}
