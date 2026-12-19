import type { JobView } from '../../model/types'
import type { DeliveryKind, Failure, FailureKind } from './types'

const kindRank: Record<FailureKind, number> = {
  infra: 0,
  timeout: 1,
  build: 2,
  dependency: 3,
  permission: 4,
  test: 5,
  lint: 6,
  unknown: 7,
  cancelled: 8,
  gate: 9,
}

export const kindLabel: Record<FailureKind, string> = {
  test: 'Test',
  lint: 'Lint',
  build: 'Build',
  timeout: 'Timeout',
  cancelled: 'Cancelled',
  infra: 'Runner',
  dependency: 'Dependency',
  permission: 'Permission',
  unknown: 'Unknown',
  gate: 'Gate',
}

export const deliveryLabel: Record<DeliveryKind, string> = {
  webhook_failed: 'Webhook delivery failed',
  webhook_missing: 'Webhook never arrived',
  runner_offline: 'Runner offline',
  queued_too_long: 'Queued too long',
  rate_limited: 'GitHub rate limit',
}

export const impact = (f: Failure, critical: ReadonlySet<number>): number =>
  (f.flaky ? 100 : 0) + (critical.has(f.job_id) ? 0 : 20) + kindRank[f.kind]

/** Splits the failures into the ones that count and the ones of a quarantined test, which are shown apart. */
export const splitQuarantined = (
  failures: readonly Failure[],
): { active: Failure[]; quarantined: Failure[] } => ({
  active: failures.filter((f) => f.quarantined !== true),
  quarantined: failures.filter((f) => f.quarantined === true),
})

export type FailureGroup = { jobId: number; jobName: string; failures: Failure[] }

export const groupFailures = (failures: readonly Failure[], jobs: readonly JobView[]): FailureGroup[] => {
  const critical = new Set(jobs.filter((j) => j.critical).map((j) => j.id))
  const names = new Map(jobs.map((j) => [j.id, j.name]))
  const sorted = failures.toSorted((a, b) => impact(a, critical) - impact(b, critical))
  const groups = new Map<number, FailureGroup>()
  for (const f of sorted) {
    const g = groups.get(f.job_id) ?? {
      jobId: f.job_id,
      jobName: names.get(f.job_id) ?? `job ${f.job_id}`,
      failures: [],
    }
    g.failures.push(f)
    groups.set(f.job_id, g)
  }
  return [...groups.values()]
}

const signal = /(--- FAIL|panic:|\bFAIL\b|\berror\b|\bError\b|✗|×)/

export const focusIndex = (f: Pick<Failure, 'file' | 'line'>, excerpt: readonly string[]): number => {
  if (f.file && f.line) {
    const base = f.file.split('/').at(-1) ?? f.file
    const at = excerpt.findIndex((l) => l.includes(`${base}:${f.line}`))
    if (at >= 0) return at
  }
  return excerpt.findIndex((l) => signal.test(l))
}

export const locator = (f: Failure): string =>
  f.test ?? (f.file ? `${f.file}${f.line ? `:${f.line}` : ''}` : '')

export const failureMarkdown = (f: Failure): string =>
  [
    `**${kindLabel[f.kind]}${f.tool ? ` (${f.tool})` : ''}: ${f.title}**`,
    locator(f) ? `\`${locator(f)}\`` : '',
    f.message,
    f.excerpt?.length ? `\`\`\`\n${f.excerpt.join('\n')}\n\`\`\`` : '',
    f.hint ? `Hint: ${f.hint}` : '',
  ]
    .filter(Boolean)
    .join('\n\n')
