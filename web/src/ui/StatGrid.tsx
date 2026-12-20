import type { ReactNode } from 'react'

/** Responsive metric rows with an optional compact group for supporting figures. */
export const StatGrid = ({ children, compact = false }: { children: ReactNode; compact?: boolean }) => (
  <div className={compact ? 'stat-tiles stat-strip' : 'stat-tiles'}>{children}</div>
)
