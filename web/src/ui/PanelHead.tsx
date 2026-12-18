import type { ReactNode } from 'react'
import { Icon } from './Icon'
import { Tip } from './Tip'

export type PanelHeadProps = {
  id?: string | undefined
  title: string
  info?: ReactNode
  meta?: ReactNode
  actions?: ReactNode
  menu?: ReactNode
  variant?: 'cell' | 'stat'
}

export const PanelHead = ({ id, title, info, meta, actions, menu, variant = 'cell' }: PanelHeadProps) => {
  const Title = variant === 'stat' ? 'h3' : 'h2'
  return (
    <header className={variant === 'stat' ? 'stat-head' : 'cell-head'}>
      <Title className={variant === 'stat' ? 'stat-title' : 'cell-title'} id={id ? `${id}-title` : undefined}>
        {title}
      </Title>
      {info ? (
        <Tip tip={info} placement="below" align="start">
          <Icon name="info" size={14} label={`About ${title}`} />
        </Tip>
      ) : null}
      {meta ? <span className="cell-meta">{meta}</span> : null}
      {actions || menu ? (
        <span className="cell-actions">
          {actions}
          {menu}
        </span>
      ) : null}
    </header>
  )
}
