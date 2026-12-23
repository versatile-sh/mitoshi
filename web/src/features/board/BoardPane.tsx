import { Activity, memo, useMemo, useState } from 'react'
import { folded, type Node } from '../../lib/board'
import { nameOf } from '../../lib/repo'
import { Button, Icon, PanelPlaceProvider, Tooltip, type PanelAction, type PanelPlace } from '../../ui'
import { panelOf } from './catalog'
import { PanelBody } from './PanelBody'
import type { Stage } from './stage'

export type Change = (next: (root: Node) => Node) => void

type BoardPaneProps = {
  id: string
  panel: string
  repo: string | undefined
  stage: Stage
  isFolded: boolean
  isWhole: boolean
  isCovered: boolean
  isAlone: boolean
  oneColumn: boolean
  onWhole: (id: string | null) => void
  change: Change
}

const HEAD = '.cell-head, .stat-head'
const CONTROL = 'a, button, input, [role="tablist"], [role="radiogroup"]'

const isOnHead = (at: EventTarget): boolean =>
  at instanceof Element && at.closest(HEAD) !== null && at.closest(CONTROL) === null

/** One panel in its place. Minimised it is a bar that opens it again; maximised it covers the board; and while nobody can see its content, the content asks for nothing. */
export const BoardPane = memo(function BoardPane({
  id,
  panel,
  repo,
  stage,
  isFolded,
  isWhole,
  isCovered,
  isAlone,
  oneColumn,
  onWhole,
  change,
}: BoardPaneProps) {
  const [keep] = useState(() => stage.keep(id))
  const title = panelOf(panel)?.title ?? panel
  const draws = panelOf(panel)?.draws
  const actions = useMemo<PanelAction[]>(() => {
    const whole: PanelAction = isWhole
      ? { label: 'Restore', icon: 'fit', run: () => onWhole(null) }
      : { label: 'Maximise', icon: 'expand', run: () => onWhole(id) }
    const fold: PanelAction = {
      label: 'Minimise',
      icon: 'minus',
      run: () => {
        onWhole(null)
        change((root) => folded(root, id, true))
      },
    }
    return oneColumn ? [fold] : [whole, fold]
  }, [id, isWhole, oneColumn, onWhole, change])
  const place = useMemo<PanelPlace>(
    () => ({ id: `pane-${id}`, only: draws, about: repo, actions }),
    [id, draws, repo, actions],
  )
  return (
    <div
      ref={keep}
      className="board-pane"
      data-shape={panelOf(panel)?.shape}
      data-folded={isFolded ? '' : undefined}
      data-whole={isWhole ? '' : undefined}
      data-alone={isAlone ? '' : undefined}
      onDoubleClick={(e) => {
        if (!oneColumn && isOnHead(e.target)) onWhole(isWhole ? null : id)
      }}
    >
      {isFolded ? (
        <Tooltip title={title} placement="right" whenCut>
          {(bind) => (
            <button
              {...bind}
              type="button"
              className="board-bar"
              aria-label={`Open ${title}${repo ? ` of ${repo}` : ''}`}
              onClick={() => change((root) => folded(root, id, false))}
            >
              <span className="board-bar-title clip">{title}</span>
              {repo ? <span className="board-bar-repo">{nameOf(repo)}</span> : null}
              <Icon name="plus" />
            </button>
          )}
        </Tooltip>
      ) : null}
      <Activity mode={isFolded || isCovered ? 'hidden' : 'visible'}>
        <div className="board-content">
          <PanelPlaceProvider value={place}>
            <PanelBody panel={panel} repo={repo} />
          </PanelPlaceProvider>
        </div>
        {oneColumn ? null : (
          <span className="board-pane-tools">
            {actions.map((a) => (
              <Button
                key={a.label}
                variant="ghost"
                icon={a.icon}
                aria-label={`${a.label} ${title}`}
                tabIndex={-1}
                onClick={a.run}
              />
            ))}
          </span>
        )}
      </Activity>
    </div>
  )
})
