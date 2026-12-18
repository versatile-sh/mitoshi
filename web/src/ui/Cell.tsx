import type { ReactNode } from 'react'
import { Icon } from './Icon'
import { PanelMenu } from './PanelMenu'
import { Tip } from './Tip'

export type CellProps = {
  title: string
  meta?: ReactNode
  actions?: ReactNode
  info?: string
  data?: unknown
  span?: 'wide' | 'full' | 'narrow'
  children: ReactNode
  id?: string
}

export const Cell = ({ title, meta, actions, info, data, span = 'narrow', children, id }: CellProps) => (
  <section className={`cell cell-${span}`} aria-labelledby={id ? `${id}-title` : undefined}>
    <header className="cell-head">
      <h2 className="cell-title" id={id ? `${id}-title` : undefined}>
        {title}
      </h2>
      {info ? (
        <Tip tip={info}>
          <Icon name="info" size={14} />
          <span className="visually-hidden">About {title}</span>
        </Tip>
      ) : null}
      {meta ? <span className="cell-meta">{meta}</span> : null}
      {actions ? <span className="cell-actions">{actions}</span> : null}
      {id ? (
        <PanelMenu id={id} title={title} data={data}>
          {children}
        </PanelMenu>
      ) : null}
    </header>
    <div className="cell-body">{children}</div>
  </section>
)
