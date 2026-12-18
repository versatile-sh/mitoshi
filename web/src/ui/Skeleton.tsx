export const Skeleton = ({ lines = 3 }: { lines?: number }) => (
  <span className="skeleton" aria-busy="true" aria-label="Loading">
    {Array.from({ length: lines }, (_, i) => (
      <span key={i} className="skeleton-line" />
    ))}
  </span>
)

export const Empty = ({ title, children }: { title: string; children?: React.ReactNode }) => (
  <div className="empty">
    <p className="empty-title">{title}</p>
    {children ? <div className="empty-body">{children}</div> : null}
  </div>
)
