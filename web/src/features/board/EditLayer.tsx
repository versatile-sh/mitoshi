import { memo, type KeyboardEvent } from 'react'
import type { Side } from '../../lib/board'
import { Button } from '../../ui'
import { dragPane } from './drag'
import { PaneMenu, removePane, reorder } from './PaneMenu'
import { saidOfDrop, saidOfSize, saidOfStep } from './say'
import { redraft } from './session'
import type { Stage } from './stage'
import { notched, steppedTo } from './steps'

export const EDIT_HELP = 'board-edit-help'

const sideOf: Readonly<Record<string, Side>> = {
  ArrowLeft: 'left',
  ArrowRight: 'right',
  ArrowUp: 'top',
  ArrowDown: 'bottom',
}

const step = (id: string, side: Side): void =>
  redraft(
    (root) => steppedTo(root, id, side),
    (after, before) => saidOfStep(before, after, id, side),
  )

const notch = (stage: Stage, id: string, side: Side): void =>
  redraft(
    (root) =>
      notched(
        root,
        id,
        side === 'left' || side === 'right' ? 'row' : 'column',
        side === 'right' || side === 'bottom',
        stage.laid(),
      ),
    (after) => saidOfSize(stage, after, id),
  )

type EditLayerProps = {
  id: string
  title: string
  repo: string | undefined
  isHidden: boolean
  isEverywhere: boolean
  stage: Stage
  isFolded: boolean
  oneColumn: boolean
}

/** Lies over a panel while the board is edited: the panel is carried by it, moves and grows with the arrow keys, and has its own menu there. */
export const EditLayer = memo(function EditLayer({
  id,
  title,
  repo,
  isHidden,
  isEverywhere,
  stage,
  isFolded,
  oneColumn,
}: EditLayerProps) {
  const onKeyDown = (e: KeyboardEvent): void => {
    if (e.key === 'Delete' || e.key === 'Backspace') {
      e.preventDefault()
      removePane(id)
      return
    }
    const side = sideOf[e.key]
    if (!side) return
    e.preventDefault()
    if (!oneColumn) {
      if (e.shiftKey) notch(stage, id, side)
      else step(id, side)
    } else if (side === 'top' || side === 'bottom') reorder(id, title, side === 'bottom')
  }
  return (
    <>
      <button
        type="button"
        className="board-grip"
        data-pane={id}
        aria-label={title}
        aria-roledescription="movable panel"
        aria-describedby={EDIT_HELP}
        onKeyDown={onKeyDown}
        onPointerDown={(e) => {
          if (oneColumn || e.button !== 0) return
          dragPane(e, {
            stage,
            id,
            onDrop: (root, drop) =>
              redraft(
                () => root,
                (_, before) => saidOfDrop(before, id, drop),
              ),
          })
        }}
      />
      <span className="board-edit-tools">
        {oneColumn ? (
          <>
            <Button
              variant="ghost"
              icon="arrow-up"
              aria-label={`Move ${title} up`}
              onClick={() => reorder(id, title, false)}
            />
            <Button
              variant="ghost"
              icon="arrow-down"
              aria-label={`Move ${title} down`}
              onClick={() => reorder(id, title, true)}
            />
          </>
        ) : null}
        <PaneMenu
          id={id}
          title={title}
          repo={repo}
          isHidden={isHidden}
          isEverywhere={isEverywhere}
          stage={stage}
          isFolded={isFolded}
          oneColumn={oneColumn}
        />
      </span>
    </>
  )
})
