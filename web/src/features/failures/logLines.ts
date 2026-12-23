import { excerptOf, hintOf, type Excerpt } from '../diagnosis/derive'
import type { Failure } from '../diagnosis/types'
import type { Cause } from './report'

/** The failure of a run that a cause stands for: the server gives both the same words. */
export const failureOf = (failures: readonly Failure[], cause: Cause): Failure | undefined =>
  failures.find((f) => f.kind === cause.kind && f.title === cause.title && (f.test ?? '') === cause.test)

/** A failure of a run that is in no report yet, as a cause. */
export const causeOf = (f: Failure, repo: string): Cause => ({
  kind: f.kind,
  repo,
  tool: f.tool ?? '',
  rule: f.rule ?? '',
  title: f.title,
  test: f.test ?? '',
  file: f.file ?? '',
  message: f.message,
  hint: f.hint,
})

const MOST_LINES = 20

/** The log lines to show for a cause: the ones around the failure without the marks of the runner, else the line the cause was read from. */
export const logLinesOf = (cause: Cause, failure: Failure | undefined): Excerpt => {
  const around = failure ? excerptOf(failure, MOST_LINES) : undefined
  return around?.lines.length ? around : { lines: (cause.message || cause.title).split('\n'), focus: 0 }
}

/** What to do about a cause; its log lines stand above the advice. */
export const nextOf = (cause: Cause): string => hintOf(cause, 'the lines above')
