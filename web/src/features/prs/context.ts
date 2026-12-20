import type { Tone } from '../../ui'

export type Look = { tone: Tone; label: string }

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

/** `(open)` or `(closed)` after a closing issue. */
export const issueState = (state: string): string => state.toLowerCase()
