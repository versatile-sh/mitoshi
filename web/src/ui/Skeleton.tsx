import type { ReactNode } from 'react'
import { placeholder } from './crossfade'

/** The place of content that still loads; the content fades in over it when it arrives. */
export const Skeleton = ({ lines = 3 }: { lines?: number }) => (
  <span className="skeleton" role="status" aria-busy="true" ref={placeholder}>
    <span className="visually-hidden">Loading</span>
    {Array.from({ length: lines }, (_, i) => (
      <span key={i} className="skeleton-line" />
    ))}
  </span>
)

export type EmptyProps = { title: string; size?: 'block' | 'inline'; children?: ReactNode }

/** The state of a list or panel with nothing to show: `block` is a centred title with an optional body, `inline` one muted line that sits in the flow of a panel. */
export const Empty = ({ title, size = 'block', children }: EmptyProps) =>
  size === 'inline' ? (
    <p className="empty-inline">
      {title}
      {children ? <> {children}</> : null}
    </p>
  ) : (
    <div className="empty">
      <p className="empty-title">{title}</p>
      {children ? <div className="empty-body">{children}</div> : null}
    </div>
  )
