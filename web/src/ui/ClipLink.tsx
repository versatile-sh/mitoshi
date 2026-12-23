import type { ReactNode } from 'react'
import { RouteLink, type RouteLinkProps } from './RouteLink'
import { Tooltip } from './Tooltip'

export type ClipLinkProps = RouteLinkProps & { tip: ReactNode }

/** A link that stays on one line and ends in an ellipsis; `tip` shows in the kit tooltip on hover and on keyboard focus, and a tip that only repeats the text shows when the text was cut. */
export const ClipLink = ({ tip, className, ...link }: ClipLinkProps) => (
  <Tooltip title={tip} whenCut={tip === link.children} described={tip !== link.children}>
    {(bind) => (
      <RouteLink {...link} {...bind} className={['clip', className ?? ''].filter(Boolean).join(' ')} />
    )}
  </Tooltip>
)
