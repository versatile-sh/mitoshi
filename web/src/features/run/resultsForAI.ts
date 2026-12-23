import type { Diagnosis } from '../diagnosis/types'
import type { E2ECauses } from '../e2e/types'

export type Read = { failures: Diagnosis | undefined; tests: E2ECauses | undefined }

const failuresOf = (read: Diagnosis | undefined): object => {
  if (!read) return { failures: { error: 'The failures of the jobs could not be read.' } }
  return read.failures?.length ? { failures: read.failures } : {}
}

const testsOf = (read: E2ECauses | undefined): object => {
  if (!read)
    return { tests: { error: 'The failed tests could not be read, or are not open to this reader.' } }
  return read.total === 0 ? {} : { tests: { causes: read.causes, causes_total: read.total } }
}

/** A run as JSON for an assistant: what failed first, in the order of the Failures tab, then its analysis and why its tests failed. What could not be read says so. */
export const resultsForAI = (analysis: object, { failures, tests }: Read): string =>
  JSON.stringify({ ...failuresOf(failures), ...analysis, ...testsOf(tests) }, null, 2)
