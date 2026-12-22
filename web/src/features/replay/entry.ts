import type { RunKey } from '../../api/api'
import { runHref } from '../../app/route'
import type { E2EAttempt, E2EMedia } from '../e2e/types'

/** The recording of an attempt, if its report holds one. */
export const recordingOf = (a: E2EAttempt | undefined): E2EMedia | undefined => a?.media.find((m) => m.replay)

/** The address of the recording of one attempt of a test, at the step that failed. */
export const replayHref = (run: RunKey, test: string, retry: number): string =>
  runHref(run, { tab: 'tests', tests: { test, retry, replay: { step: 0 } } })
