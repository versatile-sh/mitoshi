import type { ReactNode } from 'react'
import { ErrorState, Skeleton } from '../../ui'
import type { FleetView } from './useFleetView'

/** The content of a home panel once its runs are here; until then its skeleton, and what went wrong when nothing arrived. */
export const Held = ({
  fleet: { first, failure },
  lines = 6,
  children,
}: {
  fleet: Pick<FleetView, 'first' | 'failure'>
  lines?: number
  children: ReactNode
}) => {
  if (first) return <Skeleton lines={lines} />
  if (failure) return <ErrorState error={failure.error} onRetry={failure.retry} />
  return children
}
