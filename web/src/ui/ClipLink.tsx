import type { ReactNode } from 'react'
import { RouteLink, type RouteLinkProps } from './RouteLink'
import { Tooltip } from './Tooltip'

export type ClipLinkProps = RouteLinkProps & { tip: ReactNode }

/** A link that stays on one line and ends in an ellipsis; `tip` is the full text, shown in the kit tooltip on hover and on keyboard focus. */
export const ClipLink = ({ tip, className, ...link }: ClipLinkProps) => (
  <Tooltip title={tip}>
    {(bind) => (
      <RouteLink {...link} {...bind} className={['clip', className ?? ''].filter(Boolean).join(' ')} />
    )}
  </Tooltip>
)
