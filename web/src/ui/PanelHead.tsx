import type { ReactNode } from 'react'
import { Badge } from './Badge'
import { Icon } from './Icon'
import { RepoName } from './RepoName'
import { RouteLink } from './RouteLink'
import { Tip } from './Tip'
import { Tooltip } from './Tooltip'

export type SeeAll = { to: string; label: string }

export type PanelHeadProps = {
  id?: string | undefined
  title: string
  about?: string | undefined
  info?: ReactNode
  meta?: ReactNode
  metaReserve?: string | undefined
  actions?: ReactNode
  seeAll?: SeeAll | undefined
  menu?: ReactNode
  stale?: boolean
  variant?: 'cell' | 'stat'
}

export const PanelHead = ({
  id,
  title,
  about,
  info,
  meta,
  metaReserve,
  actions,
  seeAll,
  menu,
  stale = false,
  variant = 'cell',
}: PanelHeadProps) => {
  const Title = 'h2'
  return (
    <header className={variant === 'stat' ? 'stat-head' : 'cell-head'}>
      <Tooltip title={title}>
        {({ onPointerEnter, onPointerLeave, 'data-tip': tip }) => (
          <Title
            className={variant === 'stat' ? 'stat-title' : 'cell-title'}
            id={id ? `${id}-title` : undefined}
            onPointerEnter={(e) => {
              if (e.currentTarget.scrollWidth > e.currentTarget.clientWidth) onPointerEnter(e)
            }}
            onPointerLeave={onPointerLeave}
            data-tip={tip}
          >
            {title}
          </Title>
        )}
      </Tooltip>
      {about ? (
        <span className="panel-about">
          <RepoName repo={about} />
        </span>
      ) : null}
      {info ? (
        <Tip tip={info} placement="below" align="start">
          <Icon name="info" size={14} label={`About ${title}`} />
        </Tip>
      ) : null}
      {meta ? (
        <span className="cell-meta">{meta}</span>
      ) : metaReserve ? (
        <span className="cell-meta is-reserved" aria-hidden="true">
          {metaReserve}
        </span>
      ) : null}
      {stale ? (
        <Tip
          tip="The last refresh failed. The data shown is from the previous one."
          placement="below"
          align="start"
        >
          <Badge tone="warn">stale</Badge>
        </Tip>
      ) : null}
      {actions || seeAll ? (
        <span className="cell-actions">
          {actions}
          {seeAll ? <RouteLink to={seeAll.to}>{seeAll.label}</RouteLink> : null}
        </span>
      ) : null}
      {menu}
    </header>
  )
}
