import type { ReactNode } from 'react'
import { placeholder } from './fade'

/** The place of content that still loads; the content fades in over it when it arrives. It stays unseen for a wait shorter than `--duration-unseen`. */
export const Skeleton = ({ lines = 3 }: { lines?: number }) => (
  <span className="skeleton" role="status" aria-busy="true" ref={placeholder}>
    <span className="visually-hidden">Loading</span>
    {Array.from({ length: lines }, (_, i) => (
      <span key={i} className="skeleton-line" />
    ))}
  </span>
)

/** The place of a panel of a page that still loads: its frame and its lines, without a name. */
export const PanelSkeleton = () => (
  <section className="cell" data-panel-size="fill">
    <div className="cell-head" />
    <div className="cell-body">
      <Skeleton lines={5} />
    </div>
  </section>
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
