import { toProblem } from '../../lib/problem'
import type { PrSummary } from '../prs/types'
import type { Capabilities, MergeMethod } from './types'

export const MERGE_LABELS: Record<MergeMethod, string> = {
  merge: 'Create a merge commit',
  squash: 'Squash and merge',
  rebase: 'Rebase and merge',
}

/** Why a pull request cannot be merged from here, or null when nothing the page knows stands in the way. */
export const mergeBlock = (pr: Pick<PrSummary, 'state' | 'draft' | 'checks'>): string | null => {
  if (pr.state !== 'open') return `The pull request is ${pr.state}.`
  if (pr.draft) return 'The pull request is a draft: mark it ready for review first.'
  if (pr.checks.state === 'failure') {
    const names = pr.checks.required_failing
    return names.length > 0
      ? `Checks are failing, including required ${names.join(', ')}.`
      : `${pr.checks.failure} checks are failing.`
  }
  return null
}

/** The warning on the merge confirmation when checks are not all settled, or null. */
export const mergeCaution = (pr: Pick<PrSummary, 'checks'>): string | null => {
  const { state, total } = pr.checks
  if (state === 'running' || state === 'pending')
    return 'Checks are still running; branch protection decides whether GitHub accepts the merge.'
  if (total === 0) return 'No checks have reported on this commit.'
  return null
}

export const approveBlock = (pr: Pick<PrSummary, 'state'>): string | null =>
  pr.state === 'open' ? null : `The pull request is ${pr.state}.`

const INPUT_LIMIT = 25
const INPUT_KEY = /^[A-Za-z0-9_-]{1,100}$/

/** Parses `name=value` lines into workflow_dispatch inputs; the error names the first bad line. */
export const parseInputs = (text: string): { inputs: Record<string, string>; error: string | null } => {
  const inputs: Record<string, string> = {}
  for (const [i, raw] of text.split('\n').entries()) {
    const line = raw.trim()
    if (line === '') continue
    const at = line.indexOf('=')
    if (at < 0 || !INPUT_KEY.test(line.slice(0, at).trim()))
      return { inputs: {}, error: `Line ${i + 1}: write an input as name=value.` }
    inputs[line.slice(0, at).trim()] = line.slice(at + 1).trim()
  }
  if (Object.keys(inputs).length > INPUT_LIMIT) return { inputs: {}, error: `At most ${INPUT_LIMIT} inputs.` }
  return { inputs, error: null }
}

const REF = /^[A-Za-z0-9._/@+-]{1,255}$/

export const validRef = (ref: string): boolean => REF.test(ref.trim())

/** The file name of a workflow path such as `.github/workflows/ci.yml`, or null when the run carries none. */
export const workflowFile = (path: string | undefined): string | null => {
  const name = path?.split('/').pop() ?? ''
  return /^[A-Za-z0-9][A-Za-z0-9._-]{0,99}\.ya?ml$/.test(name) ? name : null
}

/** The sentence a failed action shows: the server's detail, else its title. */
export const failureMessage = (error: unknown): string => {
  const p = toProblem(error)
  return p.detail || p.title
}

export type Gate = { mode: 'hidden' } | { mode: 'locked'; reason: string } | { mode: 'open' }

/** What a run says about its buttons while the server has the actions switched off. */
export const ACTIONS_OFF =
  'Off on this server. Set github.actions.write to true in mitoshi.yaml and start it again.'

/** The gate of a run, whose buttons are always in sight: with the feature off they are locked and say how to turn it on. */
export const runGateOf = (caps: Capabilities | undefined): Gate =>
  caps && !caps.enabled ? { mode: 'locked', reason: caps.reason ?? ACTIONS_OFF } : gateOf(caps)

/** Whether the buttons are hidden (feature off or still unknown), locked with the server's reason, or usable. */
export const gateOf = (caps: Capabilities | undefined): Gate => {
  if (!caps || !caps.enabled) return { mode: 'hidden' }
  if (!caps.allowed) return { mode: 'locked', reason: caps.reason ?? 'Your role cannot act on GitHub here.' }
  return { mode: 'open' }
}
