import { useMemo } from 'react'
import type { RunSummary } from '../model/types'
import { replaceSearch, useSearch } from './urlState'

export const variableKeys = ['repo', 'workflow', 'branch', 'event', 'actor'] as const
export type VarKey = (typeof variableKeys)[number]
export type Variables = Record<VarKey, string[]>

export const variableLabel: Record<VarKey, string> = {
  repo: 'Repository',
  workflow: 'Workflow',
  branch: 'Branch',
  event: 'Event',
  actor: 'Actor',
}

const param = (k: VarKey): string => `var-${k}`

export const readVariables = (search: string): Variables => {
  const q = new URLSearchParams(search)
  const get = (k: VarKey) => q.getAll(param(k)).filter(Boolean)
  return {
    repo: get('repo'),
    workflow: get('workflow'),
    branch: get('branch'),
    event: get('event'),
    actor: get('actor'),
  }
}

export const writeVariable = (q: URLSearchParams, key: VarKey, values: string[]): void => {
  q.delete(param(key))
  for (const v of values) q.append(param(key), v)
}

export const setVariable = (key: VarKey, values: string[]): void =>
  replaceSearch((q) => writeVariable(q, key, values))

export const clearVariables = (): void =>
  replaceSearch((q) => {
    for (const k of variableKeys) q.delete(param(k))
  })

export const useVariables = (): Variables => {
  const search = useSearch()
  return useMemo(() => readVariables(search), [search])
}

export const activeCount = (v: Variables): number => variableKeys.filter((k) => v[k].length > 0).length

const oneOf = (picked: string[], value: string | undefined): boolean =>
  picked.length === 0 || (value !== undefined && picked.includes(value))

export const matchesRepo = (repo: string, v: Variables): boolean => oneOf(v.repo, repo)

export const matchesRun = (r: RunSummary, v: Variables): boolean =>
  oneOf(v.repo, r.repo) &&
  oneOf(v.workflow, r.workflow) &&
  oneOf(v.branch, r.branch) &&
  oneOf(v.event, r.event) &&
  oneOf(v.actor, r.actor)
