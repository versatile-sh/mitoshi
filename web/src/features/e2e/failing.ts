import { count } from '../../lib/format'
import type { E2ETests } from './types'

/** A line under the number of the failing tests: how many of them still fail, and how many are set aside. */
export const failingText = ({ total, failing }: Pick<E2ETests, 'total' | 'failing'>): string | undefined => {
  if (total === 0) return 'none in this time range'
  if (!failing) return undefined
  const { still, quarantined } = failing
  if (quarantined === total) return 'all quarantined'
  const now = still > 0 ? `${count(still)} still failing` : quarantined > 0 ? '' : 'all passed since'
  const aside = quarantined > 0 ? `${count(quarantined)} quarantined` : ''
  return now ? [now, aside].filter(Boolean).join(', ') : `${aside}, the others passed since`
}
