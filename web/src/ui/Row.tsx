import { useId, useState, type ReactNode } from 'react'
import { Icon } from './Icon'

export type RowProps = { title: string; meta?: ReactNode; defaultOpen?: boolean; children: ReactNode }

export const Row = ({ title, meta, defaultOpen = true, children }: RowProps) => {
  const [open, setOpen] = useState(defaultOpen)
  const bodyId = useId()
  return (
    <section className="panel-row" aria-label={title}>
      <button
        type="button"
        className="panel-row-head"
        aria-expanded={open}
        aria-controls={bodyId}
        onClick={() => setOpen((o) => !o)}
      >
        <Icon name={open ? 'chevron-down' : 'chevron-right'} />
        <span className="panel-row-title">{title}</span>
        {meta ? <span className="cell-meta">{meta}</span> : null}
      </button>
      <div id={bodyId} className="panel-row-body" hidden={!open}>
        {children}
      </div>
    </section>
  )
}
