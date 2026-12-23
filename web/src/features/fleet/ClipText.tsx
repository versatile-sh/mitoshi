import type { ReactNode } from 'react'
import { Tooltip } from '../../ui'

export type ClipTextProps = { className?: string; tabbable?: boolean } & (
  | { children: string; tip?: ReactNode }
  | { children: ReactNode; tip: ReactNode }
)

/** Plain text on one line that ends in an ellipsis; `tip` opens in the kit tooltip on hover and on keyboard focus, and without one the text itself does when it was cut. `tabbable` is off inside a link or a button, which already takes the focus. */
export const ClipText = ({ children, tip, className, tabbable = true }: ClipTextProps) => (
  <Tooltip title={tip ?? children} whenCut={(tip ?? children) === children}>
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
