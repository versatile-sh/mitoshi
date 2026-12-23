import { isAlike } from '../../lib/board'
import { Button, Icon, Tip, Tooltip } from '../../ui'
import type { PanelSpec } from '../overview/types'
import { Gallery } from './Gallery'
import { useHomeBoard } from './home'
import { replaceDraft, showGallery, undoDraft, useDraft } from './session'

const HOW =
  'Drag a panel to the side of another one or to an edge, and drag the line between two to share their room. With the keyboard, arrows move a panel, Shift and an arrow resize it, Delete removes it and Ctrl Z undoes.'

/** What changes a dashboard while it is edited: a gallery to add from, one step back, and back to the dashboard that everybody gets. */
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
      <Tip tip={HOW} placement="below">
        <Icon name="info" label="How to edit" />
      </Tip>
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
      <Button
        disabled={draft.root !== null && isAlike(draft.root, standard)}
        onClick={() =>
          replaceDraft(
            () => standard,
            () => 'Back to the default dashboard',
          )
        }
      >
        Back to the default
      </Button>
      <Gallery open={draft.isAdding} onClose={() => showGallery(false)} root={draft.root} said={draft.said} />
    </div>
  )
}
