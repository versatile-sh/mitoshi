export type LogText = { text: string }

export type LogKey = {
  repo: string
  id: number
  attempt: number
  job: number
  phase: 'running' | 'done'
}

export type LineLevel = 'plain' | 'error' | 'warning' | 'notice' | 'command' | 'debug'

export type LogLine = {
  n: number
  text: string
  level: LineLevel
  failing: boolean
  section: number
}

export type LogSection = {
  index: number
  title: string
  from: number
  to: number
}

export type ParsedLog = {
  lines: LogLine[]
  sections: LogSection[]
}
