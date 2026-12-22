import type { Tone } from '../../ui'
import { inConflict } from './pipeline'
import type { CheckRollup, PrContext, PrSummary } from './types'

/** How one merge condition stands: `ok` passes, `fail` and `warn` stand in the way, `wait` is not decided yet, `none` does not apply. */
export type ConditionState = 'ok' | 'fail' | 'warn' | 'wait' | 'none'

export type ConditionKey = 'checks' | 'review' | 'branch'

export type Condition = {
  key: ConditionKey
  label: string
  state: ConditionState
  text: string
  blocking: boolean
  /** The checks behind the condition, for its bar; absent when a bar would say more than is known. */
  rollup?: CheckRollup
}

export type VerdictKind = 'ready' | 'blocked' | 'waiting' | 'attention' | 'draft' | 'merged' | 'closed'

export type Verdict = {
  kind: VerdictKind
  tone: Tone
  title: string
  summary: string
  conditions: Condition[]
}

const n = (count: number, one: string, many = `${one}s`): string => `${count} ${count === 1 ? one : many}`

const people = (names: string[]): string =>
  names.length <= 2 ? names.join(' and ') : `${names.slice(0, 2).join(', ')} and ${names.length - 2} more`

const others = (r: CheckRollup): string => {
  if (r.total === 0) return ''
  return r.success === r.total
    ? ` · ${n(r.total, 'other check')} passed`
    : ` · ${r.success} of ${n(r.total, 'other check')} passed`
}

/** The checks condition: required failures block, other failures warn, running checks wait. `silent` says that no workflow ran on the latest commit, which the checks of other apps must not hide. */
export const checksCondition = (r: CheckRollup, silent = false): Condition => {
  const base = { key: 'checks' as const, label: 'Checks' }
  const pending = r.running + r.queued
  const passed = `${r.success} of ${r.total} passed`
  if (silent && r.required_failing.length === 0)
    return { ...base, state: 'warn', text: `No CI run on this commit${others(r)}`, blocking: false }
  if (r.total === 0) return { ...base, state: 'wait', text: 'No checks reported yet', blocking: false }
  const counted = { ...base, rollup: r }
  const required = r.required_failing.length
  if (required > 0)
    return {
      ...counted,
      state: 'fail',
      text: [`${n(required, 'required check')} failing`, pending > 0 ? `${pending} pending` : null, passed]
        .filter(Boolean)
        .join(' · '),
      blocking: true,
    }
  if (r.failure > 0)
    return {
      ...counted,
      state: 'warn',
      text: [
        `${n(r.failure, 'check')} failing, none required`,
        pending > 0 ? `${pending} pending` : null,
        passed,
      ]
        .filter(Boolean)
        .join(' · '),
      blocking: false,
    }
  if (pending > 0)
    return { ...counted, state: 'wait', text: `${pending} pending · ${passed}`, blocking: false }
  const skipped = r.skipped + r.cancelled
  return {
    ...counted,
    state: 'ok',
    text: skipped > 0 ? `All ${r.success} passed · ${skipped} skipped` : `All ${n(r.total, 'check')} passed`,
    blocking: false,
  }
}

const byState = (c: PrContext, state: string): string[] =>
  c.reviews.filter((r) => r.state === state).map((r) => r.author)

/** The review condition from the review decision and the latest review of each reviewer. */
export const reviewCondition = (c: PrContext | undefined): Condition => {
  const base = { key: 'review' as const, label: 'Review' }
  if (c === undefined) return { ...base, state: 'wait', text: 'Reading the review state', blocking: false }
  if (!c.available) return { ...base, state: 'none', text: 'Review state unavailable', blocking: false }
  const approved = byState(c, 'APPROVED')
  switch (c.review_decision) {
    case 'CHANGES_REQUESTED': {
      const asked = byState(c, 'CHANGES_REQUESTED')
      return {
        ...base,
        state: 'fail',
        text: asked.length > 0 ? `Changes requested by ${people(asked)}` : 'Changes requested',
        blocking: true,
      }
    }
    case 'REVIEW_REQUIRED':
      return {
        ...base,
        state: 'warn',
        text:
          approved.length > 0
            ? `More approvals required · approved by ${people(approved)}`
            : 'An approving review is required',
        blocking: true,
      }
    case 'APPROVED':
      return {
        ...base,
        state: 'ok',
        text: approved.length > 0 ? `Approved by ${people(approved)}` : 'Approved',
        blocking: false,
      }
    default:
      return {
        ...base,
        state: 'none',
        text:
          approved.length > 0 ? `No review required · approved by ${people(approved)}` : 'No review required',
        blocking: false,
      }
  }
}

/** The branch condition: draft, conflicts, behind the base, a rule that blocks, or clean. */
export const branchCondition = (pr: PrSummary, c: PrContext | undefined, explained: boolean): Condition => {
  const base = { key: 'branch' as const, label: 'Branch' }
  if (pr.draft)
    return { ...base, state: 'warn', text: 'Draft: mark it ready for review to merge', blocking: true }
  if (c === undefined) return { ...base, state: 'wait', text: 'Reading the merge state', blocking: false }
  if (!c.available) return { ...base, state: 'none', text: 'Merge state unavailable', blocking: false }
  if (inConflict(c)) return { ...base, state: 'fail', text: `Conflicts with ${pr.base}`, blocking: true }
  if (c.merge_state === 'BEHIND')
    return { ...base, state: 'warn', text: `Behind ${pr.base}: update the branch`, blocking: true }
  if (c.merge_state === 'BLOCKED' && !explained)
    return { ...base, state: 'fail', text: 'A branch rule blocks the merge', blocking: true }
  if (
    c.mergeable === 'MERGEABLE' ||
    ['CLEAN', 'HAS_HOOKS', 'UNSTABLE', 'BLOCKED'].includes(c.merge_state ?? '')
  )
    return { ...base, state: 'ok', text: `No conflicts with ${pr.base}`, blocking: false }
  return { ...base, state: 'wait', text: 'GitHub is still checking for conflicts', blocking: false }
}

const sentence = (parts: string[]): string => {
  const lower = parts.map((p, i) => (i === 0 ? p : p.charAt(0).toLowerCase() + p.slice(1)))
  if (lower.length <= 1) return `${lower.join('')}.`
  return `${lower.slice(0, -1).join(', ')} and ${lower.at(-1) ?? ''}.`
}

/** Whether the pull request can merge now, and the conditions that say why; `context` is undefined while it loads. One that is over has no branch condition, because GitHub stops looking for conflicts. */
export const verdictOf = (pr: PrSummary, context: PrContext | undefined, silent = false): Verdict => {
  const checks = checksCondition(pr.checks, silent)
  const review = reviewCondition(context)
  const over = [checks, review]
  if (pr.state === 'merged')
    return {
      kind: 'merged',
      tone: 'info',
      title: 'Merged',
      summary: `Merged into ${pr.base}.`,
      conditions: over,
    }
  if (pr.state === 'closed')
    return {
      kind: 'closed',
      tone: 'neutral',
      title: 'Closed',
      summary: 'Closed without merging.',
      conditions: over,
    }
  const branch = branchCondition(pr, context, checks.blocking || review.blocking)
  const conditions = [checks, review, branch]
  if (pr.draft)
    return {
      kind: 'draft',
      tone: 'neutral',
      title: 'Draft',
      summary: 'Not ready for review yet; mark it ready to merge.',
      conditions,
    }
  const blocking = conditions.filter((c) => c.blocking)
  if (blocking.length > 0)
    return {
      kind: 'blocked',
      tone: 'danger',
      title: 'Blocked',
      summary: sentence(blocking.map((c) => c.text.split(' · ')[0] ?? c.text)),
      conditions,
    }
  if (conditions.some((c) => c.state === 'wait'))
    return {
      kind: 'waiting',
      tone: 'info',
      title: 'Waiting',
      summary: sentence(
        conditions.filter((c) => c.state === 'wait').map((c) => c.text.split(' · ')[0] ?? c.text),
      ),
      conditions,
    }
  if (conditions.some((c) => c.state === 'warn'))
    return {
      kind: 'attention',
      tone: 'warn',
      title: 'Mergeable, with warnings',
      summary: sentence(
        conditions.filter((c) => c.state === 'warn').map((c) => c.text.split(' · ')[0] ?? c.text),
      ),
      conditions,
    }
  return {
    kind: 'ready',
    tone: 'ok',
    title: 'Ready to merge',
    summary: `Every check passed and nothing blocks the merge into ${pr.base}.`,
    conditions,
  }
}
