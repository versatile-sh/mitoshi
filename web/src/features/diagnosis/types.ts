import type { Freshness } from '../../model/types'

export type FailureKind =
  | 'test'
  | 'lint'
  | 'build'
  | 'timeout'
  | 'cancelled'
  | 'infra'
  | 'dependency'
  | 'permission'
  | 'unknown'
  | 'gate'

export type Failure = {
  id: string
  job_id: number
  job_ids?: number[]
  count?: number
  upstream?: string[]
  step_number?: number
  kind: FailureKind
  gate?: boolean
  tool?: string
  rule?: string
  title: string
  test?: string
  file?: string
  line?: number
  message: string
  excerpt: string[] | null
  log_line?: number
  first_seen_run?: number
  flaky?: boolean
  quarantined?: boolean
  hint: string
}

export type AnnotationLevel = 'failure' | 'warning' | 'notice'

export type Annotation = {
  job_id: number
  level: AnnotationLevel
  path?: string
  start_line?: number
  end_line?: number
  title?: string
  message: string
  url?: string
}

export type DeliveryKind =
  | 'webhook_failed'
  | 'webhook_missing'
  | 'runner_offline'
  | 'queued_too_long'
  | 'rate_limited'

export type DeliveryIssue = {
  kind: DeliveryKind
  detail: string
  at: string
  delivery_id?: string
}

export type Diagnosis = Freshness & {
  failures: Failure[] | null
  annotations: Annotation[] | null
  delivery: DeliveryIssue[] | null
}
