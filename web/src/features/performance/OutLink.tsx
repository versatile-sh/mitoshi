import { safeHref } from '../../lib/safeHref'
import { Tooltip } from '../../ui'

/** A link out of the portal that stays on one line; `tip` is the whole text, with where it leads. */
export const OutLink = ({
  to,
  tip,
  className,
  children,
}: {
  to: string
  tip: string
  className?: string
  children: string
}) => (
  <Tooltip title={tip}>
    {(bind) => (
      <a
        {...bind}
        className={['clip', className ?? ''].filter(Boolean).join(' ')}
        href={safeHref(to)}
        target="_blank"
        rel="noreferrer noopener"
      >
        {children}
      </a>
    )}
  </Tooltip>
)
