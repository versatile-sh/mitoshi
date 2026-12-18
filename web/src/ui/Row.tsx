import { useId, useState, type ReactNode } from 'react'
import { Icon } from './Icon'

export type RowProps = {
  title: string
  count?: number | undefined
  hint?: string | undefined
  defaultOpen?: boolean
  children: ReactNode
}

export const Row = ({ title, count, hint, defaultOpen = true, children }: RowProps) => {
  const [open, setOpen] = useState(defaultOpen)
  const body = useId()
  return (
    <section className={`row${open ? '' : ' is-closed'}`}>
      <h2 className="row-title">
        <button type="button" aria-expanded={open} aria-controls={body} onClick={() => setOpen((v) => !v)}>
          <Icon name="chevron" size={14} className="row-chevron" />
          <span>{title}</span>
          {count ? <span className="row-count mono">{count}</span> : null}
          {hint ? <span className="row-hint">{hint}</span> : null}
        </button>
      </h2>
      <div id={body} className="row-body" hidden={!open}>
        {children}
      </div>
    </section>
  )
}
