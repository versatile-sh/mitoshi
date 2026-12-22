import { plural } from '../../lib/format'
import { own } from '../../lib/own'
import { attemptName } from './derive'
import { errorParts } from './errorText'
import type { E2EAttempt, E2EError, E2EMedia, E2ERun, E2ETest, Framework } from './types'
import { fullReport, listText, reportName, sentences, stackName, stackOf } from './stacks'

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

const absentWords = ({ run, attempts, specMedia }: Told): string[] => {
  const none = (has: (a: E2EAttempt) => boolean): boolean => !attempts.some(has)
  const { browser } = stackOf(run.framework)
  const noMedia =
    browser && run.unavailable.includes('media') && specMedia.length === 0 && none((a) => a.media.length > 0)
  const noSteps = browser && run.unavailable.includes('steps') && none((a) => a.steps.length > 0)
  return [
    ...(noSteps ? ['steps'] : []),
    ...(none((a) => a.started_at !== null) ? ['start'] : []),
    ...(none((a) => a.duration_ms !== null) ? ['time'] : []),
    ...(browser && none((a) => a.worker !== null) ? ['worker'] : []),
    ...(noMedia ? ['screenshots', 'video'] : []),
  ]
}

/** The facts no attempt of this test has, said once with the way to get them when there is one; empty when the report has them all. Steps, workers and pictures are facts of a browser test only. */
export const absentText = (told: Told): string => {
  const { framework, limited } = told.run
  const words = absentWords(told)
  if (words.length === 0) return ''
  const brief = limited && told.test.retries === null
  const who = brief ? `${reportName(told.run)} does not carry` : `${stackName(framework)} does not report`
  return sentences(
    `${who} the ${listText(words, 'or')} of an attempt.`,
    brief || framework === 'playwright' ? fullReport(framework) : '',
  )
}

const isPicture = (m: E2EMedia): boolean => m.kind === 'image' || m.kind === 'video'

const noPicture: Record<'failed' | 'passed', Readonly<Record<string, string>>> = {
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
  const text = own(noPicture[status === 'passed' ? 'passed' : 'failed'], tool)
  return text && status !== 'skipped' ? [text] : []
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
    ...(failed && a.errors.length === 0 ? [`${stackName(run.framework)} gives ${given}.`] : []),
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
