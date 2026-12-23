import type { ReactNode } from 'react'

export type ToastProps = { icon: ReactNode; children: ReactNode; actions: ReactNode; leaving?: boolean }

/** A short message at the corner of the page; its lines are `toast-title` and `toast-note`. */
export const Toast = ({ icon, children, actions, leaving }: ToastProps) => (
  <div className="toast" data-leaving={leaving || undefined}>
    {icon}
    <div className="toast-text">{children}</div>
    {actions}
  </div>
)

/** The corner every toast stands in, one above the other; a screen reader says each new one. */
export const ToastCorner = ({ children }: { children: ReactNode }) => (
  <div className="toasts" role="status">
    {children}
  </div>
)
