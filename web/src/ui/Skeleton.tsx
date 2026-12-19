export const Skeleton = ({ lines = 3 }: { lines?: number }) => (
  <span className="skeleton" role="status" aria-busy="true">
    <span className="visually-hidden">Loading</span>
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
