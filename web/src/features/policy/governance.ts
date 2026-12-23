import { isPlainRecord } from '../../lib/record'
import { str } from '../../model/read'
import { roleName } from '../access/words'

export type PolicyRuleView = {
  id: string
  effect: 'allow' | 'deny'
  /** True when it asks for a role, so that without actions of its own it gives what the role may do. */
  byRole: boolean
  /** What has to be true of the person, one condition each; empty when everyone fits. */
  who: string[]
  /** What has to be true of the repository; empty when every one fits. */
  where: string[]
  actions: string[]
}

export type PolicyView = {
  version: number
  roles: { name: string; groups: string[]; grants: string[] }[]
  rules: PolicyRuleView[]
}

const int = (v: unknown): number => (typeof v === 'number' && Number.isFinite(v) ? v : 0)

const strings = (v: unknown): string[] =>
  Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : []

const either = (v: readonly string[]): string =>
  v.length < 2 ? v.join('') : `${v.slice(0, -1).join(', ')} or ${v.at(-1) ?? ''}`

const said = (what: string, v: unknown, word: (x: string) => string = (x) => x): string[] => {
  const all = strings(v).map(word)
  return all.length === 0 ? [] : [`${what} ${either(all)}`]
}

const whoIn = (v: unknown): string[] => {
  if (!isPlainRecord(v)) return []
  const claims = isPlainRecord(v['claims']) ? Object.entries(v['claims']) : []
  return [
    ...said('Role', v['roles'], roleName),
    ...said('Group', v['groups']),
    ...said('Not in group', v['not_groups']),
    ...said('Address at', v['email_domains']),
    ...said('Only', v['logins']),
    ...claims.map(([name, vals]) => `${name} is ${either(strings(vals))}`),
  ]
}

const whereIn = (v: unknown): string[] => {
  if (!isPlainRecord(v)) return []
  return [
    ...said('Owner', v['owners']),
    ...said('Named', v['repos']),
    ...said('Topic', v['topics']),
    ...said('Visibility', v['visibility']),
  ]
}

const readRule = (r: Record<string, unknown>): PolicyRuleView => ({
  id: str(r['id']),
  effect: r['effect'] === 'deny' ? 'deny' : 'allow',
  byRole: isPlainRecord(r['subject']) && strings(r['subject']['roles']).length > 0,
  who: whoIn(r['subject']),
  where: whereIn(r['resource']),
  actions: strings(r['actions']),
})

/** Reads GET /api/admin/policy/rules; null when the body is not a policy view. */
export const readPolicyView = (body: unknown): PolicyView | null => {
  if (!isPlainRecord(body) || !Array.isArray(body['rules'])) return null
  const roles = isPlainRecord(body['roles']) ? body['roles'] : {}
  const grants = isPlainRecord(body['grants']) ? body['grants'] : {}
  const names = [...new Set([...Object.keys(roles), ...Object.keys(grants)])].toSorted()
  return {
    version: int(body['version']),
    roles: names.map((name) => ({ name, groups: strings(roles[name]), grants: strings(grants[name]) })),
    rules: body['rules'].filter(isPlainRecord).map(readRule),
  }
}

/** The rules that hold every word of a search, each with its place in the file. */
export const rulesNamed = (
  rules: readonly PolicyRuleView[],
  query: string,
): { rule: PolicyRuleView; at: number }[] => {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean)
  return rules
    .map((rule, i) => ({ rule, at: i + 1 }))
    .filter(({ rule }) => {
      const all = [rule.id, rule.effect, ...rule.who, ...rule.where, ...rule.actions].join(' ').toLowerCase()
      return words.every((w) => all.includes(w))
    })
}

export type CheckInput = {
  login: string
  email: string
  groups: string
  action: string
  /** The owner, a slash and the name. */
  repo: string
  topics: string
  visibility: string
}

export type CheckResult = {
  allow: boolean
  rule: string
  reason: string
  roles: string[]
}

const list = (v: string): string[] =>
  v
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean)

/** The JSON body of POST /api/admin/policy/check for the form values. */
export const checkBody = (i: CheckInput): Record<string, unknown> => {
  const [owner = '', name = ''] = i.repo.trim().split('/')
  return {
    subject: { login: i.login.trim(), email: i.email.trim(), groups: list(i.groups) },
    action: i.action,
    resource: { owner, name, topics: list(i.topics), visibility: i.visibility },
  }
}

/** What the form still needs before it can be asked: a person who can be recognised and a whole repository name. */
export const checkMissing = (i: CheckInput): string => {
  if ([i.login, i.email, i.groups].every((v) => v.trim() === ''))
    return 'Say who: a login, an address or a group.'
  return /^[^/\s]+\/[^/\s]+$/.test(i.repo.trim()) ? '' : 'Write the repository, as in acme/web.'
}

export const readCheck = (body: unknown): CheckResult | null => {
  if (!isPlainRecord(body) || typeof body['allow'] !== 'boolean') return null
  return {
    allow: body['allow'],
    rule: str(body['rule']),
    reason: str(body['reason']),
    roles: strings(body['roles']),
  }
}

/** What a person can want to do with a repository, in the order in which a role grows. */
export const policyActions = [
  'read_runs',
  'read_samples',
  'read_analysis',
  'export',
  'use_ai',
  'act_github',
  'admin_audit',
] as const
