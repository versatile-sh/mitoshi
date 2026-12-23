import type { ReactNode } from 'react'
import { useMedia } from '../../lib/media'
import { Cell, Drawer, DrawerHead, Note } from '../../ui'
import { STACKED } from '../run/Detail'
import { settingControl, settingRow } from '../settings/settingAnchor'
import { SheetForm } from '../settings/Sheet'

export type SideProps = {
  title: string
  sub?: ReactNode
  /** The bar that saves, which stays in view while the rows scroll. */
  foot?: ReactNode
  /** True once a person picked it: where there is no room for two columns it covers the list only then. */
  picked: boolean
  /** Why nothing in it can be changed; the page says it too, but a sheet covers the page. */
  locked?: string
  /** The row whose control takes the focus, for a form that a person asked for. */
  first?: string | undefined
  onClose: () => void
  onSave?: (() => void) | undefined
  children: ReactNode
}

const firstBox = (first: string | undefined) => () =>
  first && matchMedia('(pointer: fine)').matches ? settingControl(settingRow(first)) : null

/** What is open of a list: a panel beside it, or a sheet over it where the window has room for one column. */
export const Side = ({
  title,
  sub,
  foot,
  picked,
  locked = '',
  first,
  onClose,
  onSave,
  children,
}: SideProps) =>
  useMedia(STACKED) ? (
    <Drawer
      open={picked}
      onClose={onClose}
      label={title}
      side="end"
      className="al-sheet"
      initialFocus={firstBox(first)}
    >
      <SheetForm className="is-side drawer-frame" locked={locked} onSave={onSave}>
        <DrawerHead title={title} sub={sub} onClose={onClose} />
        <div className="drawer-body">
          {locked ? (
            <div className="al-why">
              <Note icon="info">{locked}</Note>
            </div>
          ) : null}
          {children}
        </div>
        {foot}
      </SheetForm>
    </Drawer>
  ) : (
    <SheetForm className="is-side" locked={locked} first={first} onSave={onSave}>
      <Cell size="fill" title={title} meta={sub}>
        {children}
      </Cell>
      {foot}
    </SheetForm>
  )
