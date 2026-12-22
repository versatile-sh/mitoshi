import { duration, pct, plural } from '../../lib/format'
import { asRecord, list, num, numOrNull, str, type Json } from '../../model/read'
import type { RunRef } from '../../model/types'
import { readReads, type Reads } from '../performance/reads'

/** The four measures of one period with how many rows each was counted from; null when nothing supports it. */
export type Figures = {
  deploys: number
  perDay: number | null
  changes: number
  leadP50: number | null
  leadP90: number | null
  finished: number
  failures: number
  failurePct: number | null
  restores: number
  unrestored: number
  restoreP50: number | null
}

export type Slot = { at: string; good: number; bad: number; lead: number | null }

export const deployKinds = ['environment', 'workflow', 'branch'] as const
/** What a deploy can be: a deployment to an environment of GitHub, a run of a workflow or a push to a branch. */
export type DeployKind = (typeof deployKinds)[number]

/** What counts as a deploy; `auto` when nobody named it. */
export type Definition = { kind: DeployKind; name: string; auto: boolean }

export type DeployOption = { kind: DeployKind; name: string; count: number; likely: boolean }

export type Outcome = 'success' | 'failed' | 'rolled_back' | 'reverted'

export type Deploy = {
  repo: string
  id: string
  at: string
  doneAt: string
  sha: string
  ref: string
  url: string
  run: RunRef | null
  outcome: Outcome
  changes: number
  restoreS: number | null
}

/** A merged pull request that a deploy carried: `leadS` runs from its first commit to the end of that deploy, `mergeS` to its merge. */
export type DeployedChange = {
  repo: string
  number: number
  title: string
  author: string
  url: string
  deployedAt: string
  leadS: number
  mergeS: number
}

export type RepoDelivery = {
  repo: string
  definition: Definition | null
  reason: 'no_definition' | 'no_deploys' | null
  now: Figures
  options: DeployOption[]
  partialBefore: string | null
  merged: number
  unread: boolean
}

export type Delivery = {
  since: string
  until: string
  now: Figures
  before: Figures | null
  slotS: number
  slots: Slot[]
  measured: number
  repositories: RepoDelivery[]
  deploys: Deploy[]
  changes: DeployedChange[]
  reads: Reads
  pullReads: Reads
}

const figures = (v: unknown): Figures => {
  const r = asRecord(v)
  return {
    deploys: num(r.deploys),
    perDay: numOrNull(r.per_day),
    changes: num(r.changes),
    leadP50: numOrNull(r.lead_p50_s),
    leadP90: numOrNull(r.lead_p90_s),
    finished: num(r.finished),
    failures: num(r.failures),
    failurePct: numOrNull(r.failure_pct),
    restores: num(r.restores),
    unrestored: num(r.unrestored),
    restoreP50: numOrNull(r.restore_p50_s),
  }
}

const kindOf = (v: unknown): DeployKind | null => deployKinds.find((k) => k === v) ?? null

const outcomes: readonly Outcome[] = ['success', 'failed', 'rolled_back', 'reverted']

const definition = (v: unknown): Definition | null => {
  const r = asRecord(v)
  const kind = kindOf(r.kind)
  return kind ? { kind, name: str(r.name), auto: r.auto === true } : null
}

const runOf = (v: unknown): RunRef | null => {
  const r = asRecord(v)
  return num(r.id) > 0
    ? { provider: 'github', repo: str(r.repo), id: num(r.id), attempt: num(r.attempt, 1) }
    : null
}

const deploy =
  (repo: string) =>
  (r: Json): Deploy => ({
    repo: str(r.repo) || repo,
    id: str(r.id),
    at: str(r.at),
    doneAt: str(r.done_at),
    sha: str(r.sha),
    ref: str(r.ref),
    url: str(r.url),
    run: runOf(r.run),
    outcome: outcomes.find((o) => o === r.outcome) ?? 'success',
    changes: num(r.changes),
    restoreS: numOrNull(r.restore_s),
  })

const change =
  (repo: string) =>
  (r: Json): DeployedChange => ({
    repo: str(r.repo) || repo,
    number: num(r.number),
    title: str(r.title),
    author: str(r.author),
    url: str(r.url),
    deployedAt: str(r.deployed_at),
    leadS: num(r.lead_s),
    mergeS: num(r.merge_s),
  })

const report = (r: Json): RepoDelivery => ({
  repo: str(r.repo),
  definition: definition(r.definition),
  reason: r.reason === 'no_definition' || r.reason === 'no_deploys' ? r.reason : null,
  now: figures(r.now),
  options: list(r.options).flatMap((o) => {
    const kind = kindOf(o.kind)
    return kind ? [{ kind, name: str(o.name), count: num(o.count), likely: o.likely === true }] : []
  }),
  partialBefore: str(r.partial_before) || null,
  merged: num(r.merged),
  unread: r.deployments_unread === true,
})

/** Reads `GET /api/delivery`; the lists of the one repository asked for and those over all of them become the same two lists. */
export const readDelivery = (body: unknown): Delivery => {
  const r = asRecord(body)
  const reports = list(r.repositories)
  const of =
    (key: 'deploys' | 'changes') =>
    <T>(row: (repo: string) => (r: Json) => T): T[] => [
      ...list(r[key]).map(row('')),
      ...reports.flatMap((p) => list(p[key]).map(row(str(p.repo)))),
    ]
  return {
    since: str(r.since),
    until: str(r.until),
    now: figures(r.now),
    before: r.before ? figures(r.before) : null,
    slotS: num(r.slot_s, 86_400),
    slots: list(r.slots).map((s) => ({
      at: str(s.at),
      good: num(s.good),
      bad: num(s.bad),
      lead: numOrNull(s.lead_p50_s),
    })),
    measured: num(r.measured),
    repositories: reports.map(report),
    deploys: of('deploys')(deploy),
    changes: of('changes')(change),
    reads: readReads(r.reads),
    pullReads: readReads(r.pull_reads),
  }
}

/** A definition as the address and the server write it: `workflow:Deploy`. */
export const deployText = (d: { kind: DeployKind; name: string }): string => `${d.kind}:${d.name}`

/** Reads `environment:NAME`, `workflow:NAME` or `branch:NAME`; null for anything else. */
export const deployOf = (text: string): { kind: DeployKind; name: string } | null => {
  const cut = text.indexOf(':')
  const kind = kindOf(text.slice(0, Math.max(0, cut)))
  const name = text.slice(cut + 1)
  return kind && name ? { kind, name } : null
}

const nouns: Record<DeployKind, string> = {
  environment: 'environment',
  workflow: 'workflow',
  branch: 'branch',
}

/** A definition as a short name: `workflow release`. */
export const deployName = (d: { kind: DeployKind; name: string }): string => `${nouns[d.kind]} ${d.name}`

/** What one deploy is under a definition, as a sentence. */
export const deployMeaning = (d: Definition): string => {
  switch (d.kind) {
    case 'environment':
      return `A deploy is a GitHub deployment to the environment ${d.name}${d.auto ? ', the one used most, picked because nobody named another' : ''}.`
    case 'workflow':
      return `A deploy is a finished run of the workflow ${d.name}, except those for a pull request.`
    default:
      return `A deploy is a push to the branch ${d.name}: good when every workflow of that commit succeeded.`
  }
}

export type OutcomeLook = { text: string; tone: 'ok' | 'danger'; why: string }

/** How a deploy ended, and why one that ended well can still count as failed. */
export const outcomeLook: Record<Outcome, OutcomeLook> = {
  success: { text: 'Succeeded', tone: 'ok', why: 'It ended well and nothing it carried was undone.' },
  failed: { text: 'Failed', tone: 'danger', why: 'The deploy itself ended with an error.' },
  rolled_back: {
    text: 'Rolled back',
    tone: 'danger',
    why: 'It ended well, and then an older commit was deployed again.',
  },
  reverted: {
    text: 'Reverted',
    tone: 'danger',
    why: 'It ended well, and then a pull request it carried was reverted.',
  },
}

/** The deploys that count as failed. */
export const failuresOf = (deploys: readonly Deploy[]): Deploy[] =>
  deploys.filter((d) => d.outcome !== 'success')

/** A number of deploys a day as people say it: per day from one, per week or per month below. */
export const pace = (perDay: number): { value: string; per: string } => {
  const [n, per] =
    perDay >= 1 ? [perDay, 'a day'] : perDay * 7 >= 1 ? [perDay * 7, 'a week'] : [perDay * 30, 'a month']
  return { value: n >= 10 ? String(Math.round(n)) : String(Number(n.toFixed(1))), per }
}

/** A span that can last days: `3d 8h` from two days on, else as every duration. */
export const span = (s: number): string => {
  if (s < 2 * 86_400) return duration(s)
  const hours = Math.round(s / 3600)
  return `${Math.floor(hours / 24)}d ${hours % 24}h`
}

export type Reading = { value: string | null; sub: string }

const was = (text: string | null): string => (text === null ? '' : `; ${text} before`)

/** The four figures as text: the value, or null when nothing supports it, and the rows it was counted from beside the period before. */
export const readings = (
  now: Figures,
  before: Figures | null,
): { deploys: Reading; lead: Reading; failures: Reading; restore: Reading } => {
  const none = 'No deploy finished in this range'
  const rate = now.perDay === null ? null : pace(now.perDay)
  return {
    deploys: {
      value: rate && now.deploys > 0 ? `${rate.value} ${rate.per}` : now.finished > 0 ? '0' : null,
      sub:
        now.finished > 0
          ? `${plural(now.deploys, 'deploy')}${was(before ? String(before.deploys) : null)}`
          : none,
    },
    lead: {
      value: now.leadP50 === null ? null : span(now.leadP50),
      sub:
        now.leadP50 === null
          ? now.finished > 0
            ? 'No deploy carried a merged pull request'
            : none
          : `${plural(now.changes, 'change')}${was(before && before.leadP50 !== null ? span(before.leadP50) : null)}`,
    },
    failures: {
      value: now.failurePct === null ? null : pct(now.failurePct, 1),
      sub:
        now.failurePct === null
          ? none
          : `${now.failures} of ${plural(now.finished, 'deploy')}${was(before && before.failurePct !== null ? pct(before.failurePct, 1) : null)}`,
    },
    restore: {
      value: now.restoreP50 === null ? null : span(now.restoreP50),
      sub:
        now.finished === 0
          ? none
          : now.failures === 0
            ? 'No deploy failed'
            : `${now.restores} restored, ${now.unrestored} not yet${was(before && before.restoreP50 !== null ? span(before.restoreP50) : null)}`,
    },
  }
}
