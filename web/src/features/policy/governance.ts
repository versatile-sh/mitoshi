import { str } from '../../model/read'
import { isPlainRecord } from '../../lib/record'

export type PolicyRuleView = {
  id: string
  effect: 'allow' | 'deny'
  subject: string[]
  resource: string[]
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

const describe = (v: unknown): string[] => {
  if (!isPlainRecord(v)) return []
  const out: string[] = []
  for (const [k, x] of Object.entries(v)) {
    if (Array.isArray(x) && x.length > 0) out.push(`${k}: ${strings(x).join(', ')}`)
    else if (isPlainRecord(x) && Object.keys(x).length > 0)
      out.push(
        `${k}: ${Object.entries(x)
          .map(([n, vals]) => `${n}=${strings(vals).join('|')}`)
          .join(', ')}`,
      )
  }
  return out
}

/** Reads GET /api/admin/policy/rules; null when the body is not a policy view. */
export const readPolicyView = (body: unknown): PolicyView | null => {
  if (!isPlainRecord(body) || !Array.isArray(body['rules'])) return null
  const roles = isPlainRecord(body['roles']) ? body['roles'] : {}
  const grants = isPlainRecord(body['grants']) ? body['grants'] : {}
  const names = [...new Set([...Object.keys(roles), ...Object.keys(grants)])].toSorted()
  return {
    version: int(body['version']),
    roles: names.map((name) => ({ name, groups: strings(roles[name]), grants: strings(grants[name]) })),
    rules: body['rules'].filter(isPlainRecord).map((r) => ({
      id: str(r['id']),
      effect: r['effect'] === 'deny' ? 'deny' : 'allow',
      subject: describe(r['subject']),
      resource: describe(r['resource']),
      actions: strings(r['actions']),
    })),
  }
}

export type CheckInput = {
  login: string
  email: string
  groups: string
  action: string
  owner: string
  name: string
  topics: string
  visibility: string
}

export type CheckResult = {
  allow: boolean
  rule: string
  reason: string
  roles: string[]
  matched: PolicyRuleView | null
}

const list = (v: string): string[] =>
  v
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean)

/** The JSON body of POST /api/admin/policy/check for the form values. */
export const checkBody = (i: CheckInput): Record<string, unknown> => ({
  subject: { login: i.login.trim(), email: i.email.trim(), groups: list(i.groups) },
  action: i.action,
  resource: { owner: i.owner.trim(), name: i.name.trim(), topics: list(i.topics), visibility: i.visibility },
})

export const readCheck = (body: unknown): CheckResult | null => {
  if (!isPlainRecord(body) || typeof body['allow'] !== 'boolean') return null
  const m = body['matched']
  return {
    allow: body['allow'],
    rule: str(body['rule']),
    reason: str(body['reason']),
    roles: strings(body['roles']),
    matched: isPlainRecord(m)
      ? {
          id: str(m['id']),
          effect: m['effect'] === 'deny' ? 'deny' : 'allow',
          subject: describe(m['subject']),
          resource: describe(m['resource']),
          actions: strings(m['actions']),
        }
      : null,
  }
}

export const policyActions = ['read_runs', 'read_samples', 'read_analysis', 'export', 'admin_audit'] as const
