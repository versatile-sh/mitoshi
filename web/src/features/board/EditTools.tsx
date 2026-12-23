import { isAlike } from '../../lib/board'
import { Button, Icon, Menu, MenuItem, Popover, Tooltip } from '../../ui'
import type { PanelSpec } from '../overview/types'
import { Gallery } from './Gallery'
import { useHomeBoard } from './home'
import { replaceDraft, showGallery, undoDraft, useDraft } from './session'

/** What changes a dashboard while it is edited: a gallery to add from, one step back, and a menu with the way back to the dashboard that everybody gets and with how to edit. */
export const EditTools = ({ panels }: { panels: readonly PanelSpec[] }) => {
  const { standard } = useHomeBoard(panels)
  const draft = useDraft()
  if (!draft) return null
  return (
    <div
      className="toolbar board-tools"
      role="group"
      aria-label="Edit the dashboard"
      data-two-rows={draft.hasTwoRows ? '' : undefined}
    >
      <Button icon="plus" onClick={() => showGallery(true)}>
        Add a panel
      </Button>
      <Tooltip title="Undo" placement="below">
        {(bind) => (
          <Button
            {...bind}
            icon="undo"
            aria-label="Undo"
            aria-disabled={draft.past.length === 0}
            onClick={undoDraft}
          />
        )}
      </Tooltip>
      <Popover
        label="More to do with the dashboard"
        trigger={<Icon name="more" size={16} />}
        triggerClassName="btn btn-icon"
        placement="end"
        caret={false}
      >
        {(close) => (
          <div className="board-menu-list">
            <Menu label="Change the whole dashboard">
              <MenuItem
                icon="grid"
                disabled={draft.root !== null && isAlike(draft.root, standard)}
                onSelect={() => {
                  close()
                  replaceDraft(
                    () => standard,
                    () => 'Back to the default dashboard',
                  )
                }}
              >
                Back to the default
              </MenuItem>
            </Menu>
            <div className="board-menu-note board-how">
              <p>
                Drag a panel to the side of another one or to an edge, and a line to share the room of two.
              </p>
              <p>
                With the keyboard, arrows move a panel, Shift and an arrow resize it, Delete removes it and
                Ctrl Z undoes.
              </p>
            </div>
          </div>
        )}
      </Popover>
      <Gallery open={draft.isAdding} onClose={() => showGallery(false)} root={draft.root} said={draft.said} />
    </div>
  )
}
