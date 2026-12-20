import { describe, expect, it } from 'vite-plus/test'
import {
  approveBlock,
  failureMessage,
  gateOf,
  mergeBlock,
  mergeCaution,
  parseInputs,
  validRef,
  workflowFile,
} from './derive'
import { readCapabilities } from './types'

const checks = (over: Partial<Parameters<typeof mergeBlock>[0]['checks']> = {}) => ({
  total: 4,
  success: 4,
  failure: 0,
  running: 0,
  queued: 0,
  skipped: 0,
  cancelled: 0,
  state: 'success' as const,
  required_failing: [],
  ...over,
})

describe('mergeBlock', () => {
  it('allows an open, ready pull request with green checks', () => {
    expect(mergeBlock({ state: 'open', draft: false, checks: checks() })).toBeNull()
  })

  it('blocks a draft with the reason', () => {
    expect(mergeBlock({ state: 'open', draft: true, checks: checks() })).toMatch(/draft/)
  })

  it('blocks failing checks and names the required ones', () => {
    const c = checks({ state: 'failure', failure: 2, required_failing: ['build', 'lint'] })
    expect(mergeBlock({ state: 'open', draft: false, checks: c })).toBe(
      'Checks are failing, including required build, lint.',
    )
    expect(mergeBlock({ state: 'open', draft: false, checks: checks({ state: 'failure', failure: 2 }) })).toBe(
      '2 checks are failing.',
    )
  })

  it('blocks a closed or merged pull request', () => {
    expect(mergeBlock({ state: 'merged', draft: false, checks: checks() })).toBe('The pull request is merged.')
    expect(approveBlock({ state: 'closed' })).toBe('The pull request is closed.')
    expect(approveBlock({ state: 'open' })).toBeNull()
  })

  it('cautions, without blocking, while checks are running or absent', () => {
    expect(mergeCaution({ checks: checks({ state: 'running', running: 1 }) })).toMatch(/still running/)
    expect(mergeCaution({ checks: checks({ total: 0, state: 'neutral' }) })).toMatch(/No checks/)
    expect(mergeCaution({ checks: checks() })).toBeNull()
  })
})

describe('parseInputs', () => {
  it('reads name=value lines and keeps the first equals sign', () => {
    expect(parseInputs('env=stage\n\n  flags = a=b \n')).toEqual({
      inputs: { env: 'stage', flags: 'a=b' },
      error: null,
    })
  })

  it('names the first bad line', () => {
    expect(parseInputs('env=stage\nnonsense').error).toBe('Line 2: write an input as name=value.')
    expect(parseInputs('a b=1').error).toMatch(/Line 1/)
    expect(parseInputs('=1').error).toMatch(/Line 1/)
  })

  it('caps the number of inputs', () => {
    const many = Array.from({ length: 26 }, (_, i) => `k${i}=v`).join('\n')
    expect(parseInputs(many).error).toBe('At most 25 inputs.')
  })
})

describe('refs and workflow files', () => {
  it('accepts branch and tag names and refuses spaces and empties', () => {
    expect(validRef('release/1.x')).toBe(true)
    expect(validRef('a b')).toBe(false)
    expect(validRef('')).toBe(false)
  })

  it('takes the file name of a workflow path', () => {
    expect(workflowFile('.github/workflows/ci.yml')).toBe('ci.yml')
    expect(workflowFile('.github/workflows/ci.yaml')).toBe('ci.yaml')
    expect(workflowFile('dynamic/copilot')).toBeNull()
    expect(workflowFile(undefined)).toBeNull()
  })
})

describe('gateOf', () => {
  it('hides the buttons when the feature is off or unknown', () => {
    expect(gateOf(undefined)).toEqual({ mode: 'hidden' })
    expect(gateOf({ enabled: false, allowed: false })).toEqual({ mode: 'hidden' })
  })

  it('locks them with the server reason when the role cannot act', () => {
    expect(gateOf({ enabled: true, allowed: false, reason: 'needs maintainer' })).toEqual({
      mode: 'locked',
      reason: 'needs maintainer',
    })
    expect(gateOf({ enabled: true, allowed: false })).toMatchObject({ mode: 'locked' })
  })

  it('opens them when allowed', () => {
    expect(gateOf({ enabled: true, allowed: true })).toEqual({ mode: 'open' })
  })
})

describe('readCapabilities and failureMessage', () => {
  it('keeps only known merge methods and fails closed on a bad body', () => {
    expect(readCapabilities({ enabled: true, allowed: true, merge_methods: ['squash', 'force'] })).toEqual({
      enabled: true,
      allowed: true,
      merge_methods: ['squash'],
    })
    expect(readCapabilities({ enabled: true, allowed: true, approve: true, can_merge: false })).toEqual({
      enabled: true,
      allowed: true,
      approve: true,
      can_merge: false,
    })
    expect(readCapabilities({ enabled: 'yes' })).toEqual({ enabled: false, allowed: false })
    expect(readCapabilities(null)).toEqual({ enabled: false, allowed: false })
  })

  it('shows the problem detail of a failed action', () => {
    const error = { status: 409, data: { code: 'head_changed', title: 'Conflict', detail: 'The pull request changed since you looked at it.' } }
    expect(failureMessage(error)).toBe('The pull request changed since you looked at it.')
  })
})
