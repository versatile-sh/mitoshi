import { isAlike } from '../../lib/board'
import { Button, Icon, Menu, MenuItem, Popover, Tooltip } from '../../ui'
import type { PanelSpec } from '../overview/types'
import { Gallery } from './Gallery'
import { useHomeBoards } from './home'
import { isFigure } from './known'
import { STANDARD } from './open'
import { replaceDraft, showGallery, undoDraft } from './session'

/** What changes a dashboard while it is edited: a gallery to add from, one step back, and a menu with the dashboard that everybody gets and with how to edit. */
export const EditTools = ({ panels }: { panels: readonly PanelSpec[] }) => {
  const { id, standard, draft } = useHomeBoards(panels)
  if (!draft) return null
  const isStandard = id === STANDARD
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
          <>
            <Menu label="Change the whole dashboard">
              <MenuItem
                icon="grid"
                disabled={draft.root !== null && isAlike(draft.root, standard, isFigure)}
                onSelect={() => {
                  close()
                  replaceDraft(
                    () => standard,
                    () => (isStandard ? 'Back to the default dashboard' : 'Filled with the default panels'),
                  )
                }}
              >
                {isStandard ? 'Back to the default' : 'Fill with the default panels'}
              </MenuItem>
            </Menu>
            <div className="board-form board-notes board-how">
              <p className="board-form-note">
                Drag a panel to the side of another one or to an edge, and a line to share the room of two.
              </p>
              <p className="board-form-note">
                With the keyboard, arrows move a panel, Shift and an arrow resize it, Delete removes it and
                Ctrl Z undoes.
              </p>
            </div>
          </>
        )}
      </Popover>
      <Gallery open={draft.isAdding} onClose={() => showGallery(false)} root={draft.root} said={draft.said} />
    </div>
  )
}
