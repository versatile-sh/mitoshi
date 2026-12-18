import { useEffect, useRef, type ReactNode } from 'react'
import { panelParam } from '../lib/panelLink'
import { PanelHead } from './PanelHead'
import { PanelMenu } from './PanelMenu'
import { RunPanelMenu, type PanelTools } from './RunPanelMenu'

export type CellProps = {
  title: string
  meta?: ReactNode
  info?: ReactNode
  actions?: ReactNode
  data?: unknown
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
  data,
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
  const tools = id ? (
    menu ? (
      <RunPanelMenu id={id} title={title} target={ref} tools={menu} />
    ) : (
      <PanelMenu id={id} title={title} data={data}>
        {children}
      </PanelMenu>
    )
  ) : undefined
  return (
    <section
      ref={ref}
      id={id}
      className={`cell cell-${span}${scroll ? ' cell-scroll' : ''}${linked ? ' is-linked' : ''}`}
      aria-labelledby={id ? `${id}-title` : undefined}
    >
      <PanelHead id={id} title={title} info={info} meta={meta} actions={actions} menu={tools} />
      <div className="cell-body">{children}</div>
    </section>
  )
}
