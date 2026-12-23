import { memo, type ReactNode } from 'react'
import { usePlace } from '../../app/route'
import { roomFor, useFirstRows } from '../../lib/firstRows'
import { RouteLink, Tooltip } from '../../ui'
import { OPEN } from './pick'
import { editPlace } from './usePlaceQuery'
import './pick.css'

/** One row: its title on two lines at most, what else to know under it, a mark at its start and its figures at its end. */
export type PickItem = {
  key: string
  title: string
  about?: string | undefined
  note?: string | undefined
  mark: ReactNode
  figures: ReactNode
}

export type PickListProps = { label: string; items: readonly PickItem[]; picked: string | undefined }

const isCut = (el: HTMLElement): boolean => el.scrollHeight > el.clientHeight + 1

const itemKey = (item: PickItem): string => item.key

const Row = memo(({ item, picked, to }: { item: PickItem; picked: boolean; to: string }) => (
  <li className={picked ? 'is-picked' : undefined}>
    <Tooltip title={item.title} description={item.about}>
      {({ onPointerEnter, ...bind }) => (
        <RouteLink
          {...bind}
          onPointerEnter={(e) => {
            if (item.about || isCut(e.currentTarget)) onPointerEnter(e)
          }}
          className="pick-name row-link"
          to={to}
          current={picked}
        >
          {item.title}
        </RouteLink>
      )}
    </Tooltip>
    {item.note ? <span className="pick-note clip">{item.note}</span> : null}
    <span className="pick-foot">
      {item.mark}
      <span className="pick-figures">{item.figures}</span>
    </span>
  </li>
))
Row.displayName = 'PickRow'

/** A list whose rows open in the panel beside it. Each row is a link, so the address keeps the choice and a new tab opens on it. Hand in the same `items` while nothing changed. */
export const PickList = ({ label, items, picked }: PickListProps) => {
  const hash = usePlace()
  const { rows, waiting } = useFirstRows(items, itemKey)
  return (
    <ul className="pick-list" aria-label={label} style={roomFor(waiting)}>
      {rows.map((item) => (
        <Row
          key={item.key}
          item={item}
          picked={item.key === picked}
          to={editPlace(hash, (q) => q.set(OPEN, item.key))}
        />
      ))}
    </ul>
  )
}
