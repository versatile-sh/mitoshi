import { readsLine, seenJobs, type Seen } from '../performance/reads'
import type { CostWindow } from './window'

/** What a panel about the cost of the range says when nothing in it cost anything. */
export const noCost = (data: CostWindow): { title: string; why: string; seen: Seen } => ({
  title: 'No cost in this range',
  why: 'It is counted from the jobs of finished runs, at your prices.',
  seen: seenJobs(data.coverage, readsLine(data.reads)),
})
