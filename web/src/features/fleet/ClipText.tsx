import type { ReactNode } from 'react'
import { Tooltip } from '../../ui'

export type ClipTextProps = { children: string; tip?: ReactNode; className?: string; tabbable?: boolean }

/** Plain text on one line that ends in an ellipsis; `tip` (the text itself by default) opens in the kit tooltip on hover and on keyboard focus; `tabbable` is off inside a link or a button, which already takes the focus. */
export const ClipText = ({ children, tip, className, tabbable = true }: ClipTextProps) => (
  <Tooltip title={tip ?? children}>
    {(bind) => (
      <span
        {...bind}
        {...(tabbable ? { tabIndex: 0 } : {})}
        className={['clip', className ?? ''].filter(Boolean).join(' ')}
      >
        {children}
      </span>
    )}
  </Tooltip>
)
