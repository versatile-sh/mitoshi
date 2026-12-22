import type { E2ECauses } from '../e2e/types'

/** The analysis of a run as JSON for an assistant, with why its tests failed when some did, or that nobody could read it. */
export const resultsForAI = (analysis: object, causes: E2ECauses | undefined): string => {
  const tests = causes
    ? { causes: causes.causes, causes_total: causes.total }
    : { error: 'The failed tests could not be read, or are not open to this reader.' }
  return JSON.stringify(causes?.total === 0 ? analysis : { ...analysis, tests }, null, 2)
}
