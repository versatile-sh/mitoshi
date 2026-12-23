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
  leavesOut?: string | undefined
  info?: ReactNode
  meta?: ReactNode
  metaReserve?: string | undefined
  actions?: ReactNode
  seeAll?: SeeAll | undefined
  menu?: ReactNode
  stale?: boolean
  variant?: 'cell' | 'stat'
}

/** The most letters a title and what is said beside it have when both still fit on the first line of a phone: next to one control, and with the whole line. */
const ONE_LINE = { withControl: 22, alone: 34 }

const fitsBeside = (title: string, meta: ReactNode, most: number): boolean =>
  (typeof meta === 'string' || typeof meta === 'number') && `${title}${meta}`.length <= most

export const PanelHead = ({
  id,
  title,
  about,
  leavesOut,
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
  const most = actions || seeAll ? ONE_LINE.withControl : ONE_LINE.alone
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
      {leavesOut ? (
        <Tip tip={leavesOut} placement="below" align="start">
          <Icon name="filter-off" size={14} label="Not filtered" />
        </Tip>
      ) : null}
      {info ? (
        <Tip tip={info} placement="below" align="start">
          <Icon name="info" size={14} label={`About ${title}`} />
        </Tip>
      ) : null}
      {meta ? (
        <span className={fitsBeside(title, meta, most) ? 'cell-meta is-beside' : 'cell-meta'}>{meta}</span>
      ) : metaReserve ? (
        <span
          className={
            fitsBeside(title, metaReserve, most) ? 'cell-meta is-reserved is-beside' : 'cell-meta is-reserved'
          }
          aria-hidden="true"
        >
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
