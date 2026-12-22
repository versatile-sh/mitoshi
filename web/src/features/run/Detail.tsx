import type { ReactNode } from 'react'
import { useMedia } from '../../lib/media'
import { Cell, Drawer, DrawerHead } from '../../ui'
import './detail-sheet.css'

/** Below this window width the panels of a page are stacked, so an answer beside a list would open out of sight. */
export const STACKED = '(width < 56.5rem)'

export type DetailProps = {
  id: string
  title: string
  meta?: ReactNode
  actions?: ReactNode
  data?: unknown
  picked: boolean
  onClose: () => void
  children: ReactNode
}

/** The open item of a list: a panel beside the list, or a sheet over it once the reader picked it in a window that stacks its panels. */
export const Detail = ({ id, title, meta, actions, data, picked, onClose, children }: DetailProps) =>
  useMedia(STACKED) ? (
    <Drawer open={picked} onClose={onClose} label={title} side="end" className="run-sheet">
      <div className="drawer-frame">
        <DrawerHead title={title} sub={meta} onClose={onClose} />
        <div className="drawer-body">
          {children}
          {actions ? <div className="sheet-actions">{actions}</div> : null}
        </div>
      </div>
    </Drawer>
  ) : (
    <Cell id={id} size="fill" title={title} meta={meta} actions={actions} menu={{ data }}>
      {children}
    </Cell>
  )
