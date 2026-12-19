import type { ReactNode } from 'react'

/** The row of stat tiles of a dashboard: four across, two when the page is narrow. */
export const StatGrid = ({ children }: { children: ReactNode }) => (
  <div className="stat-tiles">{children}</div>
)
