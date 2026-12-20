import type { Tone } from '../../ui'
import type { PrContext } from './types'

export type Look = { tone: Tone; label: string }

/** The badge of the review decision; a pull request with no rule that asks for a review has none. */
export const decisionLook = (decision: string | undefined): Look => {
  switch (decision) {
    case 'APPROVED':
      return { tone: 'ok', label: 'Approved' }
    case 'CHANGES_REQUESTED':
      return { tone: 'danger', label: 'Changes requested' }
    case 'REVIEW_REQUIRED':
      return { tone: 'warn', label: 'Review required' }
    default:
      return { tone: 'neutral', label: 'No review required' }
  }
}

const REVIEWS: Record<string, Look> = {
  APPROVED: { tone: 'ok', label: 'approved' },
  CHANGES_REQUESTED: { tone: 'danger', label: 'requested changes' },
  COMMENTED: { tone: 'neutral', label: 'commented' },
  DISMISSED: { tone: 'neutral', label: 'dismissed' },
  PENDING: { tone: 'neutral', label: 'pending' },
}

export const reviewLook = (state: string): Look =>
  Object.hasOwn(REVIEWS, state)
    ? (REVIEWS[state] ?? { tone: 'neutral', label: state.toLowerCase() })
    : { tone: 'neutral', label: state.toLowerCase() }

const MERGE: Record<string, Look> = {
  CLEAN: { tone: 'ok', label: 'Ready to merge' },
  HAS_HOOKS: { tone: 'ok', label: 'Ready to merge' },
  UNSTABLE: { tone: 'warn', label: 'Mergeable, some checks not passing' },
  BEHIND: { tone: 'warn', label: 'Behind the base branch' },
  BLOCKED: { tone: 'danger', label: 'Blocked by a rule' },
  DIRTY: { tone: 'danger', label: 'Has merge conflicts' },
  DRAFT: { tone: 'neutral', label: 'Draft' },
}

/** How the pull request stands for merging, or null while the host has not worked it out. */
export const mergeLook = (c: Pick<PrContext, 'mergeable' | 'merge_state'>): Look | null => {
  if (c.mergeable === 'CONFLICTING') return { tone: 'danger', label: 'Has merge conflicts' }
  const known =
    c.merge_state !== undefined && Object.hasOwn(MERGE, c.merge_state) ? MERGE[c.merge_state] : undefined
  return known ?? null
}

/** `(open)` or `(closed)` after a closing issue. */
export const issueState = (state: string): string => state.toLowerCase()
