import { Fragment, useRef, type ReactNode } from 'react'
import { useMedia } from '../../lib/media'
import { Drawer, Skeleton, useOpenRow } from '../../ui'
import './opened.css'

const BESIDE = '(min-width: 72rem)'

/** Whether the window has room for what is open beside its list; in a narrower one it lies over the list. */
export const useBeside = (): boolean => useMedia(BESIDE)

/** The place of what a list opens while its answer is on the way. */
export const OpenedWaiting = () => (
  <div className="e2e-one">
    <div className="e2e-one-body is-waiting">
      <Skeleton lines={8} />
    </div>
  </div>
)

type FirstAnswerProps = { label: string; failed?: ReactNode; className?: string }

/** The places of a list and of what it opens before the first answer, so that nothing moves when it comes; `failed` has the whole width. */
export const FirstAnswer = ({ label, failed, className = '' }: FirstAnswerProps) => {
  const shown = useBeside() && !failed
  return (
    <div className={['panel-frame e2e-split', shown ? 'has-test' : '', className].filter(Boolean).join(' ')}>
      <section className="cell" data-panel-size="fill" aria-label={label}>
        <div className="cell-body">{failed ?? <Skeleton lines={12} />}</div>
      </section>
      {shown ? (
        <div className="cell" data-panel-size="fill">
          <OpenedWaiting />
        </div>
      ) : null}
    </div>
  )
}

type BesideProps = {
  id: string
  label: string
  view: string
  flat?: boolean
  busy?: boolean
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

/** A list with what is open beside it, or over it when not `beside`; each side scrolls by itself. `asked` says that the address names what is open: only then a narrow window opens it, and only then the list moves to its row, unless the reader pressed it there or came back. */
export const Beside = ({
  id,
  label,
  view,
  flat = false,
  busy = false,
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
  const rows = useRef<HTMLElement>(null)
  useOpenRow(rows, shown && asked ? openId : undefined)
  return (
    <>
      <div
        className={['panel-frame e2e-split', shown ? 'has-test' : '', className].filter(Boolean).join(' ')}
      >
        <section
          ref={rows}
          id={id}
          className={busy ? 'cell is-busy' : 'cell'}
          data-panel-size="fill"
          aria-label={label}
        >
          <div className={flat ? 'cell-body' : 'cell-body e2e-list'}>
            <Fragment key={view}>{list}</Fragment>
          </div>
        </section>
        {shown ? (
          <section id={`${id}-open`} className="cell" data-panel-size="fill" aria-label={openLabel}>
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
