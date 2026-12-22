import { describe, expect, it } from 'vite-plus/test'
import { absentText, cutText, errorLines, missedText, type Told } from './evidence'
import { attempt, e2eRun, e2eStep, e2eTest, media } from './testData'
import type { E2EAttempt, E2EError, E2EMedia } from './types'

const error: E2EError = { message: 'got 2\nwant 3', stack: '', snippet: '> 1 | x', file: '', line: 0 }

const cypressAttempt = (over: Partial<E2EAttempt> = {}): E2EAttempt =>
  attempt({ status: 'failed', started_at: null, duration_ms: null, worker: null, ...over })

const cypress = (over: Partial<Told> = {}): Told => ({
  run: e2eRun({ framework: 'cypress', unavailable: ['steps', 'workers', 'attempt_durations'] }),
  test: e2eTest({ retries: 1 }),
  attempts: [cypressAttempt(), cypressAttempt({ retry: 1, errors: [error] })],
  specMedia: [media({ kind: 'video' })],
  ...over,
})

describe('errorLines', () => {
  it('counts the message and the code, not the stack', () => {
    expect(errorLines([error])).toBe(3)
    expect(errorLines([{ ...error, message: 'got 2\n    at a (b.js:1:2)' }])).toBe(2)
    expect(errorLines([])).toBe(0)
  })
})

describe('absentText', () => {
  it('says once what the tool never reports', () => {
    expect(absentText(cypress())).toBe(
      'Cypress does not report the steps, start, time or worker of an attempt.',
    )
  })

  it('leaves out a fact that one of the attempts has', () => {
    const attempts = [cypressAttempt({ duration_ms: 20 }), cypressAttempt({ worker: 0 })]
    expect(absentText(cypress({ attempts }))).toBe(
      'Cypress does not report the steps or start of an attempt.',
    )
  })

  it('names the JUnit file and the way to a full report for a test read from one', () => {
    const run = e2eRun({ limited: true, unavailable: ['media', 'steps'] })
    const told: Told = {
      run,
      test: e2eTest({ retries: null }),
      attempts: [attempt({ worker: null })],
      specMedia: [],
    }
    expect(absentText(told)).toMatch(
      /^The JUnit file of Playwright does not carry the steps, worker, screenshots or video of an attempt\. .*blob report/,
    )
  })

  it('never calls the pictures of a test unavailable', () => {
    const run = e2eRun({ framework: 'cypress', limited: true, unavailable: ['media', 'steps'] })
    expect(absentText(cypress({ run, specMedia: [], attempts: [attempt({ media: [media()] })] }))).toBe(
      'Cypress does not report the steps of an attempt.',
    )
  })

  it('is empty when the report has every fact', () => {
    expect(absentText({ run: e2eRun(), test: e2eTest(), attempts: [attempt()], specMedia: [] })).toBe('')
  })
})

describe('missedText', () => {
  it('points at the attempt that has the error', () => {
    const told = cypress()
    expect(missedText(told, told.attempts[0]!)).toEqual(['Cypress gives the error of attempt 2 only.'])
    expect(missedText(told, told.attempts[1]!)).toEqual([])
  })

  it('looks for the error on the machine of the attempt', () => {
    const attempts = [
      attempt({ machine: 'linux', status: 'failed' }),
      attempt({ machine: 'mac', status: 'failed' }),
      attempt({ machine: 'mac', status: 'failed', retry: 1, errors: [error] }),
    ]
    const told = cypress({ attempts })
    expect(missedText(told, attempts[0]!)).toEqual(['Cypress gives no error for this attempt.'])
    expect(missedText(told, attempts[1]!)).toEqual(['Cypress gives the error of attempt 2 only.'])
  })

  it('says that a failure has no error when a retry passed and the tool kept none', () => {
    const told = cypress({ attempts: [cypressAttempt(), cypressAttempt({ retry: 1, status: 'passed' })] })
    expect(told.attempts.map((a) => missedText(told, a))).toEqual([
      ['Cypress gives no error for this attempt.'],
      [],
    ])
  })

  it('says how to keep pictures of a failure, and that no step was recorded', () => {
    const a = attempt({ status: 'failed', errors: [error] })
    const texts = missedText({ run: e2eRun(), test: e2eTest(), attempts: [a], specMedia: [] }, a)
    expect(texts).toEqual([
      'No step was recorded for this attempt.',
      expect.stringContaining("screenshot: 'only-on-failure'"),
    ])
  })

  it('says why a test that passed has no picture, by the tool that ran it', () => {
    const a = attempt({ steps: [e2eStep('Open')] })
    const none = { test: e2eTest(), attempts: [a], specMedia: [] }
    expect(missedText({ ...none, run: e2eRun() }, a)).toEqual([expect.stringContaining("screenshot: 'on'")])
    expect(missedText({ ...none, run: e2eRun({ framework: 'cypress' }) }, a)).toEqual([
      expect.stringContaining('cy.screenshot()'),
    ])
  })

  it('is silent about pictures when there is one, a video of the spec counts, and a trace does not', () => {
    const picture = (list: E2EMedia[], specMedia: E2EMedia[] = []) => {
      const a = attempt({ steps: [e2eStep('Open')], media: list })
      return missedText({ run: e2eRun(), test: e2eTest(), attempts: [a], specMedia }, a).length
    }
    expect(picture([media()])).toBe(0)
    expect(picture([], [media({ kind: 'video' })])).toBe(0)
    expect(picture([media({ kind: 'trace' })])).toBe(1)
  })
})

describe('cutText', () => {
  it('counts one and many', () => {
    expect(cutText(1)).toBe('1 more step was left out.')
    expect(cutText(20)).toBe('20 more steps were left out.')
  })
})
