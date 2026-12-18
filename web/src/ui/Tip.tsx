import type { ReactNode } from 'react'
import { Tooltip, type TooltipAlign } from './Tooltip'

export type TipAlign = TooltipAlign

export type TipProps = {
  tip: ReactNode
  children: ReactNode
  placement?: 'above' | 'below'
  align?: TipAlign
}

export const Tip = ({ tip, children, placement = 'above', align = 'center' }: TipProps) => (
  <Tooltip title={tip} placement={placement} align={align}>
    {(bind) => (
      <span className="tip-anchor" tabIndex={0} {...bind}>
        {children}
      </span>
    )}
  </Tooltip>
)
