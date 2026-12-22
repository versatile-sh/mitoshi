import { focusIndex } from '../diagnosis/derive'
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
  title: f.title,
  test: f.test ?? '',
  file: f.file ?? '',
  message: f.message,
  hint: f.hint,
})

export type LogLines = { lines: string[]; focus: number }

/** The log lines to show for a cause: the ones around the failure, else the line the cause was read from. */
export const logLinesOf = (cause: Cause, failure: Failure | undefined): LogLines => {
  const around = failure?.excerpt ?? []
  if (failure && around.length > 0) return { lines: around, focus: focusIndex(failure, around) }
  return { lines: (cause.message || cause.title).split('\n'), focus: 0 }
}

export type TextPart = { text: string; code: boolean }

/** A sentence cut at its backticks, so that a command in it can be set as code. */
export const codeParts = (text: string): TextPart[] =>
  text
    .split('`')
    .map((part, i, all) => ({ text: part, code: i % 2 === 1 && i < all.length - 1 }))
    .filter((p) => p.text !== '')
