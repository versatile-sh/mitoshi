import { plural } from '../../lib/format'
import type { Tone } from '../../ui'
import { countedChecks } from './derive'
import type { PrSummary } from './types'

/** What an open pull request needs before it can merge, the most urgent first. */
export const needs = ['fix', 'checks', 'review', 'merge', 'draft'] as const

export type Need = (typeof needs)[number]

export const needText: Readonly<Record<Need, string>> = {
  fix: 'Needs a fix',
  checks: 'Checks running',
  review: 'Needs review',
  merge: 'Waiting for merge',
  draft: 'Draft',
}

const needTone: Record<Need, Tone> = {
  fix: 'danger',
  checks: 'info',
  review: 'warn',
  merge: 'ok',
  draft: 'neutral',
}

/** What an open pull request needs next; null for one that is over, and when nobody asked GitHub for its reviews. */
export const needOf = (p: PrSummary): Need | null => {
  const { checks, review_decision: decision } = p
  if (p.state !== 'open') return null
  if (p.draft) return 'draft'
  if (checks.failure > 0 || decision === 'CHANGES_REQUESTED' || p.mergeable === 'CONFLICTING') return 'fix'
  if (checks.running + checks.queued > 0) return 'checks'
  if (!decision || checks.state === 'unknown') return null
  return decision === 'REVIEW_REQUIRED' ? 'review' : 'merge'
}

const failed = ({ checks }: PrSummary): string => {
  const required = checks.required_failing
  if (required.length > 0)
    return `${plural(required.length, 'required check')} failed: ${required.join(', ')}`
  return checks.failure > 0 ? `${plural(checks.failure, 'check')} failed` : ''
}

const broken = (p: PrSummary): string =>
  [
    p.mergeable === 'CONFLICTING' ? `Conflicts with ${p.base}` : '',
    p.review_decision === 'CHANGES_REQUESTED' ? 'Changes requested' : '',
    failed(p),
  ]
    .filter(Boolean)
    .join(' · ')

const done = ({ checks }: PrSummary): string =>
  `${countedChecks(checks) - checks.running - checks.queued} of ${plural(countedChecks(checks), 'check')} done`

const whyOf = (need: Need, p: PrSummary): string => {
  switch (need) {
    case 'fix':
      return broken(p)
    case 'checks':
      return done(p)
    case 'review':
      return 'An approval is missing'
    case 'merge':
      return p.review_decision === 'APPROVED' ? 'Approved' : 'No review is required'
    default:
      return broken(p) || (p.checks.running + p.checks.queued > 0 ? done(p) : '')
  }
}

/** How a pull request stands in two or three words, and why. */
export type Standing = { label: string; tone: Tone; why: string }

export const standingOf = (p: PrSummary): Standing => {
  const need = needOf(p)
  if (need) return { label: needText[need], tone: needTone[need], why: whyOf(need, p) }
  if (p.state === 'merged') return { label: 'Merged', tone: 'info', why: '' }
  if (p.state === 'closed') return { label: 'Closed', tone: 'neutral', why: 'Without merging' }
  if (p.checks.state === 'unknown')
    return { label: 'Not known', tone: 'neutral', why: 'Its checks could not be read' }
  return p.checks.total === 0
    ? { label: 'No checks', tone: 'neutral', why: 'Its reviews were not read' }
    : { label: 'Checks passed', tone: 'ok', why: 'Its reviews were not read' }
}
