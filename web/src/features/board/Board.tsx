import { useCallback, useEffect, useLayoutEffect, useState } from 'react'
import { paneOf, panesOf, type Node } from '../../lib/board'
import { seamsOf } from '../../lib/boardLayout'
import { isModalOpen } from '../../ui/modalOpen'
import { BoardLine } from './BoardLine'
import { BoardPane, type Change } from './BoardPane'
import { leastOf } from './catalog'
import { columnOf } from './column'
import { createStage } from './stage'
import './board.css'

type BoardProps = { root: Node; label: string; change: Change }

const rowsOf = (rows: number): string => (rows > 1 ? `repeat(${rows - 1}, auto) 1fr` : '1fr')

/** Panels that fill the room together: the lines between them can be pulled, each can be minimised, and one can cover the others until Escape. On a phone they are one column and the page scrolls. */
export const Board = ({ root, label, change }: BoardProps) => {
  const [oneColumn, setOneColumn] = useState(false)
  const [whole, setWhole] = useState<string | null>(null)
  const [covering, setCovering] = useState<string | null>(null)
  const [stage] = useState(() => createStage(leastOf, setOneColumn, setCovering))
  const at = !oneColumn && whole !== null && paneOf(root, whole) ? whole : null

  useLayoutEffect(
    function putPanesInPlace() {
      stage.show({ root, whole: at })
    },
    [stage, root, at, oneColumn],
  )
  useEffect(
    function restoreOnEscape() {
      if (at === null) return undefined
      const onKey = (e: KeyboardEvent): void => {
        if (e.key === 'Escape' && !e.defaultPrevented && !isModalOpen()) setWhole(null)
      }
      window.addEventListener('keydown', onKey)
      return () => window.removeEventListener('keydown', onKey)
    },
    [at],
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
          stage={stage}
          isFolded={p.folded === true && p.id !== at}
          isWhole={p.id === at}
          isCovered={at !== null && covering === at && p.id !== at}
          isAlone={column?.alone.has(p.id) ?? false}
          oneColumn={oneColumn}
          onWhole={setWhole}
          change={change}
        />
      ))}
      {oneColumn || at !== null
        ? null
        : seamsOf(root).map((s) => (
            <BoardLine key={s.id} seam={s} stage={stage} root={root} onDone={onDone} />
          ))}
    </div>
  )
}
