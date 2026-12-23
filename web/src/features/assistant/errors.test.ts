import { describe, expect, it } from 'vite-plus/test'
import { fromStatus } from '../../lib/problem'
import { endNote, failureCopy, stopCopy, toolErrorText, turnErrorCopy } from './errors'
import { stopReasons, toolErrorCodes, turnErrorCodes } from './protocol'

const fixOf = (status: number): string | undefined =>
  failureCopy({ kind: 'http', problem: fromStatus(status) }).fix?.href

describe('error copy', () => {
  it('has a title and a next step for every turn error code', () => {
    for (const code of turnErrorCodes) {
      const copy = failureCopy({ kind: 'turn', code })
      expect(copy.title, code).not.toBe('')
      expect(copy.detail, code).not.toBe('')
      expect(turnErrorCopy[code]).toBe(copy)
    }
  })

  it('has a line for every tool error code and falls back for an unknown one', () => {
    for (const code of toolErrorCodes) expect(toolErrorText(code), code).not.toBe('')
    expect(toolErrorText('something_new')).toBe(toolErrorText('tool_error'))
  })

  it('has an entry for every stop reason and notes only the ones that are not a plain end', () => {
    for (const stop of stopReasons) expect(stop in stopCopy).toBe(true)
    expect(endNote('done', 'end_turn')).toBeNull()
    expect(endNote('done', 'tool_limit')).not.toBeNull()
    expect(endNote('stopped', null)).toBe('You stopped this answer.')
  })

  it('explains the HTTP refusals the server sends before a turn starts', () => {
    expect(failureCopy({ kind: 'http', problem: fromStatus(403) }).title).toMatch(/GitHub/)
    expect(failureCopy({ kind: 'http', problem: fromStatus(404) }).title).toMatch(/not available/)
    expect(failureCopy({ kind: 'http', problem: { ...fromStatus(429), retryAfterS: 12 } }).detail).toMatch(
      /12 seconds/,
    )
    expect(failureCopy({ kind: 'http', problem: fromStatus(503) }).title).toMatch(/unavailable/)
    expect(failureCopy({ kind: 'http', problem: fromStatus(400, 'bad body') }).detail).toBe('bad body')
    expect(failureCopy({ kind: 'network' }).title).toMatch(/Cannot reach/)
  })

  it('leads to the place that repairs a missing sign-in or a missing GitHub account', () => {
    expect(fixOf(401)).toBe('/login')
    expect(fixOf(403)).toBe('/auth/link')
    expect(fixOf(503)).toBeUndefined()
  })
})
