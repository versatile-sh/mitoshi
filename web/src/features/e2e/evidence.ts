import { plural } from '../../lib/format'
import { attemptName, frameworkLabel } from './derive'
import { errorParts } from './errorText'
import { fullReport } from './parts'
import type { E2EAttempt, E2EError, E2EMedia, E2ERun, E2ETest, Framework } from './types'

export type Told = {
  run: Pick<E2ERun, 'framework' | 'limited' | 'unavailable'>
  test: Pick<E2ETest, 'retries'>
  attempts: readonly E2EAttempt[]
  specMedia: readonly E2EMedia[]
}

const linesIn = (text: string): number => (text ? text.split('\n').length : 0)

/** How many lines the errors of an attempt take before their stack is opened. */
export const errorLines = (errors: readonly E2EError[]): number =>
  errors.reduce((n, e) => n + linesIn(errorParts(e).message) + linesIn(e.snippet), 0)

const listOf = (words: readonly string[]): string =>
  words.length < 2 ? words.join('') : `${words.slice(0, -1).join(', ')} or ${words.at(-1)}`

const absentWords = ({ run, attempts, specMedia }: Told): string[] => {
  const none = (has: (a: E2EAttempt) => boolean): boolean => !attempts.some(has)
  const noMedia =
    run.unavailable.includes('media') && specMedia.length === 0 && none((a) => a.media.length > 0)
  return [
    ...(run.unavailable.includes('steps') && none((a) => a.steps.length > 0) ? ['steps'] : []),
    ...(none((a) => a.started_at !== null) ? ['start'] : []),
    ...(none((a) => a.duration_ms !== null) ? ['time'] : []),
    ...(none((a) => a.worker !== null) ? ['worker'] : []),
    ...(noMedia ? ['screenshots', 'video'] : []),
  ]
}

/** The facts no attempt of this test has, said once with the way to get them when there is one; empty when the report has them all. */
export const absentText = (told: Told): string => {
  const { framework, limited } = told.run
  const words = absentWords(told)
  if (words.length === 0) return ''
  const junit = limited && told.test.retries === null
  const who = junit
    ? `The JUnit file of ${frameworkLabel[framework]} does not carry`
    : `${frameworkLabel[framework]} does not report`
  const how = junit || framework === 'playwright' ? ` ${fullReport[framework]}` : ''
  return `${who} the ${listOf(words)} of an attempt.${how}`
}

const isPicture = (m: E2EMedia): boolean => m.kind === 'image' || m.kind === 'video'

const noPicture: Record<'failed' | 'passed', Record<Framework, string>> = {
  failed: {
    playwright:
      "No screenshot or video: set screenshot: 'only-on-failure' in the Playwright configuration to save one when a test fails.",
    cypress:
      'No screenshot or video: upload cypress/screenshots, and cypress/videos with video: true, in the artifact of the results.',
  },
  passed: {
    playwright:
      "No screenshot or video: Playwright saves one of a test that passes only with screenshot: 'on' or video: 'on'.",
    cypress:
      'No screenshot or video: Cypress saves one of a test that passes only with cy.screenshot() or video: true.',
  },
}

const noPictureText = (tool: Framework, status: E2EAttempt['status']): string[] => {
  if (status === 'skipped') return []
  return [noPicture[status === 'passed' ? 'passed' : 'failed'][tool]]
}

/** What the open attempt lacks although its tool can give it, or gives for another attempt. */
export const missedText = (told: Told, a: E2EAttempt): string[] => {
  const { run, attempts, specMedia } = told
  const failed = a.status === 'failed' || a.status === 'timed_out'
  const withError = attempts.find((x) => x.machine === a.machine && x.errors.length > 0)
  const given = withError
    ? `the error of ${attemptName(withError).toLowerCase()} only`
    : 'no error for this attempt'
  return [
    ...(failed && a.errors.length === 0 ? [`${frameworkLabel[run.framework]} gives ${given}.`] : []),
    ...(a.steps.length === 0 && !run.unavailable.includes('steps')
      ? ['No step was recorded for this attempt.']
      : []),
    ...(!run.unavailable.includes('media') && ![...a.media, ...specMedia].some(isPicture)
      ? noPictureText(run.framework, a.status)
      : []),
  ]
}

/** The words for a list that the server cut short. */
export const cutText = (left: number): string =>
  `${plural(left, 'more step')} ${left === 1 ? 'was' : 'were'} left out.`
