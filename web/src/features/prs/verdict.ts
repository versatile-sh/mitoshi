import { plural } from '../../lib/format'
import type { HeadTone } from '../../ui'
import { inConflict } from './pipeline'
import type { CheckRollup, PrContext, PrSummary } from './types'

/** How one merge condition stands: `ok` passes, `fail` and `warn` stand in the way, `wait` is not decided yet, `none` does not apply. */
export type ConditionState = 'ok' | 'fail' | 'warn' | 'wait' | 'none'

export type ConditionKey = 'checks' | 'review' | 'branch'

export type Condition = {
  key: ConditionKey
  label: string
  state: ConditionState
  /** How it stands in two or three words; empty while nobody knows it. */
  words: string
  /** What is behind it, for the small line. */
  note: string
  blocking: boolean
  /** The checks behind the condition, for its bar; absent when a bar would say more than is known. */
  rollup?: CheckRollup
}

export type VerdictKind = 'ready' | 'blocked' | 'waiting' | 'attention' | 'draft' | 'merged' | 'closed'

export type Verdict = {
  kind: VerdictKind
  tone: HeadTone
  title: string
  reason: string
  conditions: Condition[]
}

const people = (names: string[]): string =>
  names.length <= 2 ? names.join(' and ') : `${names.slice(0, 2).join(', ')} and ${names.length - 2} more`

const joined = (...parts: (string | false)[]): string => parts.filter(Boolean).join(' · ')

const others = (r: CheckRollup): string =>
  (r.total > 0 &&
    (r.success === r.total
      ? `${plural(r.total, 'other check')} passed`
      : `${r.success} of ${plural(r.total, 'other check')} passed`)) ||
  ''

/** The checks condition: required failures block, other failures warn, running checks wait. `silent` says that no workflow ran on the latest commit, which the checks of other apps must not hide. */
export const checksCondition = (r: CheckRollup, silent = false): Condition => {
  const base = { key: 'checks' as const, label: 'Checks', blocking: false }
  const required = r.required_failing.length
  if (silent && required === 0)
    return { ...base, state: 'warn', words: 'No CI run', note: joined('on the latest commit', others(r)) }
  if (r.total === 0)
    return { ...base, state: 'wait', words: 'None yet', note: 'GitHub has no check of this commit' }
  const counted = { ...base, rollup: r }
  const waiting = r.running + r.queued
  const pending = waiting > 0 && `${waiting} pending`
  const passed = `${r.success} of ${r.total} passed`
  if (required > 0)
    return {
      ...counted,
      state: 'fail',
      words: `${required} required failing`,
      note: joined(passed, pending),
      blocking: true,
    }
  if (r.failure > 0)
    return {
      ...counted,
      state: 'warn',
      words: `${r.failure} failing`,
      note: joined('None required', passed, pending),
    }
  if (pending) return { ...counted, state: 'wait', words: pending, note: passed }
  const skipped = r.skipped + r.cancelled
  return {
    ...counted,
    state: 'ok',
    words: 'All passed',
    note: joined(plural(r.success, 'check'), skipped > 0 && `${skipped} skipped`),
  }
}

const whoSaid = (c: PrContext, state: string): string[] =>
  c.reviews.filter((r) => r.state === state).map((r) => r.author)

/** The review condition from the review decision and the latest review of each reviewer; `over` tells it of a pull request that is merged or closed. */
export const reviewCondition = (c: PrContext | undefined, over = false): Condition => {
  const base = { key: 'review' as const, label: 'Review', blocking: false }
  if (c === undefined) return { ...base, state: 'wait', words: '', note: 'Reading the reviews' }
  if (!c.available) return { ...base, state: 'none', words: '', note: 'GitHub did not send the reviews' }
  const approved = whoSaid(c, 'APPROVED')
  const by = approved.length > 0 && `by ${people(approved)}`
  switch (c.review_decision) {
    case 'CHANGES_REQUESTED': {
      const asked = whoSaid(c, 'CHANGES_REQUESTED')
      return {
        ...base,
        state: 'fail',
        words: 'Changes requested',
        note: asked.length > 0 ? `by ${people(asked)}` : 'by a reviewer',
        blocking: true,
      }
    }
    case 'REVIEW_REQUIRED':
      if (over)
        return {
          ...base,
          state: 'none',
          words: by ? 'Approved in part' : 'Not approved',
          note: by || 'Nobody approved it',
        }
      return {
        ...base,
        state: 'warn',
        words: by ? 'More approvals needed' : 'Approval needed',
        note: by ? `approved ${by}` : 'Nobody has approved it yet',
        blocking: true,
      }
    case 'APPROVED':
      return { ...base, state: 'ok', words: 'Approved', note: by || 'by the reviewers' }
    default:
      return by
        ? { ...base, state: 'ok', words: 'Approved', note: `${by} · not required` }
        : {
            ...base,
            state: 'none',
            words: 'Not required',
            note: over ? 'Nobody had to approve it' : 'It can merge without an approval',
          }
  }
}

/** The branch condition: over, conflicts, draft, behind the base, a rule that blocks, or clean. */
export const branchCondition = (pr: PrSummary, c: PrContext | undefined, explained: boolean): Condition => {
  const base = { key: 'branch' as const, label: 'Branch', blocking: false }
  if (pr.state === 'merged') return { ...base, state: 'none', words: 'Merged', note: `into ${pr.base}` }
  if (pr.state === 'closed') return { ...base, state: 'none', words: 'Closed', note: 'without merging' }
  const conflict = c?.available && inConflict(c)
  if (pr.draft && !conflict)
    return {
      ...base,
      state: 'warn',
      words: 'Draft',
      note: 'Mark it ready for review to merge',
      blocking: true,
    }
  if (c === undefined) return { ...base, state: 'wait', words: '', note: 'Reading the state of the branch' }
  if (!c.available)
    return { ...base, state: 'none', words: '', note: 'GitHub did not send the state of the branch' }
  if (conflict) return { ...base, state: 'fail', words: 'Conflicts', note: `with ${pr.base}`, blocking: true }
  if (c.merge_state === 'BEHIND')
    return {
      ...base,
      state: 'warn',
      words: `Behind ${pr.base}`,
      note: 'Update the branch to merge',
      blocking: true,
    }
  if (c.merge_state === 'BLOCKED' && !explained)
    return {
      ...base,
      state: 'fail',
      words: 'Blocked by a rule',
      note: `of ${pr.base} on GitHub`,
      blocking: true,
    }
  if (
    c.mergeable === 'MERGEABLE' ||
    ['CLEAN', 'HAS_HOOKS', 'UNSTABLE', 'BLOCKED'].includes(c.merge_state ?? '')
  )
    return { ...base, state: 'ok', words: 'No conflicts', note: `with ${pr.base}` }
  return { ...base, state: 'wait', words: 'Not known yet', note: 'GitHub is still looking for conflicts' }
}

const small = (text: string): string => `${text.charAt(0).toLowerCase()}${text.slice(1)}`

const reasonOf = (list: readonly Condition[]): string =>
  list.map((c) => `${c.label}: ${c.words ? `${small(c.words)}, ${small(c.note)}` : small(c.note)}.`).join(' ')

/** Whether the pull request can merge now, and the three conditions that say why; `context` is undefined while it loads. */
export const verdictOf = (pr: PrSummary, context: PrContext | undefined, silent = false): Verdict => {
  const checks = checksCondition(pr.checks, silent)
  const review = reviewCondition(context, pr.state !== 'open')
  const branch = branchCondition(pr, context, checks.blocking || review.blocking)
  const conditions = [checks, review, branch]
  const is = (kind: VerdictKind, tone: HeadTone, title: string, reason: string): Verdict => ({
    kind,
    tone,
    title,
    reason,
    conditions,
  })
  if (pr.state === 'merged') return is('merged', 'neutral', 'Merged', `Merged into ${pr.base}.`)
  if (pr.state === 'closed') return is('closed', 'neutral', 'Closed', 'Closed without merging.')
  if (pr.draft)
    return is('draft', 'neutral', 'Draft', 'Not ready for review yet. Mark it ready for review to merge it.')
  const blocking = conditions.filter((c) => c.blocking)
  if (blocking.length > 0) return is('blocked', 'danger', 'Blocked', reasonOf(blocking))
  const open = conditions.filter((c) => c.state === 'wait')
  if (open.length > 0) return is('waiting', 'info', 'Waiting', reasonOf(open))
  const doubts = conditions.filter((c) => c.state === 'warn')
  if (doubts.length > 0) return is('attention', 'warn', 'Can merge, with warnings', reasonOf(doubts))
  return is(
    'ready',
    'ok',
    'Ready to merge',
    `Every check passed and nothing blocks the merge into ${pr.base}.`,
  )
}
