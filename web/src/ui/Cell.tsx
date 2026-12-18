import type { ReactNode } from 'react'

export type CellProps = {
  title: string
  meta?: ReactNode
  actions?: ReactNode
  span?: 'wide' | 'full' | 'narrow'
  children: ReactNode
  id?: string
}

export const Cell = ({ title, meta, actions, span = 'narrow', children, id }: CellProps) => (
  <section className={`cell cell-${span}`} aria-labelledby={id ? `${id}-title` : undefined}>
    <header className="cell-head">
      <h2 className="cell-title" id={id ? `${id}-title` : undefined}>
        {title}
      </h2>
      {meta ? <span className="cell-meta">{meta}</span> : null}
      {actions ? <span className="cell-actions">{actions}</span> : null}
    </header>
    <div className="cell-body">{children}</div>
  </section>
)
