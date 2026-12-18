import { isRecord, str } from '../settings/read'
import type { Condition, Policy, PolicyRule, RoleRow } from './types'

const strings = (v: unknown): string[] =>
  Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : []

export const conditionsOf = (v: unknown): Condition[] => {
  if (!isRecord(v)) return []
  return Object.keys(v)
    .map((label) => ({ label: label.replaceAll('_', ' '), values: strings(v[label]) }))
    .filter((c) => c.values.length > 0)
}

const readRule = (v: unknown, index: number): PolicyRule | null => {
  if (!isRecord(v) || (v['effect'] !== 'allow' && v['effect'] !== 'deny')) return null
  return {
    id: str(v['id']) || `rule-${index + 1}`,
    effect: v['effect'],
    subject: conditionsOf(v['subject']),
    resource: conditionsOf(v['resource']),
    actions: strings(v['actions']),
  }
}

const readRoles = (v: unknown): RoleRow[] =>
  isRecord(v) ? Object.keys(v).map((name) => ({ name, actions: strings(v[name]) })) : []

/** Narrows the proposed `GET /api/admin/policy` body; null when it has neither roles nor rules. */
export const readPolicy = (body: unknown): Policy | null => {
  if (!isRecord(body)) return null
  const rules = Array.isArray(body['rules'])
    ? body['rules'].map(readRule).filter((r): r is PolicyRule => r !== null)
    : []
  const roles = readRoles(body['roles'])
  if (rules.length === 0 && roles.length === 0) return null
  return { roles, rules }
}
