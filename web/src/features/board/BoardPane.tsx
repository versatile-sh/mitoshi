import { Activity, memo, useMemo, useState } from 'react'
import { folded, type Node } from '../../lib/board'
import { nameOf } from '../../lib/repo'
import { Button, Icon, PanelPlaceProvider, Tooltip, type PanelAction, type PanelPlace } from '../../ui'
import { EditLayer } from './EditLayer'
import { onlyOf, usePanel } from './known'
import { PanelBody } from './PanelBody'
import type { Stage } from './stage'
import { placeId, setWhole } from './whole'

export type Change = (next: (root: Node) => Node) => void

type BoardPaneProps = {
  id: string
  panel: string
  repo: string | undefined
  isHidden: boolean
  stage: Stage
  isFolded: boolean
  isWhole: boolean
  isCovered: boolean
  isAlone: boolean
  isEdited: boolean
  oneColumn: boolean
  change: Change
}

const HEAD = '.cell-head, .stat-head'
const CONTROL = 'a, button, input, [role="tablist"], [role="radiogroup"]'

const isOnHead = (at: EventTarget): boolean =>
  at instanceof Element && at.closest(HEAD) !== null && at.closest(CONTROL) === null

/** One panel in its place. Minimised it is a bar that opens it again; maximised it covers the board; and while nobody can see its content, the content asks for nothing. While the board is edited the content rests under a layer that carries the panel. */
export const BoardPane = memo(function BoardPane({
  id,
  panel,
  repo,
  isHidden,
  stage,
  isFolded,
  isWhole,
  isCovered,
  isAlone,
  isEdited,
  oneColumn,
  change,
}: BoardPaneProps) {
  const [keep] = useState(() => stage.keep(id))
  const info = usePanel(panel)
  const title = info?.title ?? panel
  const held = info?.everywhere ? undefined : repo
  const hasTools = !oneColumn && (isWhole || info?.shape !== 'figure')
  const actions = useMemo<PanelAction[]>(() => {
    const whole: PanelAction = isWhole
      ? { label: 'Restore', icon: 'fit', run: () => setWhole(null) }
      : { label: 'Maximise', icon: 'expand', run: () => setWhole(id) }
    const fold: PanelAction = {
      label: 'Minimise',
      icon: 'minus',
      run: () => {
        if (isWhole) setWhole(null)
        change((root) => folded(root, id, true))
      },
    }
    return oneColumn ? [fold] : [whole, fold]
  }, [id, isWhole, oneColumn, change])
  const place = useMemo<PanelPlace>(
    () => ({
      id: placeId(id),
      only: onlyOf(panel),
      title: info?.titled ? undefined : info?.title,
      about: held,
      actions,
    }),
    [id, panel, info, held, actions],
  )
  return (
    <div
      ref={keep}
      className="board-pane"
      data-shape={info?.shape}
      data-tools={hasTools ? '' : undefined}
      data-folded={isFolded ? '' : undefined}
      data-whole={isWhole ? '' : undefined}
      data-alone={isAlone ? '' : undefined}
      onDoubleClick={(e) => {
        if (!oneColumn && isOnHead(e.target)) setWhole(isWhole ? null : id)
      }}
    >
      {isFolded ? (
        <Tooltip title={title} placement="right" whenCut>
          {(bind) => (
            <button
              {...bind}
              type="button"
              className="board-bar"
              aria-label={`Open ${title}${held ? ` of ${held}` : ''}`}
              inert={isEdited}
              onClick={() => change((root) => folded(root, id, false))}
            >
              <span className="board-bar-title clip">{title}</span>
              {held ? <span className="board-bar-repo">{nameOf(held)}</span> : null}
              <Icon name="plus" />
            </button>
          )}
        </Tooltip>
      ) : null}
      <Activity mode={isFolded || isCovered ? 'hidden' : 'visible'}>
        <div className="board-content" inert={isEdited}>
          <PanelPlaceProvider value={place}>
            <PanelBody panel={panel} repo={repo} isHidden={isHidden} />
          </PanelPlaceProvider>
        </div>
        {hasTools && !isEdited ? (
          <span className="board-pane-tools">
            {actions.map((a, i) => (
              <Button
                key={i}
                variant="ghost"
                icon={a.icon}
                aria-label={`${a.label} ${title}`}
                tabIndex={-1}
                onClick={a.run}
              />
            ))}
          </span>
        ) : null}
      </Activity>
      {isEdited ? (
        <EditLayer
          id={id}
          title={title}
          repo={repo}
          isHidden={isHidden}
          isEverywhere={info?.everywhere ?? false}
          stage={stage}
          isFolded={isFolded}
          oneColumn={oneColumn}
        />
      ) : null}
    </div>
  )
})
