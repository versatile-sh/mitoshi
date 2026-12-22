type Params = Record<string, string | number | undefined>

const text = (v: Params[string]): string => (typeof v === 'string' ? v : '')

/** The sample file of a page of the Performance group that depends on what was asked, or null for every other path. */
export const performanceFile = (path: string, params: Params = {}): string | null => {
  const name = encodeURIComponent(text(params.repo).split('/').pop() ?? '')
  if (!name) return null
  const workflow = encodeURIComponent(text(params.workflow))
  switch (path) {
    case 'queue/plan':
    case 'tuning/storage':
      return `demo/${path}/${name}.json`
    case 'trends/fleet':
    case 'tuning/whatif':
      return `demo/${path}/${workflow ? `${name}-${workflow}` : name}.json`
    case 'delivery': {
      const [kind, ...rest] = text(params.deploy).split(':')
      return rest.length > 0
        ? `demo/delivery/${name}/${encodeURIComponent(kind ?? '')}-${encodeURIComponent(rest.join(':'))}.json`
        : `demo/delivery/${name}.json`
    }
    default:
      return null
  }
}
