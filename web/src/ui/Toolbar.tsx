import type { ReactNode } from 'react'

/** The row of search, filters and actions in a cell header; it wraps instead of overflowing. */
export const Toolbar = ({ children }: { children: ReactNode }) => <div className="toolbar">{children}</div>
