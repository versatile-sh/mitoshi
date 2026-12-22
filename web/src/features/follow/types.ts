import type { Conclusion, Status } from '../../model/types'

/** A place outside the page that can be told how a followed run ended. */
export type FollowSink = { name: string; kind: string }

/** A run somebody asked to hear about, with the little that says how far it is. */
export type Follow = {
  repo: string
  id: number
  attempt: number
  number: number
  workflow: string
  title: string
  branch: string
  status: Status
  conclusion: Conclusion
  startedAt: string
  endedAt: string
  jobsDone: number
  jobsTotal: number
  jobsFailed: number
  expectedS: number
  sinks: string[]
  note: string
}

export type Follows = { limit: number; sinks: FollowSink[]; follows: Follow[] }
