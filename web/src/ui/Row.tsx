import { useId, useState, type ReactNode } from 'react'
import { Collapse } from './Collapse'
import { Icon } from './Icon'

export type RowProps = {
  title: string
  meta?: ReactNode
  count?: number | undefined
  hint?: string | undefined
  defaultOpen?: boolean
  fill?: boolean
  children: ReactNode
}

/** A collapsible band of panels under a title; with `fill` it takes the height its page has left. */
export const Row = ({ title, meta, count, hint, defaultOpen = true, fill = false, children }: RowProps) => {
  const [open, setOpen] = useState(defaultOpen)
  const bodyId = useId()
  return (
    <section className={fill ? 'panel-row is-fill' : 'panel-row'} aria-label={title}>
      <button
        type="button"
        className="panel-row-head"
        aria-expanded={open}
        aria-controls={bodyId}
        onClick={() => setOpen((o) => !o)}
      >
        <Icon name="chevron-down" className={open ? 'row-caret' : 'row-caret is-closed'} />
        <span className="panel-row-title">{title}</span>
        {count ? <span className="row-count mono">{count}</span> : null}
        {hint ? <span className="row-hint">{hint}</span> : null}
        {meta ? <span className="cell-meta">{meta}</span> : null}
      </button>
      <Collapse open={open} id={bodyId}>
        <div className="panel-row-body">{children}</div>
      </Collapse>
    </section>
  )
}
