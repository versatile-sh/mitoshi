import { str } from '../../model/read'
import { isPlainRecord } from '../../lib/record'
import { readProviders } from '../login/read'
import type {
  Access,
  BindingKind,
  BindingRow,
  Condition,
  DecisionRow,
  GrantRow,
  Policy,
  PolicyRule,
  Resolution,
  RoleRow,
  UserRow,
} from './types'

const strings = (v: unknown): string[] =>
  Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : []

export const conditionsOf = (v: unknown): Condition[] => {
  if (!isPlainRecord(v)) return []
  return Object.keys(v)
    .map((label) => ({ label: label.replaceAll('_', ' '), values: strings(v[label]) }))
    .filter((c) => c.values.length > 0)
}

const readRule = (v: unknown, index: number): PolicyRule | null => {
  if (!isPlainRecord(v) || (v['effect'] !== 'allow' && v['effect'] !== 'deny')) return null
  return {
    id: str(v['id']) || `rule-${index + 1}`,
    effect: v['effect'],
    subject: conditionsOf(v['subject']),
    resource: conditionsOf(v['resource']),
    actions: strings(v['actions']),
  }
}

const readRoles = (v: unknown): RoleRow[] =>
  isPlainRecord(v) ? Object.keys(v).map((name) => ({ name, actions: strings(v[name]) })) : []

/** Narrows the policy part of the access document; null when it has neither roles nor rules. */
export const readPolicy = (body: unknown): Policy | null => {
  if (!isPlainRecord(body)) return null
  const rules = Array.isArray(body['rules'])
    ? body['rules'].map(readRule).filter((r): r is PolicyRule => r !== null)
    : []
  const roles = readRoles(body['roles'])
  if (rules.length === 0 && roles.length === 0) return null
  return { roles, rules }
}

export const bindingKinds: BindingKind[] = ['group', 'github_team', 'github_org', 'email_domain']

const kindOf = (v: Record<string, unknown>): BindingKind | null =>
  bindingKinds.find((k) => str(v[k]) !== '') ?? null

const readBinding = (v: unknown): BindingRow | null => {
  if (!isPlainRecord(v)) return null
  const kind = kindOf(v)
  const provider = str(v['provider'])
  const role = str(v['role'])
  if (!kind || !provider || !role) return null
  const repos = v['repos']
  return {
    provider,
    kind,
    value: str(v[kind]),
    role,
    repos: typeof repos === 'string' ? [repos] : strings(repos),
    withoutGitHub: v['without_github'] === true,
  }
}

/** The wire form of one binding: exactly one condition key, and repos only when it limits the grant. */
export const bindingToWire = (b: BindingRow): Record<string, unknown> => ({
  provider: b.provider,
  [b.kind]: b.value.trim(),
  role: b.role,
  ...(b.repos.length > 0 ? { repos: b.repos } : {}),
  ...(b.withoutGitHub ? { without_github: true } : {}),
})

const readGrant = (v: unknown): GrantRow | null =>
  isPlainRecord(v) && str(v['role'])
    ? {
        role: str(v['role']),
        repos: strings(v['repos']),
        source: str(v['source']),
        withoutGitHub: v['without_github'] === true,
      }
    : null

const readGrants = (v: unknown): GrantRow[] =>
  Array.isArray(v) ? v.map(readGrant).filter((g): g is GrantRow => g !== null) : []

const readUser = (v: unknown): UserRow | null => {
  if (!isPlainRecord(v)) return null
  const login = str(v['login'])
  const sub = str(v['sub'])
  if (!login && !sub) return null
  return {
    login,
    sub,
    email: str(v['email']),
    provider: str(v['provider']),
    roles: strings(v['roles']),
    grants: readGrants(v['grants']),
    since: str(v['since']),
    withoutGitHub: v['without_github'] === true,
  }
}

const list = <T>(v: unknown, read: (x: unknown) => T | null): T[] =>
  Array.isArray(v) ? v.map(read).filter((x): x is T => x !== null) : []

/** Narrows `GET /api/admin/access`; null when the body is not the access document. */
export const readAccess = (body: unknown): Access | null => {
  if (!isPlainRecord(body) || !Array.isArray(body['providers'])) return null
  return {
    providers: readProviders(body['providers']),
    bindings: list(body['bindings'], readBinding),
    users: list(body['users'], readUser),
    policy: readPolicy(body['policy']),
    roleNames: strings(body['role_names']),
    editable: body['editable'] === true,
    persistent: body['persistent'] === true,
    version: typeof body['version'] === 'number' ? body['version'] : 0,
    appReads: body['app_reads'] === true,
  }
}

const readDecision = (v: unknown): DecisionRow | null =>
  isPlainRecord(v) && str(v['action'])
    ? { action: str(v['action']), allow: v['allow'] === true, rule: str(v['rule']) }
    : null

/** Narrows `GET /api/admin/access/resolve`; null when the body is not a resolution. */
export const readResolution = (body: unknown): Resolution | null => {
  if (!isPlainRecord(body) || !Array.isArray(body['grants'])) return null
  return {
    grants: readGrants(body['grants']),
    roles: strings(body['roles']),
    access: body['access'] === true,
    decisions: list(body['decisions'], readDecision),
    note: str(body['note']),
  }
}
