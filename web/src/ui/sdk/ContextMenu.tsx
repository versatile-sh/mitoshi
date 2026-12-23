import { Fragment, useEffect, useId, useState } from 'react'
import {
  createMenuController,
  Menu,
  MenuContent,
  MenuGroup,
  MenuItem,
  MenuSeparator,
} from '@ui-sdk/react/menu'
import type { ContextMenuItem, ContextMenuPlace, ContextMenuProps } from '../ContextMenu'
import { Icon } from '../Icon'
import { useKept } from '../useKept'
import './sdk.css'

const DONE_MS = 650
const EDGE = 8
const POINTER = 2
const FINGER = 16
const GAP = 4

const pause = (ms: number): Promise<void> => new Promise((resolve) => setTimeout(resolve, ms))

const why = (error: unknown): string =>
  error instanceof Error && error.message ? error.message : 'This did not work'

const around = ({ at, from }: ContextMenuPlace) => {
  if (!at) return from
  const reach = at.touch ? FINGER : POINTER
  return { getBoundingClientRect: () => new DOMRect(at.x - reach, at.y - reach, 2 * reach, 2 * reach) }
}

type FaceProps = { item: ContextMenuItem; done: boolean; error: unknown }

const Face = ({ item, done, error }: FaceProps) => {
  const failed = error !== undefined && error !== null
  return (
    <>
      <Icon name={done ? 'check' : failed ? 'alert' : item.icon} />
      <span className="menu-item-label">{done ? item.done : failed ? why(error) : item.label}</span>
    </>
  )
}

type ItemProps = { item: ContextMenuItem; done: boolean; note: string | undefined }

const Item = ({ item, done, note }: ItemProps) => (
  <MenuItem
    value={item.id}
    label={item.label}
    {...(item.disabled ? { disabled: true, 'aria-describedby': note } : {})}
    {...(item.to ? { render: <a href={item.to} target="_blank" rel="noreferrer noopener" /> } : {})}
  >
    {({ error }: { error: unknown }) => <Face item={item} done={done} error={error} />}
  </MenuItem>
)

export const ContextMenu = ({ open, place, label, groups, onAct, onClose }: ContextMenuProps) => {
  const [menu] = useState(() => createMenuController())
  const [done, setDone] = useState<string | null>(null)
  const [said, say] = useState('')
  const shown = useKept(open, { label, groups })
  const noteId = useId()

  useEffect(
    function openWhereAsked() {
      if (!open || !place) return undefined
      void menu.open({ anchor: around(place), focus: place.at ? 'popup' : 'first' })
      return () => void menu.close()
    },
    [menu, open, place],
  )

  const act = (id: string): Promise<void> | undefined => {
    const work = onAct(id)
    if (!(work instanceof Promise)) return undefined
    const item = groups.flatMap((g) => g.items).find((i) => i.id === id)
    say('')
    return work.then(
      () => {
        setDone(id)
        say(item?.done ?? '')
        return item?.done ? pause(DONE_MS) : undefined
      },
      (error: unknown) => {
        say(why(error))
        throw error
      },
    )
  }

  return (
    <>
      <Menu
        controller={menu}
        onAction={act}
        onOpenChange={(next, details) => {
          if (next) setDone(null)
          else if (details.reason !== 'imperative') onClose()
        }}
      >
        <MenuContent
          className="context-menu"
          aria-label={shown.label}
          side="bottom"
          align="start"
          sideOffset={place?.at ? 0 : GAP}
          collisionPadding={EDGE}
          finalFocus={() => (place?.from instanceof HTMLElement ? place.from : null)}
        >
          {shown.groups.map((group, i) => (
            <Fragment key={group.items[0]?.id ?? i}>
              {i > 0 ? <MenuSeparator /> : null}
              <MenuGroup>
                {group.items.map((item) => (
                  <Item
                    key={item.id}
                    item={item}
                    done={done === item.id && item.done !== undefined}
                    note={group.note ? `${noteId}-${i}` : undefined}
                  />
                ))}
                {group.note ? (
                  <p id={`${noteId}-${i}`} className="context-menu-note">
                    {group.note}
                  </p>
                ) : null}
              </MenuGroup>
            </Fragment>
          ))}
        </MenuContent>
      </Menu>
      <span className="visually-hidden" role="status">
        {said}
      </span>
    </>
  )
}
