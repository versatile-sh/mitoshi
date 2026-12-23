import { narrowedTo, narrowKeysOf, scopeIn } from './narrow'

export const tuningTabs = ['next', 'what-if', 'runners', 'storage', 'waste'] as const
/** The views of the Tuning page; the next changes are the default and are not written. */
export type TuningTab = (typeof tuningTabs)[number]

export const costBys = ['repositories', 'workflows', 'runners'] as const
/** How the cost of a day is stacked. */
export type CostBy = (typeof costBys)[number]

export const costLists = [...costBys, 'jobs', 'budgets'] as const
/** What the table of the Cost page lists; the repositories are the default and are not written. */
export type CostList = (typeof costLists)[number]

export const deliveryLists = ['repositories', 'deploys', 'changes', 'failures'] as const
/** The list a figure of the Delivery page was counted from; without one the page picks the repositories, or the deploys of the only one. */
export type DeliveryList = (typeof deliveryLists)[number]

const MAX_EDITS = 32

/** The pages of the Performance group. `only`, `workflow` and `ref` are what the filters of every page narrow one to; none of them opens a repository by itself. */
export type PerformanceRoute =
  | { name: 'trends'; only?: string; workflow?: string }
  | { name: 'queue'; only?: string; label?: string; target?: number }
  | { name: 'cost'; only?: string; workflow?: string; ref?: string; by?: CostList }
  | { name: 'delivery'; only?: string; deploy?: string; list?: DeliveryList }
  | { name: 'tuning'; tab?: TuningTab; only?: string; workflow?: string; edits?: string[] }

const oneOf = <T extends string>(list: readonly T[], v: string | null): T | undefined =>
  list.find((x) => x === v)

const seconds = (v: string | null): number | undefined => {
  const n = v !== null && /^\d{1,5}$/.test(v) ? Number(v) : 0
  return n > 0 ? n : undefined
}

/** The page of the Performance group an address names, or null when it names none of them. */
export const performanceRoute = (
  head: string,
  query: URLSearchParams,
  common: URLSearchParams,
): PerformanceRoute | null => {
  const scope = scopeIn(common, narrowKeysOf(head))
  switch (head) {
    case 'trends':
      return { name: 'trends', ...scope }
    case 'queue': {
      const label = query.get('label')
      const target = seconds(query.get('target'))
      return { name: 'queue', ...scope, ...(label ? { label } : {}), ...(target ? { target } : {}) }
    }
    case 'cost': {
      const by = oneOf(costLists, query.get('by'))
      return { name: 'cost', ...scope, ...(by && by !== 'repositories' ? { by } : {}) }
    }
    case 'delivery': {
      const deploy = query.get('deploy') || undefined
      const list = oneOf(deliveryLists, query.get('list'))
      return {
        name: 'delivery',
        ...scope,
        ...(deploy ? { deploy } : {}),
        ...(list ? { list } : {}),
      }
    }
    case 'tuning': {
      const tab = oneOf(tuningTabs, query.get('tab'))
      const edits =
        tab === 'what-if' && scope.workflow ? query.getAll('edit').filter(Boolean).slice(0, MAX_EDITS) : []
      return {
        name: 'tuning',
        ...(tab && tab !== 'next' ? { tab } : {}),
        ...scope,
        ...(edits.length ? { edits } : {}),
      }
    }
    default:
      return null
  }
}

type Said = [key: string, value: string | undefined]

const ownOf = (r: PerformanceRoute): Said[] => {
  switch (r.name) {
    case 'trends':
      return []
    case 'queue':
      return [
        ['label', r.label],
        ['target', r.target ? String(r.target) : undefined],
      ]
    case 'cost':
      return [['by', r.by === 'repositories' ? undefined : r.by]]
    case 'delivery':
      return [
        ['deploy', r.only && r.deploy],
        ['list', r.list],
      ]
    default:
      return [
        ['tab', r.tab === 'next' ? undefined : r.tab],
        ...(r.tab === 'what-if' && r.workflow ? (r.edits ?? []) : []).map((e): Said => ['edit', e]),
      ]
  }
}

/** The address of a page of the Performance group. */
export const performanceHref = (r: PerformanceRoute): string => {
  const q = new URLSearchParams()
  for (const [key, value] of ownOf(r)) if (value) q.append(key, value)
  const own = q.toString()
  return narrowedTo(`/${r.name}${own ? `?${own}` : ''}`, r)
}
