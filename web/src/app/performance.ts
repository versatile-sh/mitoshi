export const tuningTabs = ['next', 'what-if', 'runners', 'storage', 'waste'] as const
/** The views of the Tuning page; the next changes are the default and are not written. */
export type TuningTab = (typeof tuningTabs)[number]

export const costBys = ['repositories', 'workflows', 'runners'] as const
/** How the cost of a day is stacked; by repository is the default and is not written. */
export type CostBy = (typeof costBys)[number]

export const deliveryLists = ['deploys', 'changes', 'failures'] as const
/** The list a figure of the Delivery page was counted from; the deploys are the default and are not written. */
export type DeliveryList = (typeof deliveryLists)[number]

const MAX_EDITS = 32

/** The pages of the Performance group. `only` narrows a page to one repository; none of them opens one by itself. */
export type PerformanceRoute =
  | { name: 'trends'; only?: string; workflow?: string }
  | { name: 'queue'; only?: string; label?: string; target?: number }
  | { name: 'cost'; by?: CostBy }
  | { name: 'delivery'; only?: string; deploy?: string; list?: DeliveryList }
  | { name: 'tuning'; tab?: TuningTab; only?: string; workflow?: string; edits?: string[] }

const oneOf = <T extends string>(list: readonly T[], v: string | null): T | undefined =>
  list.find((x) => x === v)

const seconds = (v: string | null): number | undefined => {
  const n = v !== null && /^\d{1,5}$/.test(v) ? Number(v) : 0
  return n > 0 ? n : undefined
}

/** The page of the Performance group an address names, or null when it names none of them. */
export const performanceRoute = (head: string, query: URLSearchParams): PerformanceRoute | null => {
  const only = query.get('repo') || undefined
  const workflow = (only && query.get('workflow')) || undefined
  const scope = only ? { only } : {}
  switch (head) {
    case 'trends':
      return { name: 'trends', ...scope, ...(workflow ? { workflow } : {}) }
    case 'queue': {
      const label = query.get('label')
      const target = seconds(query.get('target'))
      return { name: 'queue', ...scope, ...(label ? { label } : {}), ...(target ? { target } : {}) }
    }
    case 'cost': {
      const by = oneOf(costBys, query.get('by'))
      return { name: 'cost', ...(by && by !== 'repositories' ? { by } : {}) }
    }
    case 'delivery': {
      const deploy = (only && query.get('deploy')) || undefined
      const list = oneOf(deliveryLists, query.get('list'))
      return {
        name: 'delivery',
        ...scope,
        ...(deploy ? { deploy } : {}),
        ...(list && list !== 'deploys' ? { list } : {}),
      }
    }
    case 'tuning': {
      const tab = oneOf(tuningTabs, query.get('tab'))
      const edits =
        tab === 'what-if' && workflow ? query.getAll('edit').filter(Boolean).slice(0, MAX_EDITS) : []
      return {
        name: 'tuning',
        ...(tab && tab !== 'next' ? { tab } : {}),
        ...scope,
        ...(workflow ? { workflow } : {}),
        ...(edits.length ? { edits } : {}),
      }
    }
    default:
      return null
  }
}

const queryOf = (r: PerformanceRoute): [string, string | undefined][] => {
  switch (r.name) {
    case 'trends':
      return [
        ['repo', r.only],
        ['workflow', r.only && r.workflow],
      ]
    case 'queue':
      return [
        ['repo', r.only],
        ['label', r.label],
        ['target', r.target ? String(r.target) : undefined],
      ]
    case 'cost':
      return [['by', r.by === 'repositories' ? undefined : r.by]]
    case 'delivery':
      return [
        ['repo', r.only],
        ['deploy', r.only && r.deploy],
        ['list', r.list === 'deploys' ? undefined : r.list],
      ]
    default:
      return [
        ['tab', r.tab === 'next' ? undefined : r.tab],
        ['repo', r.only],
        ['workflow', r.only && r.workflow],
        ...(r.tab === 'what-if' && r.workflow ? (r.edits ?? []) : []).map((e): [string, string] => [
          'edit',
          e,
        ]),
      ]
  }
}

/** The address of a page of the Performance group. */
export const performanceHref = (r: PerformanceRoute): string => {
  const q = new URLSearchParams()
  for (const [key, value] of queryOf(r)) if (value) q.append(key, value)
  const rest = q.toString()
  return `#/${r.name}${rest ? `?${rest}` : ''}`
}
