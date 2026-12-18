import { useEffect, useRef, type ReactNode } from 'react'
import { panelParam } from '../lib/panelLink'
import { PanelHead } from './PanelHead'
import { PanelMenu, type PanelTools } from './PanelMenu'

export type CellProps = {
  title: string
  meta?: ReactNode
  info?: ReactNode
  actions?: ReactNode
  menu?: PanelTools
  span?: 'wide' | 'full' | 'narrow'
  scroll?: boolean
  children: ReactNode
  id?: string
}

export const Cell = ({
  title,
  meta,
  info,
  actions,
  menu,
  span = 'narrow',
  scroll,
  children,
  id,
}: CellProps) => {
  const ref = useRef<HTMLElement>(null)
  const linked = id !== undefined && panelParam() === id
  useEffect(() => {
    if (linked) ref.current?.scrollIntoView({ block: 'nearest' })
  }, [linked])
  return (
    <section
      ref={ref}
      id={id}
      className={`cell cell-${span}${scroll ? ' cell-scroll' : ''}${linked ? ' is-linked' : ''}`}
      aria-labelledby={id ? `${id}-title` : undefined}
    >
      <PanelHead
        id={id}
        title={title}
        info={info}
        meta={meta}
        actions={actions}
        menu={id && menu ? <PanelMenu id={id} title={title} target={ref} tools={menu} /> : undefined}
      />
      <div className="cell-body">{children}</div>
    </section>
  )
}
