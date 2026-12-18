import type { ReactNode } from 'react'
import { Tooltip, type TooltipBind } from './Tooltip'

export type SideTipBind = TooltipBind

export type SideTipProps = {
  title: string
  description?: string
  disabled?: boolean
  children: (bind: SideTipBind) => ReactNode
}

export const SideTip = ({ title, description, disabled = false, children }: SideTipProps) => (
  <Tooltip
    title={title}
    placement="right"
    disabled={disabled}
    {...(description === undefined ? {} : { description })}
  >
    {children}
  </Tooltip>
)
