import type { ReactNode } from 'react'
import { useMedia } from '../../lib/media'
import { Button, Cell, Drawer, DrawerHead } from '../../ui'
import './detail-sheet.css'

/** Below this window width the panels of a page are stacked, so an answer beside a list would open out of sight. */
export const STACKED = '(width < 56.5rem)'

export type DetailProps = {
  id: string
  title: string
  meta?: ReactNode
  views?: ReactNode
  tools?: ReactNode
  actions?: ReactNode
  data?: unknown
  picked: boolean
  closes?: boolean
  onClose: () => void
  children: ReactNode
}

/** The open item of a list: a panel beside the list, or a sheet over it once the reader picked it in a window that stacks its panels. `views` switches what it shows and stays in its head, in a sheet on a line with the `tools`; `closes` is for a list that can stand alone: a button that closes the panel takes the place of its menu. */
export const Detail = ({
  id,
  title,
  meta,
  views,
  tools,
  actions,
  data,
  picked,
  closes = false,
  onClose,
  children,
}: DetailProps) =>
  useMedia(STACKED) ? (
    <Drawer open={picked} onClose={onClose} label={title} side="end" className="run-sheet">
      <div className="drawer-frame">
        <DrawerHead title={title} sub={meta} actions={views ? undefined : tools} onClose={onClose} />
        {views ? (
          <div className="sheet-views">
            {views}
            {tools ? <div className="sheet-tools">{tools}</div> : null}
          </div>
        ) : null}
        <div className="drawer-body">
          {children}
          {actions ? <div className="sheet-actions">{actions}</div> : null}
        </div>
      </div>
    </Drawer>
  ) : (
    <Cell
      {...(closes ? {} : { id, menu: { data } })}
      size="fill"
      title={title}
      meta={meta}
      actions={
        <>
          {views}
          {actions}
          {tools}
          {closes ? (
            <Button variant="ghost" icon="x" aria-label={`Close ${title}`} onClick={onClose} />
          ) : null}
        </>
      }
    >
      {children}
    </Cell>
  )
