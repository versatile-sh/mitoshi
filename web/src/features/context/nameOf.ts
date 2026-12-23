import { testName } from './copies'
import type { Held } from './held'
import type { Thing } from './target'

/** What a thing is called in a sentence: by its own name when it is known, else by its number or its address. */
export const nameOf = (thing: Thing, { run, job, step, test }: Held): string => {
  switch (thing.kind) {
    case 'run':
      return `run ${thing.run.id}${run?.workflow ? ` of ${run.workflow}` : ''}`
    case 'job':
      return `job ${job?.name ?? thing.job}`
    case 'step':
      return `step ${step?.name ?? thing.step}`
    case 'line':
      return `line ${thing.line}`
    case 'test':
      return test ? `test ${testName(test)}` : 'this test'
    case 'pr':
      return `pull request ${thing.number}`
    case 'file':
      return `file ${thing.file}`
    case 'workflow':
      return `workflow ${thing.workflow}`
    case 'repo':
      return `repository ${thing.repo}`
    default:
      return 'this page'
  }
}
