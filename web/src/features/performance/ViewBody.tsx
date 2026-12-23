import type { ReactNode } from 'react'
import { useRoomForLists } from '../../lib/media'
import { tabIds } from '../../ui'
import { ROOM_ROWS } from '../fleet/room'

/** The entries of the row of views of Performance. */
export type PerformanceView =
  | 'tuning'
  | 'trends'
  | 'queue'
  | 'runners'
  | 'storage'
  | 'waste'
  | 'cost'
  | 'delivery'

type ViewBodyProps = { view: PerformanceView; children: ReactNode }

/** The content of one view of Performance, tied to its tab in the row of views; it fills the screen and its panels scroll inside. */
export const ViewBody = ({ view, children }: ViewBodyProps) => {
  const ids = tabIds('performance', view)
  return (
    <div className="page-body fill-host" role="tabpanel" id={ids.panel} aria-labelledby={ids.tab}>
      {children}
    </div>
  )
}

/** How the panels of a view take their height: from the screen, or from what they hold where the screen is too small. */
export type PanelSize = 'fill' | 'grow'

type ViewRowsProps = { className?: string; children: (size: PanelSize) => ReactNode }

/** A chart over the list it was drawn from, both on one screen; a list too long for its half scrolls in it. */
export const ViewRows = ({ className = '', children }: ViewRowsProps) => {
  const room = useRoomForLists(ROOM_ROWS)
  return (
    <div className={`panel-frame pf-rows ${className}${room ? '' : ' is-whole'}`}>
      {children(room ? 'fill' : 'grow')}
    </div>
  )
}
