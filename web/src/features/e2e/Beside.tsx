import { Fragment, useEffect, type ReactNode } from 'react'
import { useMedia } from '../../lib/media'
import { Drawer } from '../../ui'
import './opened.css'

const BESIDE = '(min-width: 72rem)'

/** Whether the window has room for what is open beside its list; in a narrower one it lies over the list. */
export const useBeside = (): boolean => useMedia(BESIDE)

type BesideProps = {
  id: string
  label: string
  view: string
  flat?: boolean
  beside: boolean
  list: ReactNode
  opened: ReactNode
  openId: string | undefined
  openLabel: string
  name: string
  asked: boolean
  onClose: () => void
  className?: string
}

/** A list with what is open beside it, or over it when not `beside`; each side scrolls by itself. `asked` says that the address names what is open: only then a narrow window opens it, and only then the list moves to its row. */
export const Beside = ({
  id,
  label,
  view,
  flat = false,
  beside,
  list,
  opened,
  openId,
  openLabel,
  name,
  asked,
  onClose,
  className = '',
}: BesideProps) => {
  const open = opened !== null && opened !== undefined
  const shown = beside && open
  const sought = shown && asked ? openId : undefined
  useEffect(
    function bringAskedRowInSight() {
      if (sought === undefined) return
      document.getElementById(id)?.querySelector('.is-open')?.scrollIntoView({ block: 'nearest' })
    },
    [id, sought],
  )
  return (
    <>
      <div
        className={['panel-frame e2e-split', shown ? 'has-test' : '', className].filter(Boolean).join(' ')}
      >
        <section id={id} className="cell" data-panel-size="fill" aria-label={label}>
          <div className={flat ? 'cell-body' : 'cell-body e2e-list'}>
            <Fragment key={view}>{list}</Fragment>
          </div>
        </section>
        {shown ? (
          <section className="cell" data-panel-size="fill" aria-label={openLabel}>
            {opened}
          </section>
        ) : null}
      </div>
      {beside ? null : (
        <Drawer open={open && asked} onClose={onClose} label={name} side="end" className="e2e-drawer">
          <div className="drawer-frame">{opened}</div>
        </Drawer>
      )}
    </>
  )
}
