import type { StepView } from '../../model/types'

/** The text of a log and how many lines of its start are missing. */
export type LogText = { text: string; skipped: number }

/** `done` is part of the key so that the end of a job reads its log once more. */
export type LogKey = {
  repo: string
  id: number
  attempt: number
  job: number
  done: boolean
}

export type LineLevel = 'plain' | 'error' | 'warning' | 'notice' | 'command' | 'debug' | 'group' | 'detail'

export type LogLine = {
  n: number
  text: string
  level: LineLevel
  failing: boolean
  section: number
}

/** The lines `from` to `to` that one step of the job wrote. */
export type LogSection = {
  index: number
  title: string
  from: number
  to: number
  step?: StepView | undefined
}

export type ParsedLog = {
  lines: LogLine[]
  sections: LogSection[]
}
